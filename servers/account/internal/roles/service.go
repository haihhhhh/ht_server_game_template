// TODO(业务扩展)：在此增加选服页所需的角色档案查询，在线玩法数据由 game 加载。
// 编号对照：docs/business-request-flow.md；TODO(业务扩展) 表示项目续写位置，不表示现有功能未完成。
package roles

import (
	"context"

	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_frame/idgen"
	model "github.com/haihhhhh/ht_server_game_template/common/model/database"
	"github.com/haihhhhh/ht_server_game_template/infrastructure/database"
	"gorm.io/gorm"
)

const MaxRolesPerZone = 100

type Service struct {
	DB          *database.Service
	IDGenerator *idgen.Generator
	MaxPerZone  int
	Zones       []Zone
}

func (roleService *Service) CheckZone(id string, entering bool) error {
	for _, z := range roleService.Zones {
		if z.ID == id && (!entering || z.Open) {
			return nil
		}
	}
	return access.ErrForbidden
}

// ListRolesInZone 按账号和区服查询角色档案。roleID 非零时只查指定角色。
func (roleService *Service) ListRolesInZone(ctx context.Context, accountID int64, zone string, roleID int64) ([]model.Role, error) {
	if accountID <= 0 || roleID < 0 {
		return nil, access.ErrForbidden
	}
	if err := roleService.CheckZone(zone, false); err != nil {
		return nil, err
	}
	values, err := database.RunAndWait(ctx, roleService.DB, database.AccountKey(accountID), 256, func(db *gorm.DB) ([]model.Role, error) {
		var values []model.Role
		query := db.Where("account_id = ? AND zone = ?", accountID, zone)
		if roleID != 0 {
			query = query.Where("id = ?", roleID)
		}
		err := query.Order("created_at,id").Limit(MaxRolesPerZone + 1).Find(&values).Error
		return values, err
	})
	if err != nil {
		return nil, err
	}
	if len(values) > MaxRolesPerZone {
		return nil, access.ErrForbidden
	}
	return values, nil
}

// RolesInConfiguredZones 一次读取选服页所需的角色摘要，每个区沿用角色列表的显示顺序。
func (roleService *Service) RolesInConfiguredZones(ctx context.Context, accountID int64) ([]model.Role, error) {
	if accountID <= 0 {
		return nil, access.ErrForbidden
	}
	zoneIDs := make([]string, 0, len(roleService.Zones))
	for _, zone := range roleService.Zones {
		zoneIDs = append(zoneIDs, zone.ID)
	}
	limit := len(zoneIDs) * MaxRolesPerZone
	return database.RunAndWait(ctx, roleService.DB, database.AccountKey(accountID), 256, func(db *gorm.DB) ([]model.Role, error) {
		var roles []model.Role
		err := db.Select("id", "zone", "name", "status").Where("account_id = ? AND zone IN ?", accountID, zoneIDs).
			Order("created_at,id").Limit(limit + 1).Find(&roles).Error
		if err != nil {
			return nil, err
		}
		if len(roles) > limit {
			return nil, access.ErrForbidden
		}
		return roles, nil
	})
}
