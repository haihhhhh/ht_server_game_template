package connection

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_frame/host"
	"github.com/haihhhhh/ht_server_frame/observability"
)

// CheckLoginOpen 在发送认证 RPC 前检查。已经在认证中的登录还会在预留名额时复核。
func (connectionManager *Manager) CheckLoginOpen() error {
	connectionManager.mu.Lock()
	defer connectionManager.mu.Unlock()
	if connectionManager.stopping {
		return host.ErrNotReady
	}
	return nil
}

// Drain 在 NATS 仍可用时交接在线连接，并等待四条队列。模块关闭时复用同一次结果。
func (connectionManager *Manager) Drain(ctx context.Context) error {
	connectionManager.drainOnce.Do(func() {
		wait, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		connectionManager.drainErr = connectionManager.drain(wait)
	})
	return connectionManager.drainErr
}

func (connectionManager *Manager) drain(ctx context.Context) error {
	var drained [DisconnectQueueCount]<-chan struct{}
	var rejected int
	connectionManager.mu.Lock()
	connectionManager.stopping = true
	for accountID, slot := range connectionManager.users {
		if err := connectionManager.enqueueDisconnectLocked(accountID, slot); err != nil {
			rejected++
		}
	}
	// 此刻未完成的自然断线也属于这次停服。收集结果后释放锁，让各队列继续执行。
	pending := maps.Clone(connectionManager.closing)
	for i, queue := range connectionManager.disconnectQueues {
		drained[i] = queue.BeginClose()
	}
	connectionManager.mu.Unlock()

	for _, done := range drained {
		select {
		case <-done:
		case <-ctx.Done():
			return drainResult(ctx, pending, rejected, ctx.Err())
		}
	}
	return drainResult(ctx, pending, rejected, nil)
}

func drainResult(ctx context.Context, pending map[access.Identity]<-chan error, rejected int, waitErr error) error {
	var failed, unfinished int
	for id, result := range pending {
		select {
		case err := <-result:
			if err != nil {
				failed++
			}
		default:
			unfinished++
			observability.Logger(ctx).Error("Timed out waiting for disconnect notification", "component", "connection", "connection_id", id.ConnectionID)
		}
	}
	if rejected == 0 && failed == 0 && unfinished == 0 {
		return waitErr
	}
	return errors.Join(waitErr, fmt.Errorf("gateway disconnect notifications: %d rejected, %d failed, %d pending", rejected, failed, unfinished))
}
