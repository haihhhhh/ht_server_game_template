package account

import (
	"github.com/haihhhhh/ht_server_frame/app"
	"github.com/haihhhhh/ht_server_frame/placement"
	"github.com/haihhhhh/ht_server_game_template/servers/account/internal/account"
	"github.com/haihhhhh/ht_server_game_template/servers/account/internal/handler"
	"github.com/haihhhhh/ht_server_game_template/servers/account/internal/roles"
	"github.com/topfreegames/pitaya/v2/component"
)

func registerRoutes(
	accountApp *app.App,
	accountManager *account.AccountManager,
	accountService *account.Service,
	roleService *roles.Service,
	accountOwnerRegistry *placement.Registry,
) error {
	if err := accountApp.RegisterRemote(
		&handler.CredentialRPC{
			App:            accountApp,
			AccountService: accountService,
		},
		component.WithName("Credentials"),
	); err != nil {
		return err
	}
	return accountApp.RegisterRemote(
		&handler.AccountSessionRPC{
			App:                  accountApp,
			AccountManager:       accountManager,
			AccountOwnerRegistry: accountOwnerRegistry,
			RoleService:          roleService,
		},
		component.WithName("Accounts"),
	)
}
