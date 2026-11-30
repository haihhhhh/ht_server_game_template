// 【通常无需修改｜进入游戏】加载 account 选定的角色，首次进入时准备玩法数据，全部组件恢复后才接受业务请求。
// 编号对照：docs/business-request-flow.md；TODO(业务扩展) 表示项目续写位置，不表示现有功能未完成。
package player

import (
	"context"
	"errors"

	"github.com/haihhhhh/ht_server_game_template/servers/game/internal/player/modules"
	_ "github.com/haihhhhh/ht_server_game_template/servers/game/internal/player/modules/generated"
	"github.com/haihhhhh/ht_server_game_template/servers/game/internal/player/modules/profile"
	"github.com/haihhhhh/ht_server_game_template/servers/game/internal/player/storage"
)

// currentRoleForEnter 允许省略已在线角色的 ID，准入检查始终使用实际角色；切换角色须先退出。
func (onlinePlayer *Player) currentRoleForEnter(zone string, requestedRoleID int64) (int64, error) {
	role := onlinePlayer.profile.Role()
	if zone != role.Zone || (requestedRoleID != 0 && requestedRoleID != role.ID) {
		return 0, errors.New("Player: leave current role first")
	}
	return role.ID, nil
}

func (playerManager *PlayerManager) load(ctx context.Context, accountID int64, zone string, roleID int64, onlinePlayer *Player) error {
	data, err := storage.Load(ctx, playerManager.DB, accountID, zone, roleID)
	if err != nil {
		return err
	}
	components, err := modules.Load(
		data.Role,
		data,
		modules.World{
			App:               playerManager.App,
			BossOwnerRegistry: playerManager.BossOwnerRegistry,
		},
		playerManager.ConfigTables,
		modules.PlayerTime{
			BusinessNow:    playerManager.Clock.Now,
			OnlineDuration: onlinePlayer.onlineDuration,
		},
	)
	if err != nil {
		return err
	}
	profileModule, err := profile.Feature.Get(components)
	if err != nil {
		return err
	}
	*onlinePlayer = Player{
		playerManager: playerManager,
		profile:       profileModule,
		components:    components,
	}
	onlinePlayer.startTimers()
	onlinePlayer.components.Enter(playerManager.Clock.Now())
	onlinePlayer.ready = true
	return nil
}

func (playerManager *PlayerManager) save(onlinePlayer *Player, final bool) error {
	role := onlinePlayer.profile.Role()
	return onlinePlayer.saver.SubmitChanges(playerManager.DB, role.AccountID, role.ID, onlinePlayer.components.Modules, final)
}
