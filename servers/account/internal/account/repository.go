package account

import (
	"context"
	"errors"

	"github.com/haihhhhh/ht_server_frame/idgen"
	model "github.com/haihhhhh/ht_server_game_template/common/model/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type repository struct {
	IDGenerator  *idgen.Generator
	DB           *gorm.DB
	BeforeCreate func(context.Context, Identity) error
}

// Find 只查询；不存在时返回 gorm.ErrRecordNotFound，不创建账号。
func (accountRepository *repository) Find(ctx context.Context, id Identity) (*model.Account, error) {
	if !valid(id) {
		return nil, ErrInvalidIdentity
	}
	var value model.Account
	err := accountRepository.DB.WithContext(ctx).Where("channel_id = ? AND subject = ?", id.ChannelID, id.Subject).First(&value).Error
	return &value, err
}

// FindOrCreate 返回已有账号或创建新账号。并发创建同一身份时，唯一键保证最终返回同一账号。
func (accountRepository *repository) FindOrCreate(ctx context.Context, id Identity) (*model.Account, error) {
	if !valid(id) {
		return nil, ErrInvalidIdentity
	}
	// 重复创建返回原账号；准入只针对尚不存在的身份，不改变普通查询语义。
	if existing, err := accountRepository.Find(ctx, id); err == nil {
		return existing, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if accountRepository.BeforeCreate != nil {
		if err := accountRepository.BeforeCreate(ctx, id); err != nil {
			return nil, err
		}
	}
	if accountRepository.IDGenerator == nil {
		return nil, errors.New("account ID generator is not configured")
	}
	accountID, err := accountRepository.IDGenerator.Next()
	if err != nil {
		return nil, err
	}
	value := model.Account{
		ID:        accountID,
		ChannelID: id.ChannelID,
		Subject:   id.Subject,
		Status:    model.Normal,
	}
	if err = accountRepository.DB.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&value).Error; err != nil {
		return nil, err
	}
	return accountRepository.Find(ctx, id)
}
