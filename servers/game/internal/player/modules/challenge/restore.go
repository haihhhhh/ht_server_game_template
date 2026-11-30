package challenge

import (
	"github.com/haihhhhh/ht_server_frame/app"
	"github.com/haihhhhh/ht_server_frame/placement"
	model "github.com/haihhhhh/ht_server_game_template/common/model/database"
	"github.com/haihhhhh/ht_server_game_template/servers/game/internal/player/modules"
)

// TODO(业务扩展)：恢复函数返回的组件会自动参加生命周期和保存；必须返回完整组件；缺失或依赖错误会让玩家加载失败。
var Feature = modules.Register(modules.Definition{
	Name:  "challenge",
	After: "online_stats",
}, restoreChallenge)

func restoreChallenge(_ *modules.PlayerComponents, role model.Role, data *modules.LoadData) (*Module, error) {
	challenges := New(role.ID)
	challenges.zone = role.Zone
	challenges.Restore(data.Challenge, data.ChallengeMissing)

	return challenges, nil
}

// BindWorld 把 game 的 RPC 入口和 Boss 归属表接给当前角色的挑战组件。
func (challengeModule *Module) BindWorld(gameApp *app.App, bossOwnerRegistry *placement.Registry) {
	challengeModule.gameApp = gameApp
	challengeModule.bossOwnerRegistry = bossOwnerRegistry
}
