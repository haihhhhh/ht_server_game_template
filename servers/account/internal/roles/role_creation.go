package roles

import (
	"context"
	"errors"

	"github.com/haihhhhh/ht_server_game_template/common/errcode"
	model "github.com/haihhhhh/ht_server_game_template/common/model/database"
	"github.com/haihhhhh/ht_server_game_template/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CreateRole 响应显式建角；已有角色也会尝试创建新角色，每区上限由数据库事务核对。
func (roleService *Service) CreateRole(ctx context.Context, accountID int64, zone, name string) (*model.Role, error) {
	return roleService.createRole(ctx, accountID, zone, name, false)
}

// GetOrCreateRoleForEntry 处理未指定角色的首次进入：有一个就选它，没有才建档，多个则由客户端选择。
func (roleService *Service) GetOrCreateRoleForEntry(ctx context.Context, accountID int64, zone string) (*model.Role, error) {
	return roleService.createRole(ctx, accountID, zone, "", true)
}

func (roleService *Service) createRole(ctx context.Context, accountID int64, zone, name string, useExisting bool) (*model.Role, error) {
	if accountID <= 0 || (name != "" && !ValidText(name, 64)) {
		return nil, errcode.RoleForbidden()
	}
	if err := roleService.CheckZone(zone, true); err != nil {
		return nil, err
	}
	return database.RunAndWait(ctx, roleService.DB, database.AccountKey(accountID), int64(len(zone)+len(name))+256, func(db *gorm.DB) (*model.Role, error) {
		var role model.Role
		err := db.Transaction(func(tx *gorm.DB) error {
			// 建角请求超时后，原节点的事务可能在归属释放时仍未结束。
			// 先锁同一条账号记录，再查区内角色，避免两笔事务同时使用最后一个名额。
			var account model.Account
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "status").First(&account, "id = ?", accountID).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errcode.RoleForbidden()
			}
			if err != nil {
				return err
			}
			if account.Status != model.Normal {
				return errcode.RoleForbidden()
			}
			rolesInZone := tx.Where("account_id = ? AND zone = ?", accountID, zone)
			if useExisting {
				var existing []model.Role
				if err = rolesInZone.Limit(2).Find(&existing).Error; err != nil {
					return err
				}
				if len(existing) > 1 {
					return errcode.ChooseRole()
				}
				if len(existing) == 1 {
					role = existing[0]
					if role.Status != model.Normal {
						return errcode.RoleForbidden()
					}
					return nil
				}
			} else {
				var count int64
				if err = rolesInZone.Model(&model.Role{}).Count(&count).Error; err != nil {
					return err
				}
				if count >= int64(roleService.MaxPerZone) {
					return errcode.RoleLimit()
				}
			}
			roleID, err := roleService.IDGenerator.Next()
			if err != nil {
				return err
			}
			// 选服只读取这份角色档案，玩法数据由 game 在首次进入时初始化。
			role = model.Role{
				ID:            roleID,
				AccountID:     accountID,
				Zone:          zone,
				Name:          name,
				Status:        model.Normal,
				NeedsGameInit: true,
			}
			return tx.Create(&role).Error
		})
		return &role, err
	})
}
