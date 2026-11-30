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
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()

	var drained [len(connectionManager.disconnectQueues)]<-chan struct{}
	connectionManager.mu.Lock()
	connectionManager.stopping = true
	for i, queue := range connectionManager.disconnectQueues {
		drained[i] = queue.BeginClose()
	}
	connectionManager.mu.Unlock()

	for _, done := range drained {
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// withReadyConnection 串行处理同一条已登录连接的请求，下线通知等当前转发结束后再发送。
func (connectionManager *Manager) withReadyConnection(ctx context.Context, handle func(*connection) error) error {
	client, err := connectionManager.current(ctx)
	if err != nil {
		return err
	}
	if client.login.Load() != loginReady {
		return access.ErrUnauthenticated
	}
	return client.slot.inTurn(ctx, func() error {
		if connectionManager.findConnection(client.binding.Identity) != client {
			return access.ErrUnauthenticated
		}
		return handle(client)
	})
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

func (slot *accountEntry) inTurn(ctx context.Context, run func() error) error {
	select {
	case slot.turn <- struct{}{}:
		defer func() { <-slot.turn }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return run()
}
