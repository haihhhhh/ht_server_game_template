# 在线账号管理

**简体中文** · [English](online-accounts.en.md)

认证可以由任一 account 节点处理。凭据验证完成后，gateway 找到账号的负责人，并通过定向 RPC 更新连接。负责人在内存中保存账号资料，每个在线账号有自己的循环。返回选角会释放 game 的玩家对象，保留 account 里的在线账号。

## 首次关联和顶号

```mermaid
sequenceDiagram
    participant G as gateway
    participant E as etcd
    participant A as account 负责人或候选
    participant D as account 本地 DB 队列
    G->>E: 查 account-owners 中的账号归属
    G->>A: Accounts.Attach，带连接身份和分配编号
    alt 首次申领
        A->>A: 预留本地账号名额
        A->>E: 条件登记本节点
    else 恢复已有归属
        A->>E: 核对负责人节点与分配编号
    end
    opt 首次在本节点加载
        A->>D: 查询账号档案，在账号循环外等待
        D-->>A: 返回查询结果
    end
    A->>A: 在账号循环里核对状态，更新连接绑定
    A-->>G: 返回确认的归属和当前绑定；顶号时带上一个绑定
```

竞争首次分配时，只有取得归属的节点加载账号。候选回复已有其他负责人时，网关最多向该负责人转交一次关联请求。归属或 RPC 结果未知时返回错误。同账号顶号保留已加载的资料。同一个账号 ID 在 `account-owners` 下可以指向 account2，在 `game-owners` 下可以指向 game3。登录成功但还没进入过角色时，可以只有前一条记录。[网关关联入口](../servers/gateway/internal/connection/backend_binding.go) · [账号管理器](../servers/account/internal/account/account_manager.go)

## 查询角色和创建角色

账号已绑定后，客户端通过 `Account.ListZones` 一次查询全部区服及已有角色。该请求与检查进入资格、显式建角、首次进入时查找或创建角色，都和换绑排在同一账号的循环里。轮到请求时先检查连接和账号状态，再执行查询或建角。请求需要数据库结果时，就在这里等待。单区角色查询是 account 的内部命令，客户端没有独立的单区列表接口。同一账号后来的操作会排队，其他账号有自己的循环，各账号仍共用 DB 队列及连接池。[账号命令入口](../servers/account/internal/handler/session_command.go)

例如旧连接先开始建角，新连接的换绑要等建角结束。若新连接先完成换绑，旧连接排到的建角请求会在访问数据库前被拒绝。

## 修改、保存和释放

- 已授权的本服务入口用 `AccountManager.Call(ctx, accountID, bytes, fn)` 把操作交给在线账号循环；回调中可用 `Account.Data()` 读取副本、用 `SetStatus` 修改状态。该入口只处理本节点的在线账号，调用方负责认证和找到负责人。直接改数据库可能被内存里的数据覆盖。[账号对象](../servers/account/internal/account/online_account.go)
- 周期保存将变化的 `status` 作为独立值交给 DB 队列。队列接单后更新已提交值。数据库执行失败会记日志，任务不会自动重放。
- account 接到断线通知时，会等该账号正在进行的关联或换绑结束，再核对原分配和当前连接。这一步不占用普通业务队列的名额，gateway 超时也会继续处理。旧连接的通知直接忽略。当前连接断开后，账号停止接收新业务，后台等已入队的命令处理完，再提交剩余变化。即使没有新变化，也要等待最后一笔已提交的保存，最多 5 秒。循环发生 panic 时跳过最后一次采集，仍等已经提交的任务。
- 保存失败或等待超时会记日志，然后仍尝试条件删除原归属。删除通信失败时保留退出条目，每隔 3 秒重试原分配的删除，期间拒绝重新接入。确认删除或确认原归属已不匹配后移除本地条目。进程终止后后台任务随之结束，节点失联不会自动释放正式归属。[退出与释放实现](../servers/account/internal/account/release.go)
