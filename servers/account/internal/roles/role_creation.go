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

type creationMode uint8

const (
	createNewRole creationMode = iota
	reuseSingleRole
)

// CreateRole 响应显式建角；已有角色也会尝试创建新角色，每区上限由数据库事务核对。
func (roleService *Service) CreateRole(ctx context.Context, accountID int64, zone, name string) (*model.Role, error) {
	return roleService.createRole(ctx, accountID, zone, name, createNewRole)
}

// GetOrCreateRoleForEntry 处理未指定角色的首次进入：有一个就选它，没有才建档，多个则由客户端选择。
func (roleService *Service) GetOrCreateRoleForEntry(ctx context.Context, accountID int64, zone string) (*model.Role, error) {
	return roleService.createRole(ctx, accountID, zone, "", reuseSingleRole)
}

func (roleService *Service) createRole(ctx context.Context, accountID int64, zone, name string, mode creationMode) (*model.Role, error) {
	if accountID <= 0 || (name != "" && !ValidText(name, 64)) {
		return nil, errcode.RoleForbidden()
	}
	if err := roleService.requireOpenZone(zone); err != nil {
		return nil, err
	}
	return database.RunAndWait(ctx, roleService.DB, database.AccountKey(accountID), int64(len(zone)+len(name))+256, func(db *gorm.DB) (*model.Role, error) {
		var role *model.Role
		err := db.Transaction(func(tx *gorm.DB) error {
			var writeErr error
			role, writeErr = roleService.selectOrCreateInTransaction(tx, accountID, zone, name, mode)
			return writeErr
		})
		return role, err
	})
}

func (roleService *Service) selectOrCreateInTransaction(tx *gorm.DB, accountID int64, zone, name string, mode creationMode) (*model.Role, error) {
	// 原节点的事务可能在归属释放后仍未结束。锁住账号，再核对区内角色名额。
	var account model.Account
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "status").First(&account, "id = ?", accountID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errcode.RoleForbidden()
	}
	if err != nil {
		return nil, err
	}
	if account.Status != model.Normal {
		return nil, errcode.RoleForbidden()
	}
	rolesInZone := tx.Where("account_id = ? AND zone = ?", accountID, zone)
	if mode == reuseSingleRole {
		var existing []model.Role
		if err = rolesInZone.Limit(2).Find(&existing).Error; err != nil {
			return nil, err
		}
		switch len(existing) {
		case 0:
			// 首次进入这个区，下面创建基础档案。
		case 1:
			if existing[0].Status != model.Normal {
				return nil, errcode.RoleForbidden()
			}
			return &existing[0], nil
		default:
			return nil, errcode.ChooseRole()
		}
	} else {
		var count int64
		if err = rolesInZone.Model(&model.Role{}).Count(&count).Error; err != nil {
			return nil, err
		}
		if count >= int64(roleService.MaxPerZone) {
			return nil, errcode.RoleLimit()
		}
	}
	roleID, err := roleService.IDGenerator.Next()
	if err != nil {
		return nil, err
	}
	// 选服只读取角色档案，玩法数据由 game 在首次进入时初始化。
	role := &model.Role{
		ID:            roleID,
		AccountID:     accountID,
		Zone:          zone,
		Name:          name,
		Status:        model.Normal,
		NeedsGameInit: true,
	}
	return role, tx.Create(role).Error
}
