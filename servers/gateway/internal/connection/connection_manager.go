package connection

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/haihhhhh/ht_server_frame/access"
	"github.com/haihhhhh/ht_server_frame/app"
	"github.com/haihhhhh/ht_server_frame/persistence"
	"github.com/haihhhhh/ht_server_frame/placement"
	"github.com/haihhhhh/ht_server_game_template/common/clusterlink"
)

// Manager 管理本网关的在线连接，按账号查找当前连接，并协调登录和下线。
type Manager struct {
	App *app.App
	// 两张归属表都按账号 ID 查询，分别找到管理玩家角色的 game 和管理在线账号的 account。
	GameOwnerRegistry    *placement.Registry
	AccountOwnerRegistry *placement.Registry
	MaxSessions          int
	mu                   sync.Mutex
	users                map[int64]*accountEntry
	disconnectQueues     [DisconnectQueueCount]*persistence.Queue
	closing              map[access.Identity]<-chan error // 包括自然断线时已入队、尚未完成的通知。
	notifyDisconnect     closeBackend
	drainOnce            sync.Once
	drainErr             error
	stopping             bool
}

type connection struct {
	slot    *accountEntry
	binding clusterlink.Binding
	login   atomic.Uint32
	// 只在当前连接收到成功的 Enter 回包后置位，由账号的 turn 保护。新连接从头确认。
	enteredRole bool
}

// 每个在线账号占一个下线名额。换连接只更新 current，两个后端分别确认后才交接。
type accountEntry struct {
	current *connection   // 由 Manager.mu 保护，预留和主动推送都不等后端 RPC。
	turn    chan struct{} // 同账号串行；等待中的请求可以按自己的期限退出。
	account backendLink
	game    backendLink
}

const (
	loginReserved uint32 = iota
	loginInProgress
	loginReady
)

func (connectionManager *Manager) Init(context.Context) error {
	if connectionManager.MaxSessions < 1 {
		return errors.New("connection: max sessions must be positive")
	}
	connectionManager.users = make(map[int64]*accountEntry)
	connectionManager.closing = make(map[access.Identity]<-chan error)
	connectionManager.notifyDisconnect = notifyBackend(connectionManager.App.RPCQueuedSessionClosed)
	// 任一队列都能接下全部预留名额，即使所有账号恰好分到同一队列。
	options := persistence.Options{
		Capacity: connectionManager.MaxSessions,
		MaxBytes: int64(connectionManager.MaxSessions) * 1024,
		Timeout:  8 * time.Second,
	}
	for i := range connectionManager.disconnectQueues {
		queue, err := persistence.NewQueue(options)
		if err != nil {
			for _, started := range connectionManager.disconnectQueues[:i] {
				started.BeginClose()
			}
			return err
		}
		connectionManager.disconnectQueues[i] = queue
	}
	return nil
}

func (connectionManager *Manager) Close() error {
	return connectionManager.Drain(context.Background())
}

// acquireReadyConnection 等轮到该账号后复核连接。成功后由调用方用 defer 归还执行位置。
func (connectionManager *Manager) acquireReadyConnection(ctx context.Context) (*connection, error) {
	client, err := connectionManager.current(ctx)
	if err != nil {
		return nil, err
	}
	if client.login.Load() != loginReady {
		return nil, access.ErrUnauthenticated
	}
	if err = connectionManager.acquireCurrentTurn(ctx, client); err != nil {
		return nil, err
	}
	return client, nil
}

// 登录换绑和普通请求都要防止排队时被顶号。只有成功返回时，调用方才持有位置。
func (connectionManager *Manager) acquireCurrentTurn(ctx context.Context, client *connection) error {
	if err := client.slot.acquireTurn(ctx); err != nil {
		return err
	}
	if connectionManager.findConnection(client.binding.Identity) != client {
		client.slot.releaseTurn()
		return access.ErrUnauthenticated
	}
	return nil
}

func (connectionManager *Manager) current(ctx context.Context) (*connection, error) {
	id, err := access.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	client := connectionManager.findConnection(id)
	if client == nil {
		return nil, access.ErrUnauthenticated
	}
	return client, nil
}

func (connectionManager *Manager) findConnection(id access.Identity) *connection {
	accountID, err := clusterlink.ParseAccountID(id.UserID)
	if err != nil {
		return nil
	}
	connectionManager.mu.Lock()
	defer connectionManager.mu.Unlock()
	if slot := connectionManager.users[accountID]; slot != nil && slot.current.binding.Identity == id {
		return slot.current
	}
	return nil
}

// 只读取创建连接时确定的身份和 token。推送不能等账号锁，网关可能正持锁等 game 回包。
func (connectionManager *Manager) matchesConnection(binding clusterlink.Binding) bool {
	client := connectionManager.findConnection(binding.Identity)
	return client != nil && binding.Token != "" && client.binding.Token == binding.Token
}

func (slot *accountEntry) acquireTurn(ctx context.Context) error {
	select {
	case slot.turn <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	// 位置空出与请求取消可能同时发生。
	if err := ctx.Err(); err != nil {
		slot.releaseTurn()
		return err
	}
	return nil
}

func (slot *accountEntry) releaseTurn() {
	<-slot.turn
}
