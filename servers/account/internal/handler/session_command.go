package handler

import (
	"context"

	"github.com/golang/protobuf/proto"
	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_frame/app"
	"github.com/haihhhhh/ht_server_game_template/common/clusterlink"
	"github.com/haihhhhh/ht_server_game_template/common/errcode"
	model "github.com/haihhhhh/ht_server_game_template/common/model/database"
	pb "github.com/haihhhhh/ht_server_game_template/common/protocol/generated"
	"github.com/haihhhhh/ht_server_game_template/servers/account/internal/account"
)

// HandleSessionCommand 接收网关发给当前账号的选服、建角和连接检查请求。
func (accountsHandler *AccountSessionRPC) HandleSessionCommand(ctx context.Context, requestPacket *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	return app.HandleRequest(ctx, accountsHandler.App, "Accounts.HandleSessionCommand", app.OnlineRPCSession, requestPacket, accountsHandler.queueSessionCommand)
}

func (accountsHandler *AccountSessionRPC) queueSessionCommand(ctx context.Context, requestPacket *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	command, binding, err := accountsHandler.readOwnedCommand(ctx, requestPacket)
	if err != nil {
		return nil, err
	}
	accountID, err := clusterlink.ParseAccountID(binding.Identity.UserID)
	if err != nil {
		return nil, err
	}
	// 换绑也在这个账号的循环中执行。轮到请求时核对一次，后续查库和建角都在本轮完成。
	reply, err := accountsHandler.AccountManager.Call(ctx, accountID, int64(len(requestPacket.Value)), func(task context.Context, onlineAccount *account.Account) (any, error) {
		if checkErr := onlineAccount.Check(binding); checkErr != nil {
			return nil, checkErr
		}
		return accountsHandler.executeSessionCommand(task, accountID, command)
	})
	if err != nil {
		return nil, err
	}
	return clusterlink.EncodeReply(reply.(proto.Message))
}

func (accountsHandler *AccountSessionRPC) executeSessionCommand(ctx context.Context, accountID int64, command clusterlink.Command) (proto.Message, error) {
	if !command.Action.IsAccountSessionCommand() {
		return nil, access.ErrForbidden
	}
	request, err := command.Request()
	if err != nil {
		return nil, err
	}
	switch command.Action {
	case clusterlink.CheckAccountBinding:
		return &pb.ListRolesRep{}, nil
	case clusterlink.ListZonesWithRoles:
		return accountsHandler.listZonesWithRoles(ctx, accountID)
	case clusterlink.CreateRole:
		req := request.(*pb.CreateRoleReq)
		role, createErr := accountsHandler.RoleService.CreateRole(ctx, accountID, req.Zone, req.Name)
		if createErr != nil {
			return nil, createErr
		}
		return &pb.CreateRoleRep{Role: roleInfo(role)}, nil
	case clusterlink.GetOrCreateRoleForEntry:
		req := request.(*pb.EnterReq)
		if req.RoleId != 0 {
			return nil, access.ErrForbidden
		}
		role, resolveErr := accountsHandler.RoleService.GetOrCreateRoleForEntry(ctx, accountID, req.Zone)
		if resolveErr != nil {
			return nil, resolveErr
		}
		return &pb.CreateRoleRep{Role: roleInfo(role)}, nil
	case clusterlink.ListRolesInZone, clusterlink.CheckGameEntry:
		req := request.(*pb.EnterReq)
		entering := command.Action == clusterlink.CheckGameEntry
		if err = accountsHandler.RoleService.CheckZone(req.Zone, entering); err != nil {
			return nil, err
		}
		reply := &pb.ListRolesRep{}
		if entering && req.RoleId == 0 {
			return reply, nil
		}
		roles, queryErr := accountsHandler.RoleService.ListRolesInZone(ctx, accountID, req.Zone, req.RoleId)
		if queryErr != nil {
			return nil, queryErr
		}
		if entering && (len(roles) != 1 || roles[0].Status != model.Normal) {
			return nil, errcode.RoleForbidden()
		}
		for i := range roles {
			reply.Roles = append(reply.Roles, roleInfo(&roles[i]))
		}
		return reply, nil
	default:
		return nil, access.ErrForbidden
	}
}

func roleInfo(role *model.Role) *pb.RoleInfo {
	return &pb.RoleInfo{Id: role.ID, Zone: role.Zone, Name: role.Name, Status: role.Status}
}

func (accountsHandler *AccountSessionRPC) listZonesWithRoles(ctx context.Context, accountID int64) (*pb.ListZonesRep, error) {
	roles, err := accountsHandler.RoleService.RolesInConfiguredZones(ctx, accountID)
	if err != nil {
		return nil, err
	}
	rolesByZone := make(map[string][]*pb.RoleInfo)
	for i := range roles {
		role := &roles[i]
		rolesByZone[role.Zone] = append(rolesByZone[role.Zone], roleInfo(role))
	}
	out := new(pb.ListZonesRep)
	for _, zone := range accountsHandler.RoleService.Zones {
		out.Zones = append(out.Zones, &pb.ZoneInfo{
			Id:    zone.ID,
			Name:  zone.Name,
			Open:  zone.Open,
			Roles: rolesByZone[zone.ID],
		})
	}
	return out, nil
}
