package handler

import (
	"context"

	"github.com/haihhhhh/ht_server_frame/app"
	pb "github.com/haihhhhh/ht_server_game_template/common/protocol/generated"
	"github.com/haihhhhh/ht_server_game_template/servers/gateway/internal/connection"
	"github.com/topfreegames/pitaya/v2/component"
)

// Roles 接收客户端的显式建角请求。
type Roles struct {
	component.Base
	App               *app.App
	ConnectionManager *connection.Manager
}

func (rolesHandler *Roles) Create(ctx context.Context, req *pb.CreateRoleReq) (*pb.CreateRoleRep, error) {
	return app.Call(ctx, rolesHandler.App, "Roles.Create", true, req, func(ctx context.Context, req *pb.CreateRoleReq) (*pb.CreateRoleRep, error) {
		out := new(pb.CreateRoleRep)
		err := rolesHandler.ConnectionManager.CreateRole(ctx, req, out)
		return out, err
	})
}
