package handler

import (
	"context"

	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_frame/app"
	"github.com/haihhhhh/ht_server_frame/placement"
	"github.com/haihhhhh/ht_server_game_template/common/clusterlink"
	"github.com/haihhhhh/ht_server_game_template/common/errcode"
	"github.com/haihhhhh/ht_server_game_template/servers/account/internal/account"
	"github.com/haihhhhh/ht_server_game_template/servers/account/internal/roles"
	"github.com/topfreegames/pitaya/v2/component"
)

// AccountSessionRPC 处理账号连接的绑定、选服与建角请求，以及网关发来的断线通知。
type AccountSessionRPC struct {
	component.Base
	App                  *app.App
	AccountManager       *account.AccountManager
	AccountOwnerRegistry *placement.Registry
	RoleService          *roles.Service
}

func (accountsHandler *AccountSessionRPC) Attach(ctx context.Context, requestPacket *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	return app.HandleRequest(ctx, accountsHandler.App, "Accounts.Attach", app.OnlineRPCSession, requestPacket, accountsHandler.attachAccount)
}

func (accountsHandler *AccountSessionRPC) attachAccount(ctx context.Context, requestPacket *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	command, binding, err := readAccountCommand(ctx, requestPacket)
	if err != nil {
		return nil, err
	}
	assignment := placement.Assignment{
		Scope:        binding.Identity.UserID,
		ServerID:     accountsHandler.App.ServerID(),
		AllocationID: command.Allocation,
	}
	reply, err := accountsHandler.AccountManager.Attach(ctx, assignment, binding, command.Claim)
	if err != nil {
		return nil, errcode.Public(err)
	}
	return clusterlink.Encode(reply)
}

func (accountsHandler *AccountSessionRPC) Closed(ctx context.Context, requestPacket *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	return app.HandleRequest(ctx, accountsHandler.App, "Accounts.Closed", app.DisconnectRPCSession, requestPacket, accountsHandler.disconnectAccount)
}

func (accountsHandler *AccountSessionRPC) disconnectAccount(ctx context.Context, requestPacket *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	command, binding, err := readAccountCommand(ctx, requestPacket)
	if err != nil {
		return nil, err
	}
	if command.Claim || command.Action != clusterlink.Disconnect {
		return nil, access.ErrForbidden
	}
	err = accountsHandler.AccountManager.Disconnect(ctx, command.Allocation, binding)
	return &wrappers.BytesValue{}, err
}

func (accountsHandler *AccountSessionRPC) readOwnedCommand(ctx context.Context, q *wrappers.BytesValue) (clusterlink.Command, clusterlink.Binding, error) {
	command, binding, err := readAccountCommand(ctx, q)
	if err != nil {
		return command, binding, err
	}
	if command.Claim {
		return command, binding, access.ErrForbidden
	}
	assignment, found, err := accountsHandler.AccountOwnerRegistry.Lookup(ctx, binding.Identity.UserID)
	if err != nil {
		return command, binding, err
	}
	if !found || assignment.ServerID != accountsHandler.App.ServerID() || assignment.AllocationID != command.Allocation {
		return command, binding, access.ErrForbidden
	}
	return command, binding, nil
}

func readAccountCommand(ctx context.Context, q *wrappers.BytesValue) (clusterlink.Command, clusterlink.Binding, error) {
	var command clusterlink.Command
	id, err := access.FromContext(ctx)
	if err != nil {
		return command, clusterlink.Binding{}, err
	}
	if clusterlink.Decode(q, &command) != nil || command.Gateway == "" || len(command.Gateway) > 256 || command.Allocation == "" || len(command.Allocation) > 128 || len(command.Token) < 16 || len(command.Token) > 128 {
		return command, clusterlink.Binding{}, access.ErrForbidden
	}
	return command, clusterlink.Binding{
		Gateway:  command.Gateway,
		Identity: id,
		Token:    command.Token,
		Order:    command.Order,
	}, nil
}
