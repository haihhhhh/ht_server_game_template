package connection

import (
	"context"
	"errors"
	"hash/fnv"

	"github.com/golang/protobuf/proto"
	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_game_template/common/clusterlink"
	pb "github.com/haihhhhh/ht_server_game_template/common/protocol/generated"
)

func (connectionManager *Manager) ListZones(ctx context.Context, req *pb.ListZonesReq) (*pb.ListZonesRep, error) {
	reply := new(pb.ListZonesRep)
	err := connectionManager.withReadyConnection(ctx, func(client *connection) error {
		return connectionManager.callBoundAccount(ctx, client, clusterlink.ListZones, req, reply)
	})
	return reply, err
}

func (connectionManager *Manager) ListRolesInZone(ctx context.Context, req *pb.EnterReq) (*pb.ListRolesRep, error) {
	reply := new(pb.ListRolesRep)
	err := connectionManager.withReadyConnection(ctx, func(client *connection) error {
		return connectionManager.callBoundAccount(ctx, client, clusterlink.ListRolesInZone, req, reply)
	})
	return reply, err
}

// CreateRole 只调用创建事务，不登记玩家归属，也不加载在线 Player。
func (connectionManager *Manager) CreateRole(ctx context.Context, req *pb.CreateRoleReq, out *pb.CreateRoleRep) error {
	return connectionManager.withReadyConnection(ctx, func(client *connection) error {
		if err := connectionManager.checkGameEntry(ctx, client, &pb.EnterReq{Zone: req.Zone}); err != nil {
			return err
		}
		accountUID := client.binding.Identity.UserID
		assigned, found, err := connectionManager.GameOwnerRegistry.Lookup(ctx, accountUID)
		if err != nil {
			return err
		}
		target := assigned.ServerID
		if !found {
			ids, discoveryErr := connectionManager.App.ServerIDs("game")
			if discoveryErr != nil {
				return discoveryErr
			}
			if len(ids) == 0 {
				return errors.New("no game server")
			}
			hash := fnv.New64a()
			_, _ = hash.Write([]byte(accountUID))
			target = ids[hash.Sum64()%uint64(len(ids))]
		}
		// 超时直接交给调用方，不重试创建；下一次普通角色列表会读取已提交的数据。
		return connectionManager.App.RPCTo(ctx, target, "game.Creation.Create", out, req)
	})
}

func (connectionManager *Manager) checkAccountBinding(ctx context.Context, client *connection) error {
	return connectionManager.callBoundAccount(ctx, client, clusterlink.CheckAccountBinding, new(pb.CurrentReq), new(pb.ListRolesRep))
}

func (connectionManager *Manager) checkGameEntry(ctx context.Context, client *connection, req *pb.EnterReq) error {
	return connectionManager.callBoundAccount(ctx, client, clusterlink.CheckGameEntry, req, new(pb.ListRolesRep))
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
	return result.DecodeInto(reply)
}
