// 【通常无需修改｜进入游戏】把已经查出的数据交给各组件恢复，全部 AfterLoad 成功后返回组件集合；此处不查询数据库。
// 编号对照：docs/business-request-flow.md；TODO(业务扩展) 表示项目续写位置，不表示现有功能未完成。
// modules 管理玩家组件的装配和生命周期。具体业务包只向这里登记，公共代码不导入业务包。
package modules

import (
	"fmt"
	"time"

	"github.com/haihhhhh/ht_server_frame/tables"
	"github.com/haihhhhh/ht_server_game_template/common/gamedata"
	model "github.com/haihhhhh/ht_server_game_template/common/model/database"
)

// Loader 在 game 启动时装配，各玩家共用；每次 Load 只创建当前角色的组件。
type Loader struct {
	ConfigTables *tables.Module[gamedata.Data]
	// 每恢复一个组件就传入该实例，供 game 接入该组件需要的外部服务。
	BindServices func(Module)
}

// PlayerTime 只提供一个业务日期；在线多久是时长，不能拿来当日期。
type PlayerTime struct {
	BusinessNow    func() time.Time
	OnlineDuration func() time.Duration
}

// PlayerComponents 保存当前角色的组件、业务时钟和配置快照。
type PlayerComponents struct {
	Manager
	PlayerTime
	ReplyPushes
	// 每个请求开始时更新一次；组件共享这个位置，整次请求使用同一版配置。
	Config       gamedata.Data
	configSource *tables.Module[gamedata.Data]
	instances    []Module
}

func (loader Loader) Load(role model.Role, data *LoadData, playerTime PlayerTime) (*PlayerComponents, error) {
	if playerTime.BusinessNow == nil || playerTime.OnlineDuration == nil {
		return nil, fmt.Errorf("player components require a game clock and an online timer")
	}
	order, err := ordered()
	if err != nil {
		return nil, err
	}
	components := &PlayerComponents{
		PlayerTime:   playerTime,
		configSource: loader.ConfigTables,
		instances:    make([]Module, len(order)),
	}
	if err = components.RefreshConfig(); err != nil {
		return nil, err
	}
	for _, f := range order {
		module, err := f.restore(components, role, data)
		if err != nil {
			return nil, fmt.Errorf("restore player component %s: %w", f.Name, err)
		}
		if loader.BindServices != nil {
			loader.BindServices(module)
		}
		components.instances[f.slot] = module
		components.Modules = append(components.Modules, module)
		if handler, ok := module.(tickHandler); ok {
			components.tickHandlers = append(components.tickHandlers, handler)
		}
	}
	if err = components.AfterLoad(); err != nil {
		return nil, err
	}
	return components, nil
}

// RefreshConfig 只在所属玩家循环内调用；每次只替换只读入口，背包和角色共用此地址。
func (components *PlayerComponents) RefreshConfig() error {
	if components.configSource == nil {
		return fmt.Errorf("player configuration tables are missing")
	}
	snapshot, err := components.configSource.Snapshot()
	if err != nil {
		return err
	}
	components.Config = snapshot.Value()
	return nil
}
