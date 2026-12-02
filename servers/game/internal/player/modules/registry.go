// 【通常无需修改｜启动装配】收集各业务包的组件登记和前置顺序，提供 Feature.Get；新增组件在自己的 restore.go 登记。
// 编号对照：docs/business-request-flow.md；TODO(业务扩展) 表示项目续写位置，不表示现有功能未完成。
package modules

import (
	"fmt"
	"sort"
	"sync"
)

type Definition struct {
	Name  string
	After string
}

type factory struct {
	Definition
	slot    int
	restore func(*PlayerComponents, *LoadData) (Module, error)
}

var factories []factory

// Feature 是业务包登记时得到的类型化引用，不按字符串查找其他组件。
type Feature[T Module] struct {
	slot int
	name string
}

func (feature Feature[T]) Get(components *PlayerComponents) (T, error) {
	if feature.name != "" && components != nil && feature.slot < len(components.instances) {
		if module, ok := components.instances[feature.slot].(T); ok {
			return module, nil
		}
	}
	var zero T
	return zero, fmt.Errorf("required player component %q is missing; check initialization order", feature.name)
}

// Register 在 Go 包初始化时登记一次恢复方法。装配成功的组件自动参与 Tick、下线和保存。
func Register[T interface {
	Module
	comparable
}](definition Definition, restore func(*PlayerComponents, *LoadData) (T, error)) Feature[T] {
	slot := len(factories)
	factories = append(factories, factory{
		Definition: definition,
		slot:       slot,
		restore: func(components *PlayerComponents, data *LoadData) (Module, error) {
			result, err := restore(components, data)
			var zero T
			if err != nil {
				return nil, err
			}
			if result == zero {
				return nil, fmt.Errorf("required player component %s is nil after restore", definition.Name)
			}
			return result, nil
		},
	})
	return Feature[T]{slot: slot, name: definition.Name}
}

var ordered = sync.OnceValues(orderFactories)

// ValidateDependencies 在 game 启动时检查已登记的组件，玩家进入时复用同一份装配顺序。
func ValidateDependencies() error {
	_, err := ordered()
	return err
}

func orderFactories() ([]factory, error) {
	pending := append([]factory(nil), factories...)
	sort.Slice(pending, func(i, j int) bool { return pending[i].Name < pending[j].Name })
	seen := map[string]bool{"": true}
	var result []factory
	for len(pending) > 0 {
		next := -1
		for i, f := range pending {
			if seen[f.Name] {
				return nil, fmt.Errorf("duplicate player component %s", f.Name)
			}
			if seen[f.After] {
				next = i
				break
			}
		}
		if next < 0 {
			return nil, fmt.Errorf("player component %s has a missing or cyclic dependency on %s", pending[0].Name, pending[0].After)
		}
		f := pending[next]
		seen[f.Name] = true
		result = append(result, f)
		pending = append(pending[:next], pending[next+1:]...)
	}
	return result, nil
}
