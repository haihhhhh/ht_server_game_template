package connection

import (
	"context"

	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_frame/app"
	"github.com/haihhhhh/ht_server_game_template/common/clusterlink"
	"github.com/topfreegames/pitaya/v2/component"
)

// ConnectionRPC 按已有绑定找到本网关的连接，供其他网关关闭旧连接、game 定向推送消息。
type ConnectionRPC struct {
	component.Base
	App               *app.App
	ConnectionManager *Manager
}

func (connectionRPC *ConnectionRPC) Replace(ctx context.Context, packet *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	return app.HandleRequest(
		ctx, connectionRPC.App, "Connections.Replace", app.OnlineRPCSession,
		packet, connectionRPC.closeReplacedConnection,
	)
}

func (connectionRPC *ConnectionRPC) closeReplacedConnection(ctx context.Context, packet *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	id, err := access.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var old clusterlink.Binding
	if clusterlink.Decode(packet, &old) != nil || old.Gateway != connectionRPC.App.ServerID() || old.Identity.UserID != id.UserID {
		return nil, access.ErrForbidden
	}
	manager := connectionRPC.ConnectionManager
	if !manager.matchesConnection(old) {
		return &wrappers.BytesValue{}, nil
	}
	err = connectionRPC.App.CloseReplacedConnection(ctx, old.Identity)
	// Retire 跳过原生断线回调。复用旧名额核对剩余目标，已换绑的后端会忽略旧身份。
	manager.OnDisconnected(old.Identity)
	return &wrappers.BytesValue{}, err
}

func (connectionRPC *ConnectionRPC) Push(ctx context.Context, packet *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	return app.HandleRequest(
		ctx, connectionRPC.App, "Connections.Push", app.OnlineRPCSession,
		packet, connectionRPC.pushToBoundConnection,
	)
}

func (connectionRPC *ConnectionRPC) pushToBoundConnection(ctx context.Context, packet *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	id, err := access.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var push clusterlink.ConnectionPush
	if clusterlink.Decode(packet, &push) != nil || push.Binding.Gateway != connectionRPC.App.ServerID() || push.Binding.Identity != id {
		return nil, access.ErrForbidden
	}
	if !connectionRPC.ConnectionManager.matchesConnection(push.Binding) {
		return nil, access.ErrUnauthenticated
	}
	message, err := push.Message()
	if err != nil {
		return nil, err
	}
	if err = connectionRPC.App.PushToConnection(ctx, id, message); err != nil {
		return nil, err
	}
	return &wrappers.BytesValue{}, nil
}
