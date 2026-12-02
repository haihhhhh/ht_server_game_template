// 【通常无需修改｜S02】收集各组件的独立保存副本，作为同账号 DB 任务提交；入队成功不等于数据库已保存成功。
// 编号对照：docs/business-request-flow.md；TODO(业务扩展) 表示项目续写位置，不表示现有功能未完成。
package storage

import (
	"context"
	"errors"
	"log/slog"

	"github.com/haihhhhh/ht_server_frame/observability"
	"github.com/haihhhhh/ht_server_game_template/infrastructure/database"
	"github.com/haihhhhh/ht_server_game_template/servers/game/internal/player/modules"
	"gorm.io/gorm"
)

// 每份组件快照的固定队列估值，变长数据的占用由组件另计。
const snapshotBaseBytes int64 = 128

// Saver 属于一个在线玩家。没有新变化或入队失败时，退出流程仍能等到上次提交的结果。
type Saver struct {
	LastSubmitted <-chan error
}

type componentSnapshot struct {
	name string
	save *modules.Save
}

// SubmitChanges 在定期保存和下线时都只收集变化；final 仅用于标记下线日志。
func (saver *Saver) SubmitChanges(dbService *database.Service, accountID, roleID int64, playerModules []modules.Module, final bool) error {
	snapshots := make([]componentSnapshot, 0, len(playerModules))
	changed := make([]modules.Module, 0, len(playerModules))
	var size int64
	for _, module := range playerModules {
		if job := module.Snapshot(); job != nil {
			snapshots = append(snapshots, componentSnapshot{name: module.Name(), save: job})
			changed = append(changed, module)
			size += snapshotBaseBytes + int64(max(0, job.ExtraBytes))
		}
	}
	if len(snapshots) == 0 {
		return nil
	}
	batch := observability.RequestContext(context.Background())
	log := observability.Logger(batch).With("role_id", roleID, "final", final)
	done, err := dbService.Submit(batch, database.AccountKey(accountID), size, func(db *gorm.DB) error {
		return writeSnapshots(db, log, snapshots)
	})
	if err != nil {
		log.Error("Failed to enqueue player save", "component", "player", "stage", "enqueue", "kind", "queue_rejected")
		return err
	}
	saver.LastSubmitted = done
	log.Debug("Player save queued", "component", "player", "stage", "enqueue", "modules", len(snapshots))
	for _, module := range changed {
		module.OnSaveQueued()
	}
	return nil
}

// DB 队列只接收快照，不访问仍在玩家循环内使用的组件。
func writeSnapshots(db *gorm.DB, log *slog.Logger, snapshots []componentSnapshot) error {
	failed := 0
	for _, snapshot := range snapshots {
		if err := snapshot.save.Write(db); err != nil {
			failed++
			log.Error("Player component save failed", "component", snapshot.name, "stage", "write", "kind", "database_error")
		}
	}
	if failed > 0 {
		log.Error("One or more player modules failed to save", "component", "player", "stage", "write", "failed_modules", failed)
		return errors.New("Player: module save failed")
	}
	log.Debug("Player save completed", "component", "player", "stage", "write", "modules", len(snapshots))
	return nil
}
