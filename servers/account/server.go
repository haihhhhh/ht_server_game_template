package account

import (
	"time"

	"github.com/haihhhhh/ht_server_frame/app"
	"github.com/haihhhhh/ht_server_frame/host"
	base "github.com/haihhhhh/ht_server_game_template/infrastructure/config"
	"github.com/haihhhhh/ht_server_game_template/infrastructure/runtime"
	"github.com/haihhhhh/ht_server_game_template/servers/account/internal/account"
	"github.com/haihhhhh/ht_server_game_template/servers/account/internal/config"
	"github.com/haihhhhh/ht_server_game_template/servers/account/internal/roles"
)

func Run() error {
	accountConfig, err := config.Read(base.Path("configs/account.json"))
	if err != nil {
		return err
	}
	// TODO(业务扩展)：在此按配置中的 verifier 名称登记项目实现的渠道验证函数。
	channelVerifiers := map[string]account.ChannelVerifier{}
	loginChannels, err := account.NewLoginChannels(accountConfig.Channels, accountConfig.AllowTestLogin, channelVerifiers)
	if err != nil {
		return err
	}
	return runtime.Run("account", accountConfig.Base, func(resources *runtime.Resources) (*app.App, error) {
		return buildAccount(resources, accountConfig, loginChannels)
	})
}

func buildAccount(resources *runtime.Resources, accountConfig config.Config, loginChannels *account.LoginChannels) (*app.App, error) {
	idGenerator, buildErr := resources.OpenIDGenerator(accountConfig.Base)
	if buildErr != nil {
		return nil, buildErr
	}
	if openErr := resources.OpenDatabase(accountConfig.Base); openErr != nil {
		return nil, openErr
	}
	accountOwnerRegistry, buildErr := resources.OpenOwnerRegistry(accountConfig.Base, runtime.AccountOwnerNamespace)
	if buildErr != nil {
		return nil, buildErr
	}
	// AccountManager 管理在线账号。验证登录身份和查询角色档案共用数据库服务。
	accountManager := &account.AccountManager{
		DB:                   resources.DB,
		AccountOwnerRegistry: accountOwnerRegistry,
		MaxAccounts:          accountConfig.MaxAccounts,
		QueueCapacity:        accountConfig.QueueCapacity,
		SaveInterval:         time.Duration(accountConfig.SaveSeconds) * time.Second,
	}
	accountApp, buildErr := runtime.NewApp(
		"account",
		"",
		accountConfig.Base,
		resources,
		host.Entry{
			Name:      "accounts",
			Module:    accountManager,
			DependsOn: []string{"database"},
		},
	)
	if buildErr != nil {
		return nil, buildErr
	}
	accountService := &account.Service{
		IDGenerator:   idGenerator,
		DB:            resources.DB,
		LoginChannels: loginChannels,
	}
	roleService := &roles.Service{
		DB:          resources.DB,
		IDGenerator: idGenerator,
		MaxPerZone:  accountConfig.RolesPerZone,
		Zones:       accountConfig.Zones,
	}
	return accountApp, registerRoutes(accountApp, accountManager, accountService, roleService, accountOwnerRegistry)
}
