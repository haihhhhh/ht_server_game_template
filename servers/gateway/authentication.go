package gateway

import (
	"errors"

	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_frame/app"
	"github.com/haihhhhh/ht_server_frame/errorcode"
	"github.com/haihhhhh/ht_server_game_template/servers/gateway/internal/connection"
	perror "github.com/topfreegames/pitaya/v2/errors"
)

// authenticationError 只允许已约定的账号业务码通过，丢弃远端消息及附带信息。
func authenticationError(err error) error {
	switch code := errorcode.Of(err); code {
	case "GAME-ACCOUNT-BANNED", "GAME-REGISTRATION-DENIED", errorcode.Overloaded:
		return perror.NewError(errors.New(code), code)
	default:
		return nil
	}
}

func configureAuthentication(gatewayApp *app.App, connectionManager *connection.Manager, maxSessions int) error {
	return gatewayApp.ConfigureAuthentication(
		access.Options{
			Scope:             access.ScopeLocal,
			Policy:            access.ReplaceOld,
			MaxSessions:       maxSessions,
			PublicError:       authenticationError,
			BeforeBind:        connectionManager.ReserveConnection,
			OnDisconnected:    connectionManager.OnDisconnected,
			DisconnectWorkers: connection.DisconnectQueueCount,
		},
	)
}
