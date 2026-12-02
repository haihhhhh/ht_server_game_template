package connection

import (
	"context"

	"github.com/golang/protobuf/proto"
	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_game_template/common/clusterlink"
	pb "github.com/haihhhhh/ht_server_game_template/common/protocol/generated"
)

func (connectionManager *Manager) ListZonesWithRoles(ctx context.Context, req *pb.ListZonesReq) (*pb.ListZonesRep, error) {
	reply := new(pb.ListZonesRep)
	err := connectionManager.callAccountInTurn(ctx, clusterlink.ListZonesWithRoles, req, reply)
	return reply, err
}

func (connectionManager *Manager) CreateRole(ctx context.Context, req *pb.CreateRoleReq) (*pb.CreateRoleRep, error) {
	reply := new(pb.CreateRoleRep)
	err := connectionManager.callAccountInTurn(ctx, clusterlink.CreateRole, req, reply)
	return reply, err
}

// 客户端发起的独立请求在这里排队。轮到该账号并确认连接仍有效后，才发给 account。
func (connectionManager *Manager) callAccountInTurn(ctx context.Context, action clusterlink.Action, req, reply proto.Message) error {
	client, err := connectionManager.acquireReadyConnection(ctx)
	if err != nil {
		return err
	}
	defer client.slot.releaseTurn()
	return connectionManager.callBoundAccount(ctx, client, action, req, reply)
}

func (connectionManager *Manager) checkAccountBinding(ctx context.Context, client *connection) error {
	return connectionManager.callBoundAccount(ctx, client, clusterlink.CheckAccountBinding, new(pb.CurrentReq), new(pb.ListRolesRep))
}

func (connectionManager *Manager) checkGameEntry(ctx context.Context, client *connection, req *pb.EnterReq) error {
	return connectionManager.callBoundAccount(ctx, client, clusterlink.CheckGameEntry, req, nil)
}

// callBoundAccount 向当前连接已绑定的 account 节点发送指令。调用方持有该账号的执行权。
func (connectionManager *Manager) callBoundAccount(ctx context.Context, client *connection, action clusterlink.Action, req, reply proto.Message) error {
	if !action.IsAccountSessionCommand() {
		return access.ErrForbidden
	}
	account := client.slot.account.confirmed
	requestPacket, err := clusterlink.EncodeRequest(clusterlink.Command{
		Allocation: account.assignment.AllocationID,
		Gateway:    client.binding.Gateway,
		Token:      client.binding.Token,
		Order:      client.binding.Order,
		Action:     action,
	}, req)
	if err != nil {
		return err
	}
	out := new(wrappers.BytesValue)
	if err = connectionManager.App.RPCTo(ctx, account.assignment.ServerID, "account.Accounts.HandleSessionCommand", out, requestPacket); err != nil {
		return err
	}
	var result clusterlink.Reply
	if err = clusterlink.Decode(out, &result); err != nil {
		return err
	}
	if reply == nil {
		if len(result.Payload) != 0 {
			return access.ErrForbidden
		}
		return nil
	}
	return result.DecodeInto(reply)
}
