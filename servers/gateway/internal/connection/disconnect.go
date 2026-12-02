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
	connectionManager.enqueueDisconnectLocked(accountID, slot)
}

// 调用方持有管理锁。在线名额在这里移交给队列；之后同一条连接的关闭回调会跳过。
func (connectionManager *Manager) enqueueDisconnectLocked(accountID int64, slot *accountEntry) error {
	id := slot.current.binding.Identity
	delete(connectionManager.users, accountID)
	batch := observability.RequestContext(context.Background())
	done, err := connectionManager.disconnectQueueFor(id.UserID).SubmitContext(batch, func(ctx context.Context) error {
		return connectionManager.finishDisconnect(ctx, id, slot)
	}, 512)
	if err != nil {
		observability.Logger(batch).Error("Failed to enqueue disconnect notification; retaining backend ownership", "component", "connection", "stage", "enqueue", "kind", "queue_rejected", "connection_id", id.ConnectionID)
		return err
	}
	connectionManager.closing[id] = done
	return nil
}

func (connectionManager *Manager) finishDisconnect(ctx context.Context, id access.Identity, slot *accountEntry) error {
	defer func() {
		connectionManager.mu.Lock()
		defer connectionManager.mu.Unlock()
		delete(connectionManager.closing, id)
	}()
	err := slot.notifyClosed(ctx, connectionManager.notifyDisconnect)
	if err != nil {
		observability.Logger(ctx).Error("Disconnect notification unconfirmed; retaining backend ownership", "component", "connection", "stage", "disconnect", "kind", "rpc_unconfirmed", "connection_id", id.ConnectionID, "error", err)
	}
	return err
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
	// 断线入队时连接已移出在线表，这里只等该账号先前的操作结束。
	if err := slot.acquireTurn(ctx); err != nil {
		return err
	}
	defer slot.releaseTurn()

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
		return fmt.Errorf("%s (%s): %w", route, target.assignment.ServerID, err)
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
