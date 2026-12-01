package handler

import (
	"context"

	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_frame/app"
	"github.com/haihhhhh/ht_server_game_template/common/clusterlink"
	"github.com/haihhhhh/ht_server_game_template/common/errcode"
	"github.com/haihhhhh/ht_server_game_template/common/protocol"
	pb "github.com/haihhhhh/ht_server_game_template/common/protocol/generated"
	"github.com/haihhhhh/ht_server_game_template/servers/gateway/internal/connection"
	"github.com/topfreegames/pitaya/v2/component"
	"google.golang.org/protobuf/proto"
)

type Account struct {
	component.Base
	App               *app.App
	ConnectionManager *connection.Manager
}

func (accountHandler *Account) ListZones(ctx context.Context, req *pb.ListZonesReq) (*pb.ListZonesRep, error) {
	return app.HandleRequest(ctx, accountHandler.App, "Account.ListZones", app.ClientSession, req, func(ctx context.Context, req *pb.ListZonesReq) (*pb.ListZonesRep, error) {
		return accountHandler.ConnectionManager.ListZonesWithRoles(ctx, req)
	})
}

func (accountHandler *Account) Login(ctx context.Context, req *pb.LoginReq) (*pb.LoginRep, error) {
	return app.HandleRequest(ctx, accountHandler.App, "Account.Login", app.NoSessionRequired, req, func(ctx context.Context, req *pb.LoginReq) (*pb.LoginRep, error) {
		if req == nil || !protocol.ValidLoginInput(req.ChannelId, req.Username, req.Credential) || proto.Size(req) > protocol.MaxLoginPayloadBytes {
			return nil, errcode.Public(access.ErrUnauthenticated)
		}
		if accountHandler.ConnectionManager != nil {
			if err := accountHandler.ConnectionManager.CheckLoginOpen(); err != nil {
				return nil, errcode.Public(err)
			}
		}
		identity, err := accountHandler.App.Login(ctx, func(ctx context.Context) (string, error) {
			return accountHandler.verifyLogin(ctx, req)
		})
		if err != nil {
			return nil, errcode.Public(err)
		}
		accountID, err := clusterlink.ParseAccountID(identity.UserID)
		if err != nil {
			return nil, errcode.Public(err)
		}
		if accountHandler.ConnectionManager != nil {
			var authenticated context.Context
			authenticated, err = accountHandler.App.SessionContext(ctx)
			if err == nil {
				err = accountHandler.ConnectionManager.ConfirmBackendBindings(authenticated)
			}
		}
		return &pb.LoginRep{AccountId: accountID}, errcode.Public(err)
	})
}

// verifyLogin 将当前登录请求交给 account 验证，框架使用返回的账号 UID 绑定连接。
func (accountHandler *Account) verifyLogin(ctx context.Context, req *pb.LoginReq) (string, error) {
	response := &pb.LoginRep{}
	if err := accountHandler.App.RPC(ctx, "account.Credentials.Authenticate", response, req); err != nil {
		return "", err
	}
	if response.AccountId <= 0 {
		return "", access.ErrUnauthenticated
	}
	return clusterlink.AccountUID(response.AccountId), nil
}
