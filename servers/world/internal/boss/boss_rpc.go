package boss

import (
	"context"
	"strings"

	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_frame/app"
	"github.com/haihhhhh/ht_server_frame/execution"
	"github.com/haihhhhh/ht_server_frame/placement"
	"github.com/haihhhhh/ht_server_game_template/common/clusterlink"
	"github.com/haihhhhh/ht_server_game_template/common/errcode"
	"github.com/haihhhhh/ht_server_game_template/common/worldlink"
	"github.com/topfreegames/pitaya/v2/component"
)

// 服务认证交给 NATS；此入口仍检查参数和 Boss 归属，不把内部调用当作玩家登录证明。
// BossRPC 接收 game 发来的公共 Boss 请求。
type BossRPC struct {
	component.Base
	App         *app.App
	BossService *Service
}

func validScope(scope string) bool {
	return strings.HasPrefix(scope, "boss:") && len(scope) > len("boss:") && len(scope) <= 256
}

// Claim 预留本地容量并准备 Boss，只返回归属。攻击始终通过另一次普通 RPC 执行。
func (bossHandler *BossRPC) Claim(ctx context.Context, request *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	return app.HandleRequest(ctx, bossHandler.App, "Boss.Claim", app.NoSessionRequired, request, bossHandler.claimBoss)
}

func (bossHandler *BossRPC) claimBoss(ctx context.Context, request *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	var candidate placement.Assignment
	if clusterlink.Decode(request, &candidate) != nil || !validScope(candidate.Scope) || candidate.AllocationID == "" || len(candidate.AllocationID) > 128 || candidate.ServerID != bossHandler.App.ServerID() {
		return nil, execution.ErrInvalid
	}
	owner, err := bossHandler.BossService.claim(ctx, candidate)
	if err != nil {
		return nil, err
	}
	return clusterlink.Encode(owner)
}

func (bossHandler *BossRPC) Attack(ctx context.Context, request *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	return app.HandleRequest(ctx, bossHandler.App, "Boss.Attack", app.NoSessionRequired, request, bossHandler.attackBoss)
}

func (bossHandler *BossRPC) attackBoss(ctx context.Context, request *wrappers.BytesValue) (*wrappers.BytesValue, error) {
	var attack worldlink.Attack
	if clusterlink.Decode(request, &attack) != nil {
		return nil, access.ErrForbidden
	}
	if !validScope(attack.Scope) || attack.Damage < 1 || attack.Damage > 100 || attack.Allocation == "" {
		return nil, execution.ErrInvalid
	}
	if err := bossHandler.BossService.waitReady(ctx, attack.Scope, attack.Allocation); err != nil {
		return nil, err
	}
	out, err := bossHandler.BossService.loop.Call(ctx, attack.Scope, 512, func(task context.Context, state *bossState) (any, error) {
		return state.applyAttack(task, attack)
	})
	if err != nil {
		return nil, errcode.Public(err)
	}
	return clusterlink.Encode(out.(worldlink.Result))
}

// 扣血只能在该 Boss 的业务循环中执行。
func (state *bossState) applyAttack(ctx context.Context, attack worldlink.Attack) (worldlink.Result, error) {
	if state.assignment.AllocationID != attack.Allocation {
		return worldlink.Result{}, access.ErrForbidden
	}
	if taskErr := ctx.Err(); taskErr != nil {
		return worldlink.Result{}, taskErr
	}
	// TODO(业务扩展)：Boss 伤害、死亡等规则在本 Boss 的循环内执行，修改后标记 dirty。
	if state.data.HP <= 0 {
		return worldlink.Result{}, errcode.ErrBossDefeated
	}
	state.data.HP = max(0, state.data.HP-attack.Damage)
	state.dirty = true
	return worldlink.Result{HP: state.data.HP}, nil
}
