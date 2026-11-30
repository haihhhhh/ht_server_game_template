package connection

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"time"

	"github.com/golang/protobuf/proto"
	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_frame/observability"
	"github.com/haihhhhh/ht_server_frame/persistence"
	"github.com/haihhhhh/ht_server_game_template/common/clusterlink"
)

// DisconnectQueueCount 同时决定按账号分配的队列数和网关为它们保留的 RPC 名额。
const DisconnectQueueCount = 4

// OnDisconnected 只为当前连接排入下线通知。新连接已接替时，旧连接关闭回调直接返回。
func (connectionManager *Manager) OnDisconnected(id access.Identity) {
	accountID, err := clusterlink.ParseAccountID(id.UserID)
	if err != nil {
		return
	}
	connectionManager.mu.Lock()
	defer connectionManager.mu.Unlock()
	slot := connectionManager.users[accountID]
	if slot == nil || slot.current.binding.Identity != id {
		return
	}
	batch := observability.RequestContext(context.Background())
	_, err = connectionManager.disconnectQueueFor(id.UserID).SubmitContext(batch, func(ctx context.Context) error {
		closeErr := slot.inTurn(ctx, func() error {
			return slot.notifyClosed(ctx, notifyBackend(connectionManager.App.RPCQueuedSessionClosed))
		})
		if closeErr != nil {
			observability.Logger(ctx).Error("下线通知未确认，保留后端归属", "component", "connection", "stage", "disconnect", "kind", "rpc_unconfirmed")
		}
		return closeErr
	}, 512)
	// 在同一把锁内将在线名额转给队列。Pending 包含正在执行的任务，执行完才让出容量。
	delete(connectionManager.users, accountID)
	if err != nil {
		observability.Logger(batch).Error("下线通知未入队，保留后端归属", "component", "connection", "stage", "enqueue", "kind", "queue_rejected")
	}
}

func (connectionManager *Manager) disconnectQueueFor(accountUID string) *persistence.Queue {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(accountUID))
	return connectionManager.disconnectQueues[hash.Sum64()%uint64(len(connectionManager.disconnectQueues))]
}

// 调用方持有管理锁，在线名额转入任一队列期间不会被另一笔登录抢占。
func (connectionManager *Manager) usedCloseSlotsLocked() int {
	used := len(connectionManager.users)
	for _, queue := range connectionManager.disconnectQueues {
		used += queue.Stats().Pending
	}
	return used
}

type closeBackend func(context.Context, string, backendTarget) error

type sessionCloseRPC func(context.Context, access.Identity, string, string, proto.Message, proto.Message) error

const (
	gameClosedRoute    = "game.Cluster.Closed"
	accountClosedRoute = "account.Accounts.Closed"
)

func (slot *accountEntry) notifyClosed(ctx context.Context, notify closeBackend) error {
	return errors.Join(
		slot.closePending(ctx, notify),
		slot.game.confirmed.close(ctx, gameClosedRoute, notify),
		slot.account.confirmed.close(ctx, accountClosedRoute, notify),
	)
}

func (slot *accountEntry) closePending(ctx context.Context, notify closeBackend) error {
	return errors.Join(
		slot.game.pending.close(ctx, gameClosedRoute, notify),
		slot.account.pending.close(ctx, accountClosedRoute, notify),
	)
}

func (target *backendTarget) close(ctx context.Context, route string, notify closeBackend) error {
	if target.assignment.AllocationID == "" {
		return nil
	}
	if err := notify(ctx, route, *target); err != nil {
		return fmt.Errorf("%s: %w", route, err)
	}
	*target = backendTarget{}
	return nil
}

func notifyBackend(send sessionCloseRPC) closeBackend {
	return func(ctx context.Context, route string, target backendTarget) error {
		requestPacket, err := clusterlink.Encode(clusterlink.Command{
			Allocation: target.assignment.AllocationID,
			Gateway:    target.binding.Gateway,
			Action:     clusterlink.Disconnect,
			Token:      target.binding.Token,
			Order:      target.binding.Order,
		})
		if err != nil {
			return err
		}
		callContext, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		return send(callContext, target.binding.Identity, target.assignment.ServerID, route, new(wrappers.BytesValue), requestPacket)
	}
}
