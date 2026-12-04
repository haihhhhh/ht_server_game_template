# 一次使用经验道具的完整调用路线

**简体中文** · [English](business-request-flow.en.md)

本文以已登录、已选角色、已进入 game 的玩家为前提。客户端发送 UseExpItemReq，成功后收到专用 UseExpItemRep，包含道具编号、剩余数量、经验和等级。编号与源码注释对应，可以搜索 R04、R09、S02 等定位。

源码中的 `TODO(业务扩展)` 标出可以添加玩法的位置。

## 请求与响应：R01–R12

```mermaid
sequenceDiagram
    participant C as 客户端
    box gateway 进程
        participant W as 数字协议适配及 Pitaya
        participant F as PlayerForwarder
        participant G as connection.Manager
    end
    participant N as NATS
    box game 进程
        participant H as PlayerSessionRPC
        participant M as PlayerManager
        participant Q as 玩家执行器
        participant P as Player 和 PlayerComponents
        participant I as inventory.Module
        participant R as profile.Module
    end
    C->>W: R01 Catalog.EncodeRequest 编号和编码，发送 UseExpItemReq
    W->>F: R02 protocolDecoder.Decode 还原路由，Pitaya 调用 UseExpItem
    F->>G: R03 HandleRequest 按 ClientSession 核对身份，创建空 Rep，交给 ForwardPlayer 填写
    G->>G: R04 acquireReadyConnection 取得本账号执行位置，forwardPlayerAction 核对 game 绑定
    G->>N: R05 send 用 EncodeRequest 打包，通过 RPCToBoundServer 调用 game.Cluster.Dispatch
    N->>H: R06 Dispatch 按 OnlineRPCSession 核对身份，receive 解开内部信封和请求
    H->>M: R06 RequestOwner 核对连接并取本地归属
    M-->>H: 返回当前分配，receive 比对账号、分配编号和 game 节点
    H->>H: R07 playerRequest 用 modules.Prepare 查请求类型，取得任务大小和待执行函数
    H->>M: R08 PlayerManager.Call 查绑定和当前玩家条目
    M->>Q: R08 playerEntry.loop.Call 排入当前玩家的执行器
    Q->>M: R08 轮到执行时，checkQueued 再核对绑定和条目
    M-->>Q: 核对通过，继续检查玩家已就绪且任务未取消
    Q->>P: R09 Player.RunAction 刷新只读配置，PlayerComponents.RunAction 开始收集本次推送
    P->>I: R09 登记的函数取出当前背包，调用 HandleUseExpItem
    I->>I: R10a UseExpItem 查配置，CheckConsume 检查等级和数量
    I->>R: R10b PrepareAddExp 检查经验上限，返回本次增加后的经验值
    I->>I: R10c Consume 扣道具，setCount 记下该道具的变化
    I->>R: R10d ApplyExp 写入新经验
    opt 确实升级
        R->>P: R10d 通过共享的 ReplyPushes.PostPush 登记 LevelUpNotice
    end
    I->>I: R10e HandleUseExpItem 用 Count 取道具余量
    I->>R: R10e 读取 Experience 和 Level
    I-->>P: 返回填好的 UseExpItemRep
    P-->>Q: R11 ActionResult 包含业务 Response 和本次 Pushes
    Q-->>M: loop.Call 取得执行结果
    M-->>H: PlayerManager.Call 返回，playerRequest 取出 ActionResult
    H->>H: R11 receive 调用 EncodeReply，打包 Response 和 Pushes
    H-->>N: 返回内部 RPC 的字节信封
    N-->>G: send 用 clusterlink.Decode 解开 Reply 信封
    G->>G: forwardPlayerAction 用 Reply.DecodeInto 填写 F 提供的 UseExpItemRep
    G->>W: App.PostPush 登记 Reply.PostPushes，留给本次响应出口
    G-->>F: ForwardPlayer 返回成功
    F-->>W: 返回已填写的 UseExpItemRep
    W-->>C: R12 原请求序号、响应消息编号、UseExpItemRep
    opt 有升级通知且原连接仍有效
        W-->>C: 同一 Agent 随后发送 LevelUpNotice
    end
```

R10 是同一个玩家循环内的顺序方法调用，不是组件之间互发 RPC。其他玩家有自己的循环。`HandleUseExpItem` 和 `UseExpItem` 都属于同一个背包实例。图画的是成功路径；校验、排队或 RPC 失败会提前返回错误，不会继续执行所有步骤。

客户端按 Rep 中的当前值替换对应字段，remaining_count 为零时移除该道具；不把它当成需要再次加减的差值。成功的 EnterReq → EnterRep.state 汇总完整 PlayerState，包括重复进入同一在线角色。CurrentReq → CurrentRep.state 保留为显式整体同步，不在普通操作后自动调用。错误沿用原生错误通道，不发送伪成功 Rep。

网关为该连接收到并解码有效的 game `Enter` 回包后，网关把使用经验道具等普通请求发给已绑定的 game。发送前检查 NATS 连接及 Pitaya 本地节点表中的原 game，单次 etcd 健康探测超时不会挡住这些请求。game 收到后由 PlayerManager 核对连接和分配编号，入队并在执行前再次核对。登录、换绑、进入、退出仍走常规 RPC。顶号后，新连接可以用 Enter 获取完整状态。网关尚未为这条新连接确认 `Enter` 时使用常规 RPC；若 game 已保留在线角色并确认新绑定，普通请求仍可能成功。挑战 Boss 另需查询公共状态归属。

