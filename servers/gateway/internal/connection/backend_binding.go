package connection

import (
	"context"
	"errors"

	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_frame/errorcode"
	"github.com/haihhhhh/ht_server_frame/placement"
	"github.com/haihhhhh/ht_server_game_template/common/clusterlink"
	"github.com/haihhhhh/ht_server_game_template/common/errcode"
	perror "github.com/topfreegames/pitaya/v2/errors"
)

// confirmed 是后端最后确认的绑定。换绑请求可能已执行但尚未收到回包时，还要保留 pending。
type backendLink struct {
	confirmed backendTarget
	pending   backendTarget
}

type backendTarget struct {
	assignment placement.Assignment
	binding    clusterlink.Binding
}

// attachAccount 找到或分配账号负责人，记录 account 确认的新绑定和登录次序。
func (connectionManager *Manager) attachAccount(ctx context.Context, client *connection) (clusterlink.Binding, error) {
	accountUID := client.binding.Identity.UserID
	assignment, found, err := connectionManager.AccountOwnerRegistry.Lookup(ctx, accountUID)
	if err != nil {
		return clusterlink.Binding{}, err
	}
	if !found {
		assignment, err = clusterlink.SelectCandidate(connectionManager.App, "account", accountUID)
		if err != nil {
			return clusterlink.Binding{}, err
		}
	}
	account := &client.slot.account
	assignment, reply, err := attachOwner(assignment, !found, func(target placement.Assignment, claim bool) (clusterlink.Reply, error) {
		candidate := backendTarget{assignment: target, binding: client.binding}
		return connectionManager.sendAttach(ctx, account, candidate, "account.Accounts.Attach", clusterlink.Command{Claim: claim})
	})
	if err != nil {
		return clusterlink.Binding{}, err
	}
	if !reply.Current.Order.Valid() || !reply.Current.SameConnection(client.binding) || (assignment.Revision != 0 && reply.Current.Order.OwnerRevision != assignment.Revision) {
		return clusterlink.Binding{}, errors.New("account: invalid login binding")
	}
	client.binding.Order = reply.Current.Order
	assignment.Revision = reply.Current.Order.OwnerRevision
	account.confirmed = backendTarget{assignment: assignment, binding: reply.Current}
	account.pending = backendTarget{}
	return reply.Previous, nil
}

type gameAttachMode bool

const (
	resumeExistingGame    gameAttachMode = false
	allocateGameIfMissing gameAttachMode = true
)

// attachGame 在重登时恢复已有 game 绑定，只有进入角色时才为没有归属的玩家分配节点。
func (connectionManager *Manager) attachGame(ctx context.Context, client *connection, mode gameAttachMode) (clusterlink.Binding, error) {
	if _, err := access.FromContext(ctx); err != nil {
		return clusterlink.Binding{}, err
	}
	game := &client.slot.game
	alreadyBound := game.confirmed.binding == client.binding
	if alreadyBound && mode == resumeExistingGame {
		return clusterlink.Binding{}, nil
	}
	if game.pending.assignment.AllocationID != "" {
		return clusterlink.Binding{}, errors.New("login result unconfirmed; reconnect required")
	}
	accountUID := client.binding.Identity.UserID
	assigned, found, err := connectionManager.GameOwnerRegistry.Lookup(ctx, accountUID)
	if err != nil {
		return clusterlink.Binding{}, err
	}
	// Leave 回包超时后，game 可能已经释放归属。显式 Enter 只复用仍是同一次分配的记录。
	if found && alreadyBound {
		previous := game.confirmed.assignment
		if assigned.ServerID != previous.ServerID || assigned.AllocationID != previous.AllocationID {
			client.enteredRole = false
			return clusterlink.Binding{}, perror.NewError(errors.New("角色归属已变更，请重新登录"), "GAME-RELOGIN-REQUIRED")
		}
		return clusterlink.Binding{}, nil
	}
	// 原归属已释放，或当前连接还要重新绑定；之前的 Enter 确认不能沿用。
	client.enteredRole = false
	if !found {
		game.confirmed = backendTarget{}
		if mode == resumeExistingGame {
			return clusterlink.Binding{}, nil
		}
		assigned, err = clusterlink.SelectCandidate(connectionManager.App, "game", accountUID)
		if err != nil {
			return clusterlink.Binding{}, err
		}
	}
	_, reply, err := attachOwner(assigned, !found, func(target placement.Assignment, claim bool) (clusterlink.Reply, error) {
		candidate := backendTarget{assignment: target, binding: client.binding}
		command := clusterlink.Command{Action: clusterlink.Attach, Claim: claim}
		return connectionManager.sendAttach(ctx, game, candidate, "game.Cluster.Dispatch", command)
	})
	if err != nil {
		return clusterlink.Binding{}, err
	}
	game.confirmed = backendTarget{assignment: *reply.Assignment, binding: client.binding}
	game.pending = backendTarget{}
	return reply.Previous, nil
}

// attachOwner 只在候选明确答复“别人已认领，我未绑定”时改投一次；任何 RPC 错误直接返回。
func attachOwner(assignment placement.Assignment, claim bool, send func(placement.Assignment, bool) (clusterlink.Reply, error)) (placement.Assignment, clusterlink.Reply, error) {
	reply, err := send(assignment, claim)
	if err != nil {
		return assignment, reply, err
	}
	if owner := reply.Redirect; owner != nil {
		if !claim || reply.Assignment != nil || owner.Scope != assignment.Scope || owner.ServerID == "" || owner.AllocationID == "" || owner.AllocationID == assignment.AllocationID {
			return assignment, reply, errors.New("connection: invalid ownership redirect")
		}
		assignment = *owner
		reply, err = send(assignment, false)
		if err != nil {
			return assignment, reply, err
		}
	}
	owner := reply.Assignment
	if reply.Redirect != nil || owner == nil || owner.Scope != assignment.Scope || owner.ServerID != assignment.ServerID || owner.AllocationID != assignment.AllocationID {
		return assignment, reply, errors.New("connection: invalid confirmed assignment")
	}
	return assignment, reply, nil
}

// 发出换绑前记住本次目标。回包未知时，旧绑定和本次尝试都留给下线任务核对。
func (connectionManager *Manager) sendAttach(ctx context.Context, link *backendLink, target backendTarget, route string, command clusterlink.Command) (clusterlink.Reply, error) {
	// 再次进入本方法只可能是上个候选明确回复了改投，新目标尚未发送。
	link.pending = backendTarget{}
	command.Allocation = target.assignment.AllocationID
	command.Gateway = target.binding.Gateway
	command.Token = target.binding.Token
	command.Order = target.binding.Order
	packet, err := clusterlink.Encode(command)
	if err != nil {
		return clusterlink.Reply{}, err
	}
	link.pending = target
	response := new(wrappers.BytesValue)
	if err = connectionManager.App.RPCTo(ctx, target.assignment.ServerID, route, response, packet); err != nil {
		code := errorcode.Of(err)
		if errors.Is(err, errorcode.ErrRPCNotSent) || code == errcode.CodePlayerBusy || code == errcode.CodeAccountBusy {
			link.pending = backendTarget{}
		}
		return clusterlink.Reply{}, err
	}
	var reply clusterlink.Reply
	err = clusterlink.Decode(response, &reply)
	return reply, err
}
