# 四个服务的核心结构体怎样组装

**简体中文** · [English](core-struct-assembly.en.md)

启动 game 时就有 `PlayerManager`。玩家首次进入时，管理器先建立条目和空的 `Player`。等角色数据加载、背包等组件恢复并完成进入回调后，这个玩家才可以处理普通请求。

实线表示创建、持有或管理生命周期，虚线表示使用同一进程中的对象，粗线表示通过 Pitaya 和 NATS 发出的跨进程 RPC。图顶的 `App`、`Host` 和 Pitaya 在四个服务进程中各有一份。[框架的 App、Host 与 Pitaya 装配图](https://github.com/haihhhhh/ht_server_frame/blob/master/docs/architecture/01-modules.md)

```mermaid
flowchart TB
    subgraph F["每个进程都有的启动结构"]
        R["runtime.Resources<br/>本服务选用的资源"]
        A["app.App"]
        H["host.Host<br/>按依赖启停模块"]
        N["Pitaya<br/>Session 与接口分发"]
        R -.->|装配时提供资源| A
        A --> H
        A -->|通过 ht.transport 装配| N
    end

    subgraph GW["gateway · 客户端连接"]
        L["handler.Account.Login"]
        C["connection.Manager"]
        E["accountEntry<br/>当前连接与后端绑定"]
        L -.-> C
        C -->|users| E
    end
    subgraph AC["account · 账号与角色档案"]
        V["CredentialRPC"] -.-> AS["account.Service<br/>验证凭据、查号建号"]
        AR["AccountSessionRPC"] -.-> AM["AccountManager"]
        AR -.-> RS["roles.Service<br/>区服与角色档案"]
        AM -->|users| SL["accountSlot<br/>在线 Account 与账号循环"]
    end
    subgraph GM["game · 在线角色"]
        GS["PlayerSessionsLifecycle<br/>绑定收尾与停服"] -->|Sessions| GR["PlayerSessionRPC<br/>核对绑定、分发请求"]
        GR -.-> PM["PlayerManager"]
        PM -->|onlinePlayersByAccount| PE["onlinePlayerEntry<br/>玩家循环"]
        PE -->|state| P["Player"]
        P -.->|playerManager，主动推送时使用| PM
        P -->|components| PC["modules.PlayerComponents"]
        PC --> INV["inventory.Module<br/>背包"]
        PC --> PF["profile.Module<br/>角色资料"]
        PC --> OS["onlinestats.Module<br/>在线统计"]
        PC --> CH["challenge.Module<br/>个人挑战次数"]
        INV -.->|profile 字段，类型为 RoleProgress| PF
    end
    subgraph WD["world · 公共 Boss"]
        WR["BossRPC"] -.-> BS["boss.Service"]
        BS --> ST["bossState<br/>当前 Boss 血量"]
    end

    H -->|gateway 的 Host| C
    H -->|account 的 Host| AM
    H -->|game 的 Host| PM
    H -->|game 的 Host| GS
    H -->|world 的 Host| BS
    L ==>|Credentials.Authenticate| V
    C ==>|Accounts.Attach / Accounts.HandleSessionCommand| AR
    C ==>|Cluster.Dispatch| GR
    CH ==>|Boss.Claim / Boss.Attack| WR
```

## 启动时，谁组装什么

`runtime.Run` 创建本进程的 `runtime.Resources`。各服务的 `Run` 打开自己要用的资源，构造管理器，再把需要随进程启停的对象作为 `host.Entry` 交给 `runtime.NewApp`。例如 game 的 `players` 依赖 `database` 和 `tables`，`player_sessions` 又依赖 `players`。RPC 入口单独登记到 Pitaya，由对应的处理方法调用管理器。[公共启动](../infrastructure/runtime/server.go) · [进程资源](../infrastructure/runtime/resources.go)

| 服务入口 | 进程启动时装配 | 登录后或收到请求后才有的状态 |
| --- | --- | --- |
| [gateway](../servers/gateway/server.go) | `connection.Manager` 使用 account、game 的归属查询来定位后端。Pitaya 管理客户端的实际连接和 Session。 | 按账号保存 `accountEntry`，记录当前连接以及 account、game 分别确认了哪次绑定。同网关顶号可复用条目。 |
| [account](../servers/account/server.go) | `account.Service` 负责验证渠道身份、查号建号；`AccountManager` 管在线账号；`roles.Service` 提供区服和角色档案。三者共用本进程的数据库服务。 | `accountSlot` 持有在线账号及其执行器。一个账号可以有多个角色档案；在选服页创建档案时，角色还无需进入 game。 |
| [game](../servers/game/server.go) | `PlayerManager` 持有数据库和组件加载器，加载器读取配置表。装配 challenge 时单独传入 game 的 App 和 Boss 归属查询。 | 账号可以先绑定 game，选定角色后再加载 `Player`。每个在线角色拥有自己的执行器、玩法组件和保存助手。 |
| [world](../servers/world/server.go) | `BossRPC` 调用 `boss.Service`，由服务按 Boss 范围排队处理请求。 | `bossState` 保存这个范围的 Boss 血量，多个玩家共享。个人剩余挑战次数由各自角色的 challenge 保存。 |

## 从一次登录读到背包

1. **验证账号。** gateway 的 `handler.Account.Login` 通过 `app.HandleRequest` 进入 `handleLogin`。`App.Login` 在绑定前调用 `verifyLogin`，后者向 `account.Credentials.Authenticate` 发 RPC。这里的 `Credentials` 是注册名；在 account 源码里要找的方法叫 `(*CredentialRPC).Authenticate`。返回账号 ID 并完成当前 Session 绑定后，gateway 调用 `(*connection.Manager).ConfirmBackendBindings` 让后端确认连接。[网关登录](../servers/gateway/internal/handler/login.go) · [注册名](../servers/account/routes.go) · [接收方法](../servers/account/internal/handler/credential_rpc.go)
2. **进入角色。** game 的 `PlayerManager.load` 用 `storage.Load` 加载角色和玩法数据，再由 `modules.Loader.Load` 按依赖顺序恢复组件。每个角色得到一份 `PlayerComponents`。背包恢复时取得这个角色的 profile，保存为 `RoleProgress` 接口供以后调用。各组件进入成功后，Player 才就绪。[角色加载](../servers/game/internal/player/enter.go) · [组件装配](../servers/game/internal/player/modules/load.go) · [背包装配](../servers/game/internal/player/modules/inventory/restore.go)
3. **使用道具。** gateway 的 `PlayerForwarder` 将请求交给 `connection.Manager.ForwardPlayer`，转发到负责此玩家的 game。进入玩家循环后，框架和模板已完成解码与分发，背包的 `HandleUseExpItem` 处理道具并通过 `RoleProgress` 更新角色经验，回包只带本次道具余量、经验和等级。后续定期保存将变化交给数据库队列。[网关转发](../servers/gateway/internal/connection/player_forward.go) · [背包处理方法](../servers/game/internal/player/modules/inventory/action.go) · [完整消息流程图](business-request-flow.md)

新增玩法时，角色级功能从 [玩家模块](player-modules.md) 接入，每个在线角色各有一份实例。新增独立的公共状态服务可参照 [世界 Boss 示例](public-service.md)，由该服务持有共享状态。
