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

func (accountsHandler *AccountSessionRPC) checkAccountBinding(ctx context.Context, accountID int64, binding clusterlink.Binding) error {
	_, err := accountsHandler.AccountManager.Call(ctx, accountID, 256, func(_ context.Context, onlineAccount *account.Account) (any, error) {
		return nil, onlineAccount.Check(binding)
	})
	return err
}

// HandleSessionCommand 接收绑定到本节点的账号请求。查询和建角在账号循环外执行，返回前再核对连接。
func (accountsHandler *AccountSessionRPC) HandleSessionCommand(ctx context.Context, requestPacket *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	return app.HandleRequest(ctx, accountsHandler.App, "Accounts.HandleSessionCommand", app.OnlineRPCSession, requestPacket, func(ctx context.Context, requestPacket *wrappers.BytesValue) (*wrappers.BytesValue, error) {
		_, binding, err := accountsHandler.decode(ctx, requestPacket)
		if err != nil {
			return nil, err
		}
		accountID, err := clusterlink.ParseAccountID(binding.Identity.UserID)
		if err != nil {
			return nil, err
		}
		if err = accountsHandler.checkAccountBinding(ctx, accountID, binding); err != nil {
			return nil, err
		}
		var command clusterlink.Command
		if err = clusterlink.Decode(requestPacket, &command); err != nil {
			return nil, err
		}
		request, err := command.Request()
		if err != nil {
			return nil, err
		}
		var result proto.Message
		if !command.Action.IsAccountSessionCommand() {
			return nil, access.ErrForbidden
		}
		switch command.Action {
		case clusterlink.CheckAccountBinding:
			// 登录末尾只确认绑定，上面已在账号循环内核对，可以直接回复。
			return clusterlink.EncodeReply(&pb.ListRolesRep{})
		case clusterlink.ListZonesWithRoles:
			result, err = accountsHandler.listZonesWithRoles(ctx, accountID)
			if err != nil {
				return nil, err
			}
		case clusterlink.CreateRole:
			req := request.(*pb.CreateRoleReq)
			role, createErr := accountsHandler.RoleService.CreateRole(ctx, accountID, req.Zone, req.Name)
			if createErr != nil {
				return nil, createErr
			}
			result = &pb.CreateRoleRep{Role: roleInfo(role)}
		case clusterlink.GetOrCreateRoleForEntry:
			req := request.(*pb.EnterReq)
			if req.RoleId != 0 {
				return nil, access.ErrForbidden
			}
			role, resolveErr := accountsHandler.RoleService.GetOrCreateRoleForEntry(ctx, accountID, req.Zone)
			if resolveErr != nil {
				return nil, resolveErr
			}
			result = &pb.CreateRoleRep{Role: roleInfo(role)}
		case clusterlink.ListRolesInZone, clusterlink.CheckGameEntry:
			req := request.(*pb.EnterReq)
			if err = accountsHandler.RoleService.CheckZone(req.Zone, command.Action == clusterlink.CheckGameEntry); err != nil {
				return nil, err
			}
			out := &pb.ListRolesRep{}
			if command.Action == clusterlink.ListRolesInZone || req.RoleId != 0 {
				values, queryErr := accountsHandler.RoleService.ListRolesInZone(ctx, accountID, req.Zone, req.RoleId)
				if queryErr != nil {
					return nil, queryErr
				}
				if command.Action == clusterlink.CheckGameEntry && (len(values) != 1 || values[0].Status != model.Normal) {
					return nil, errcode.RoleForbidden()
				}
				for i := range values {
					out.Roles = append(out.Roles, roleInfo(&values[i]))
				}
			}
			result = out
		default:
			return nil, access.ErrForbidden
		}
		if err = accountsHandler.checkAccountBinding(ctx, accountID, binding); err != nil {
			return nil, err
		}
		return clusterlink.EncodeReply(result)
	})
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
