package game

import (
	"github.com/haihhhhh/ht_server_frame/app"
	"github.com/haihhhhh/ht_server_game_template/servers/game/internal/handler"
	"github.com/topfreegames/pitaya/v2/component"
)

func registerRoutes(
	gameApp *app.App,
	playerSessions *handler.PlayerSessionRPC,
) error {
	return gameApp.RegisterRemote(
		playerSessions,
		component.WithName("Cluster"),
	)
}
