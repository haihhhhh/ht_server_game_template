package storage

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/haihhhhh/ht_server_game_template/common/errcode"
	"github.com/haihhhhh/ht_server_game_template/common/gamedata"
	model "github.com/haihhhhh/ht_server_game_template/common/model/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// roleForEnter 让已有角色直接加载；只有 account 新建的角色才需要加锁并写入初始数据。
func roleForEnter(db *gorm.DB, accountID int64, zone string, roleID int64) (model.Role, error) {
	if accountID <= 0 || roleID <= 0 || zone == "" || len(zone) > 64 || !utf8.ValidString(zone) ||
		strings.TrimSpace(zone) != zone || strings.IndexFunc(zone, unicode.IsControl) >= 0 {
		return model.Role{}, errcode.RoleForbidden()
	}
	role, err := findEntryRole(db, accountID, zone, roleID, false)
	if err != nil || !role.NeedsGameInit {
		return role, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		return initializeEntryRole(tx, accountID, zone, roleID, &role)
	})
	return role, err
}

func initializeEntryRole(tx *gorm.DB, accountID int64, zone string, roleID int64, role *model.Role) error {
	// 等锁期间另一次进入可能已完成初始化，必须读取锁住的角色再决定是否发放。
	lockedRole, readErr := findEntryRole(tx, accountID, zone, roleID, true)
	if readErr != nil {
		return readErr
	}
	*role = lockedRole
	if !role.NeedsGameInit {
		return nil
	}
	if initErr := initializeGameData(tx, role.ID); initErr != nil {
		return initErr
	}
	if updateErr := tx.Model(role).Update("needs_game_init", false).Error; updateErr != nil {
		return updateErr
	}
	role.NeedsGameInit = false
	return nil
}

// findEntryRole 在 game 内复核账号状态、角色归属、区服和角色状态；首次初始化时锁住角色行。
func findEntryRole(db *gorm.DB, accountID int64, zone string, roleID int64, forUpdate bool) (model.Role, error) {
	activeAccount := db.Model(&model.Account{}).Select("id").Where("id = ? AND status = ?", accountID, model.Normal)
	query := db.Where("id = ? AND account_id IN (?) AND zone = ?", roleID, activeAccount, zone)
	if forUpdate {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var role model.Role
	err := query.Take(&role).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Role{}, errcode.RoleForbidden()
	}
	if err != nil {
		return model.Role{}, err
	}
	if role.Status != model.Normal || role.Zone != zone {
		return model.Role{}, errcode.RoleForbidden()
	}
	return role, nil
}

// TODO(业务扩展)：新角色首次进入需要的初始数据在这里写入。事务回滚后可以重新进入。
func initializeGameData(tx *gorm.DB, roleID int64) error {
	if err := tx.Create(&model.PlayerProfile{RoleID: roleID}).Error; err != nil {
		return err
	}
	if err := tx.Create(&model.PlayerChallenge{
		RoleID:    roleID,
		Remaining: 3,
	}).Error; err != nil {
		return err
	}
	return tx.Create(&model.PlayerItem{
		RoleID: roleID,
		ItemID: gamedata.StarterExpItemID,
		Count:  5,
	}).Error
}
