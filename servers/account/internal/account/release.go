package account

import (
	"context"
	"errors"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/haihhhhh/ht_server_frame/placement"
	"github.com/haihhhhh/ht_server_game_template/common/clusterlink"
	"github.com/haihhhhh/ht_server_game_template/infrastructure/database"
)

const ownershipReleaseInterval = 3 * time.Second

// beginRelease 仅在当前连接断开时启动退出。停服或首次关联失败传 nil，直接回收该条目。
// 已开始退出的条目共用同一个完成信号。在线账号收到旧连接通知时返回 false。
func (accountManager *AccountManager) beginRelease(accountID int64, accountEntry *accountSlot, disconnected *clusterlink.Binding) bool {
	accountManager.mu.Lock()
	if accountEntry.leaving {
		accountManager.mu.Unlock()
		return true
	}
	if disconnected != nil && !accountEntry.state.binding.SameConnection(*disconnected) {
		accountManager.mu.Unlock()
		return false
	}
	accountEntry.leaving = true
	accountManager.mu.Unlock()
	accountEntry.loop.BeginStop()
	go accountManager.finishRelease(accountID, accountEntry)
	return true
}

// finishRelease 独立于断线 RPC 运行，等账号循环结束，再处理最后保存和归属释放。
func (accountManager *AccountManager) finishRelease(accountID int64, accountEntry *accountSlot) {
	defer func() {
		if recover() != nil {
			slog.Error("Account logout task panicked",
				"component", "account", "account_id", accountID,
				"kind", "panic", "stack", string(debug.Stack()))
		}
	}()
	// 停服可能遇到正在申请归属的首次登录。等结果明确后再决定是否操作 etcd。
	accountEntry.op.Lock()
	releaseOnExit := accountEntry.releaseOnExit
	accountEntry.op.Unlock()
	// 必须先等旧业务实际停止，才能释放归属并允许重新加载。
	_ = accountEntry.loop.Stop(context.Background())
	if !releaseOnExit {
		accountManager.removeSlot(accountID, accountEntry)
		return
	}
	defer accountManager.releaseOwnership(accountID, accountEntry)
	if err := accountManager.saveBeforeRelease(accountID, accountEntry); err != nil {
		slog.Error("Account logout save unconfirmed; proceeding with ownership release",
			"component", "account", "stage", "leave", "account_id", accountID)
	}
}

// 退出只提交剩余变化。即使最后提交失败，释放归属前也等同一账号先前入队的保存。
func (accountManager *AccountManager) saveBeforeRelease(accountID int64, accountEntry *accountSlot) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("account: final save panic")
			slog.Error("Final account save panicked",
				"component", "account", "stage", "leave", "account_id", accountID,
				"kind", "panic", "stack", string(debug.Stack()))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = database.WaitForSave(ctx, accountEntry.state.lastSave, err)
	}()
	if accountEntry.loop.Stats().Panics > 0 {
		return errors.New("account: loop panic")
	}
	return accountManager.save(accountEntry.state)
}

// releaseOwnership 每次仅重做原分配的条件删除，已提交的数据库保存不会重复执行。
func (accountManager *AccountManager) releaseOwnership(accountID int64, accountEntry *accountSlot) {
	for {
		err := accountManager.releaseAssignment(accountEntry.assignment)
		if err == nil {
			break
		}
		slog.Error("Account ownership release unconfirmed; will retry",
			"component", "account", "stage", "release", "account_id", accountID,
			"allocation_id", accountEntry.assignment.AllocationID,
			"retry_seconds", ownershipReleaseInterval.Seconds())
		time.Sleep(ownershipReleaseInterval)
	}
	accountManager.removeSlot(accountID, accountEntry)
}

func (accountManager *AccountManager) removeSlot(accountID int64, accountEntry *accountSlot) {
	accountManager.mu.Lock()
	if accountManager.users[accountID] == accountEntry {
		delete(accountManager.users, accountID)
	}
	accountManager.mu.Unlock()
	close(accountEntry.closed)
}

// releaseAssignment 只有收到条件删除结果才确认；不匹配说明原归属已不存在或已更换。
func (accountManager *AccountManager) releaseAssignment(assignment placement.Assignment) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("account: ownership release panic")
			slog.Error("Account ownership release panicked; retaining logout marker",
				"component", "account", "stage", "release", "account_id", assignment.Scope,
				"kind", "panic", "stack", string(debug.Stack()))
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err = accountManager.AccountOwnerRegistry.Release(ctx, assignment)
	return err
}
