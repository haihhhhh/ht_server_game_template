// game 是游戏服唯一装配入口；业务细节位于本服务 internal。
package game

import (
	"time"

	"github.com/haihhhhh/ht_server_frame/app"
	"github.com/haihhhhh/ht_server_frame/host"
	base "github.com/haihhhhh/ht_server_game_template/infrastructure/config"
	"github.com/haihhhhh/ht_server_game_template/infrastructure/runtime"
	"github.com/haihhhhh/ht_server_game_template/servers/game/internal/config"
	"github.com/haihhhhh/ht_server_game_template/servers/game/internal/handler"
	"github.com/haihhhhh/ht_server_game_template/servers/game/internal/player"
	"github.com/haihhhhh/ht_server_game_template/servers/game/internal/player/modules"
	"github.com/haihhhhh/ht_server_game_template/servers/game/internal/player/modules/challenge"
)

func Run() error {
	gameConfig, err := config.Read(base.Path("configs/game.json"))
	if err != nil {
		return err
	}
	return runtime.Run("game", gameConfig.Base, func(resources *runtime.Resources) (*app.App, error) {
		return buildGame(resources, gameConfig)
	})
}

func buildGame(resources *runtime.Resources, gameConfig config.Config) (*app.App, error) {
	// 项目后续给装备等玩法对象发号时，可使用本进程独占的发号节点。
	if _, buildErr := resources.OpenIDGenerator(gameConfig.Base); buildErr != nil {
		return nil, buildErr
	}
	if openErr := resources.OpenDatabase(gameConfig.Base); openErr != nil {
		return nil, openErr
	}
	if openErr := resources.OpenTables(gameConfig.Base); openErr != nil {
		return nil, openErr
	}
	gameOwnerRegistry, buildErr := resources.OpenOwnerRegistry(gameConfig.Base, runtime.GameOwnerNamespace)
	if buildErr != nil {
		return nil, buildErr
	}
	bossOwnerRegistry, buildErr := resources.OpenOwnerRegistry(gameConfig.Base, runtime.BossOwnerNamespace)
	if buildErr != nil {
		return nil, buildErr
	}

	playerManager := &player.PlayerManager{
		Clock:         resources.Clock,
		DB:            resources.DB,
		MaxPlayers:    gameConfig.MaxPlayers,
		QueueCapacity: gameConfig.PlayerQueue,
		TickInterval:  time.Duration(gameConfig.TickMS) * time.Millisecond,
		SaveInterval:  time.Duration(gameConfig.SaveSeconds) * time.Second,
	}
	playerSessions := &handler.PlayerSessionRPC{
		PlayerManager:     playerManager,
		GameOwnerRegistry: gameOwnerRegistry,
	}
	gameApp, buildErr := runtime.NewApp(
		"game",
		"",
		gameConfig.Base,
		resources,
		host.Entry{
			Name:      "players",
			Module:    playerManager,
			DependsOn: []string{"database", "tables"},
		},
		host.Entry{
			Name:      "player_sessions",
			Module:    &handler.PlayerSessionsLifecycle{Sessions: playerSessions},
			DependsOn: []string{"players"},
		},
	)
	if buildErr != nil {
		return nil, buildErr
	}
	playerManager.App = gameApp
	playerManager.ComponentLoader = modules.Loader{
		ConfigTables: resources.Data,
		BindServices: func(module modules.Module) {
			if challengeModule, ok := module.(*challenge.Module); ok {
				challengeModule.BindWorld(gameApp, bossOwnerRegistry)
			}
		},
	}
	playerSessions.App = gameApp
	return gameApp, registerRoutes(gameApp, playerSessions)
}
