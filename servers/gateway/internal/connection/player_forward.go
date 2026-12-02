// 【通常无需修改｜R04、R05、R11】读取当前连接与 game 归属，把请求发往指定节点，再取回业务响应。这里不计算道具、经验等规则。
// 编号对照：docs/business-request-flow.md；TODO(业务扩展) 表示项目续写位置，不表示现有功能未完成。
package connection

import (
	"context"
	"errors"

	"github.com/golang/protobuf/proto"
	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_frame/errorcode"
	"github.com/haihhhhh/ht_server_frame/host"
	"github.com/haihhhhh/ht_server_game_template/common/clusterlink"
	pb "github.com/haihhhhh/ht_server_game_template/common/protocol/generated"
)

// ForwardPlayer 是 Player 协议的网关入口。进入角色时先核对准入，再将请求发给负责该玩家的 game。
func (connectionManager *Manager) ForwardPlayer(ctx context.Context, route string, req, reply proto.Message) error {
	action := clusterlink.PlayerAction(route)
	if !action.IsGame() || action == clusterlink.Attach || action == clusterlink.Disconnect {
		return access.ErrForbidden
	}
	client, err := connectionManager.acquireReadyConnection(ctx)
	if err != nil {
		return err
	}
	defer client.slot.releaseTurn()
	return connectionManager.forwardPlayerAction(ctx, client, action, req, reply)
}

func (connectionManager *Manager) forwardPlayerAction(ctx context.Context, client *connection, action clusterlink.Action, req, reply proto.Message) error {
	if action == clusterlink.Enter {
		enter, validRequest := req.(*pb.EnterReq)
		entered, validReply := reply.(*pb.EnterRep)
		if !validRequest || !validReply {
			return access.ErrForbidden
		}
		return connectionManager.enterRole(ctx, client, enter, entered)
	}
	game := &client.slot.game
	if game.confirmed.binding != client.binding {
		return errors.New("player: enter a role first")
	}
	out, err := connectionManager.send(ctx, client, action, req)
	if err != nil {
		return err
	}
	if action == clusterlink.Leave {
		game.confirmed = backendTarget{}
	}
	if err = out.DecodeInto(reply); err != nil {
		return err
	}
	return connectionManager.App.PostPush(ctx, out.PostPushes)
}

func (connectionManager *Manager) enterRole(ctx context.Context, client *connection, req *pb.EnterReq, reply *pb.EnterRep) error {
	var err error
	if req.RoleId == 0 && client.slot.game.confirmed.binding != client.binding {
		// 首次进入：account 检查准入并选角或建档，随后才分配 game。
		req, err = connectionManager.getOrCreateRoleForEntry(ctx, client, req)
	} else {
		err = connectionManager.checkGameEntry(ctx, client, req)
	}
	if err != nil {
		return err
	}
	if _, err = connectionManager.attachGame(ctx, client, allocateGameIfMissing); err != nil {
		return err
	}
	out, err := connectionManager.send(ctx, client, clusterlink.Enter, req)
	if err != nil {
		return err
	}
	if out.NeedsRoleSelection && req.RoleId == 0 {
		// 顶号时先恢复 game 中的角色。仅当 game 明确答复未加载角色时，才允许 account 建档。
		req, err = connectionManager.getOrCreateRoleForEntry(ctx, client, req)
		if err != nil {
			return err
		}
		out, err = connectionManager.send(ctx, client, clusterlink.Enter, req)
		if err != nil {
			return err
		}
	}
	if err = out.DecodeInto(reply); err != nil {
		return err
	}
	if reply.GetState().GetRoleId() <= 0 {
		return errors.New("game entry returned an invalid role")
	}
	client.enteredRole = true
	return nil
}

// getOrCreateRoleForEntry 用在未指定角色且没有在线角色可恢复时。客户端仍然只发一次 Enter。
func (connectionManager *Manager) getOrCreateRoleForEntry(ctx context.Context, client *connection, req *pb.EnterReq) (*pb.EnterReq, error) {
	resolved := new(pb.CreateRoleRep)
	if err := connectionManager.callBoundAccount(ctx, client, clusterlink.GetOrCreateRoleForEntry, req, resolved); err != nil {
		return nil, err
	}
	if resolved.Role.GetId() <= 0 || resolved.Role.GetZone() != req.Zone {
		return nil, access.ErrForbidden
	}
	return &pb.EnterReq{Zone: req.Zone, RoleId: resolved.Role.Id}, nil
}

func (connectionManager *Manager) send(ctx context.Context, client *connection, action clusterlink.Action, request proto.Message) (clusterlink.Reply, error) {
	var out clusterlink.Reply
	target := client.slot.game.confirmed
	requestPacket, err := clusterlink.EncodeRequest(clusterlink.Command{
		Allocation: target.assignment.AllocationID,
		Gateway:    target.binding.Gateway,
		Token:      target.binding.Token,
		Order:      target.binding.Order,
		Action:     action,
	}, request)
	if err != nil {
		return out, err
	}
	raw := new(wrappers.BytesValue)
	changesRole := action == clusterlink.Enter || action == clusterlink.Leave
	send := connectionManager.App.RPCTo
	if client.enteredRole && !changesRole {
		send = connectionManager.App.RPCToBoundServer
	}
	err = send(ctx, target.assignment.ServerID, "game.Cluster.Dispatch", raw, requestPacket)
	if changesRole && !gameRPCNotSent(err) {
		// game 可能已经处理了进退角色。只有收到有效的 Enter 回包后才能重新确认。
		client.enteredRole = false
	}
	if err != nil {
		return out, err
	}
	err = clusterlink.Decode(raw, &out)
	return out, err
}

// 只认本地未发送或本地名额被拒；远端返回同名错误时，请求已经发出。
func gameRPCNotSent(err error) bool {
	return errors.Is(err, errorcode.ErrRPCNotSent) ||
		errors.Is(err, host.ErrNotReady) ||
		errors.Is(err, host.ErrOverloaded)
}