## 定期保存：S01–S04，独立于上面的响应

```mermaid
flowchart TD
    T["S01 onlinePlayerEntry.update<br/>经过的实际时长达到 nextSave"]
    S["S02 PlayerManager.save → storage.Saver.SubmitChanges<br/>按组件顺序调用 Module.Snapshot"]
    J{"有组件返回待写副本？"}
    E["本次结束，保持 LastSubmitted"]
    D["S03 database.Service.Submit<br/>把同一账号的变化合成一个任务，用 AccountKey 选队列"]
    F["入队失败<br/>返回错误，保留变化"]
    A["入队成功，玩家循环记录 LastSubmitted<br/>只对本次有变化的组件调用 OnSaveQueued"]
    Q["S04 persistence.Queue 执行任务<br/>storage.writeSnapshots 依次调用每份 Save.Write"]
    DB[("GORM / MySQL")]
    T --> S --> J
    J -->|没有| E
    J -->|有| D
    D -->|拒绝| F
    D -->|接收| A
    D -->|接收| Q
    Q --> DB
```

本例里，背包快照按道具编号收集变化，数量为零时批量删除，其余批量写入。角色资料快照比较当前值与上次入队值，写入变化的经验等字段。两份副本合在一个任务中，数据库线程不读取在线组件。S03 入队后，调用线程清标记与 DB 线程执行任务可以交错，不承诺两者谁先完成。

响应成功表示内存业务处理成功。没有变化的组件返回空快照；入队失败保留变化标记，实际写库失败记录日志，不自动重试。各模块写入可以部分成功。退出复用同一个保存入口，没有新变化也要等该玩家最后一笔已入队的保存完成或超时。

## 按编号找代码

以下路径相对于模板根目录；框架文件从平级仓库进入。

| 编号 | 文件与入口 | 新增普通玩法时 |
| --- | --- | --- |
| R01、R12 | [cmd/client/main.go](../cmd/client/main.go) 的 call | 示例客户端，可增加调用演示 |
| R02 | 平级框架的 `protocol/pitayawire/decoder.go` 中的 Decode，随后由 Pitaya 解码分发 | 通常无需修改 |
| R03 | common/protocol/generated/ 中的 PlayerForwarder；由 [gateway/routes.go](../servers/gateway/routes.go) 登记 | 改协议源后生成，不手改产物 |
| R04、R05、R11 | [connection/player_forward.go](../servers/gateway/internal/connection/player_forward.go) 的 ForwardPlayer、send | 通常无需修改 |
| R06 | [handler/player_session_rpc.go](../servers/game/internal/handler/player_session_rpc.go) 的 Dispatch、receive | 通常无需修改 |
| R07 | [handler/player_request.go](../servers/game/internal/handler/player_request.go) 与 [modules/dispatch.go](../servers/game/internal/player/modules/dispatch.go) | 通常无需修改 |
| R08 | [player/call.go](../servers/game/internal/player/call.go)，复用框架 execution | 通常无需修改 |
| R09 | [player/player.go](../servers/game/internal/player/player.go) 的 RunAction → [inventory/action.go](../servers/game/internal/player/modules/inventory/action.go) | 在自己模块登记请求函数 |
| R10a–R10d | [inventory/use_exp_item.go](../servers/game/internal/player/modules/inventory/use_exp_item.go)、[profile/experience.go](../servers/game/internal/player/modules/profile/experience.go) | 具体玩法和规则 |
| R10e | [inventory/action.go](../servers/game/internal/player/modules/inventory/action.go) 的组件方法构造 UseExpItemRep | 只填写本次相关数据；不调用 components.Current |
| R11、R12 | [组件的 ActionResult](../servers/game/internal/player/modules/post_push.go)、[信封 Encode 和 Decode](../common/clusterlink/message.go)、[业务响应 EncodeReply 和 Reply.DecodeInto](../common/clusterlink/payload.go)、[框架响应出口 replyWriter.ResponseMID](https://github.com/haihhhhh/ht_server_frame/blob/master/protocol/pitayawire/post_push.go) | 需要成功响应后再推独立消息时，组件可调用 `PostPush` |
| S01 | [player/tick.go](../servers/game/internal/player/tick.go) 的 update 回调 | 通常无需修改调度，周期由配置决定 |
| S02 | [storage/save.go](../servers/game/internal/player/storage/save.go) → 各模块 Snapshot | 在所属模块实现数据副本与保存方法 |
| S03 | [database/task.go](../infrastructure/database/task.go) 的 Submit | 通常无需修改 |
| S04 | 框架 persistence.Queue → 组件 Snapshot 提供的 Write → GORM | 具体保存字段由组件维护 |

装配发生在首次进入角色时，各组件恢复并通过 AfterLoad 检查后，才会在玩家循环中执行请求。新增玩法参照[玩家模块指南](player-modules.md)。主动通知另走[定向推送](player-messages.md)，正常停服和单人下线共享[退出任务](../servers/game/internal/handler/player_exit.go)。
