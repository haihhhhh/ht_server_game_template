package connection

import (
	"context"
	"crypto/rand"
	"time"

	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_frame/host"
	"github.com/haihhhhh/ht_server_frame/observability"
	"github.com/haihhhhh/ht_server_game_template/common/clusterlink"
	pb "github.com/haihhhhh/ht_server_game_template/common/protocol/generated"
)

// ReserveConnection 为每个在线账号预留一次下线通知；同网关替换沿用原名额。
func (connectionManager *Manager) ReserveConnection(id access.Identity) error {
	accountID, err := clusterlink.ParseAccountID(id.UserID)
	if err != nil {
		return err
	}
	connectionManager.mu.Lock()
	defer connectionManager.mu.Unlock()
	if connectionManager.stopping {
		return host.ErrNotReady
	}
	slot := connectionManager.users[accountID]
	if slot == nil {
		if connectionManager.usedCloseSlotsLocked() >= connectionManager.MaxSessions {
			return access.ErrCapacity
		}
		slot = &accountEntry{turn: make(chan struct{}, 1)}
		connectionManager.users[accountID] = slot
	}
	slot.current = &connection{
		slot: slot,
		binding: clusterlink.Binding{
			Identity: id,
			Token:    rand.Text(),
		},
	}
	return nil
}

// Bind 在登录响应前让原后端接受新连接；只换连接，不更换后端或重新加载业务状态。
func (connectionManager *Manager) Bind(ctx context.Context) error {
	client, err := connectionManager.current(ctx)
	if err != nil {
		return err
	}
	// 每条连接只接线一次。重复登录不能因为排队超时而关闭原先有效的连接。
	if !client.login.CompareAndSwap(loginReserved, loginInProgress) {
		return access.ErrDuplicate
	}
	err = client.slot.inTurn(ctx, func() error {
		if connectionManager.findConnection(client.binding.Identity) != client {
			return access.ErrUnauthenticated
		}
		return connectionManager.bindBackends(ctx, client)
	})
	if err != nil {
		_ = connectionManager.App.CloseClientConnection(ctx)
	}
	return err
}

func (connectionManager *Manager) bindBackends(ctx context.Context, entry *connection) error {
	entry.binding.Gateway = connectionManager.App.ServerID()
	// 上一条连接可能在换绑回包前被顶掉。先处理未确认的目标，再允许本次发送。
	if err := entry.slot.closePending(ctx, notifyBackend(connectionManager.App.RPCSessionClosed)); err != nil {
		return err
	}
	previousAccount, err := connectionManager.attachAccount(ctx, entry)
	if err != nil {
		return err
	}
	previousGame, err := connectionManager.attachGame(ctx, entry, false)
	if err != nil {
		return err
	}
	if err = connectionManager.directory(ctx, entry, clusterlink.Check, new(pb.CurrentReq), new(pb.ListRolesRep)); err != nil {
		return err
	}
	if err = closePreviousConnections(ctx, connectionManager.App.ServerID(), previousAccount, previousGame, connectionManager.closePrevious); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if connectionManager.findConnection(entry.binding.Identity) != entry {
		return access.ErrUnauthenticated
	}
	entry.login.Store(loginReady)
	return nil
}

// 两个后端可能记着不同的旧连接。两次关闭通知共用这段时间，至少给登录回包留一半剩余时间。
func closePreviousConnections(ctx context.Context, gatewayID string, previousAccount, previousGame clusterlink.Binding, notify func(context.Context, clusterlink.Binding) error) error {
	closeAccount := previousAccount.Gateway != "" && previousAccount.Gateway != gatewayID
	closeGame := previousGame.Gateway != "" && previousGame.Gateway != gatewayID && previousGame != previousAccount
	if !closeAccount && !closeGame {
		return nil
	}
	wait := 500 * time.Millisecond
	if deadline, ok := ctx.Deadline(); ok {
		wait = min(wait, time.Until(deadline)/2)
	}
	closeCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	if closeAccount {
		if err := notify(closeCtx, previousAccount); err != nil {
			return err
		}
	}
	if closeGame {
		return notify(closeCtx, previousGame)
	}
	return nil
}

func (connectionManager *Manager) closePrevious(ctx context.Context, old clusterlink.Binding) error {
	requestPacket, err := clusterlink.Encode(old)
	if err != nil {
		return err
	}
	if err = connectionManager.App.RPCTo(ctx, old.Gateway, "gateway.Connections.Replace", new(wrappers.BytesValue), requestPacket); err != nil {
		observability.Logger(ctx).Warn("旧网关连接关闭未确认，新绑定保持生效", "component", "connection", "stage", "replace")
	}
	return nil
}
