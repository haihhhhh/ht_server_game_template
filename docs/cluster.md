# 登录、选角与游戏节点

**简体中文** · [English](cluster.en.md)

客户端只连接 gateway。gateway 通过 Pitaya/NATS RPC 调用 account 和 game。角色所属的逻辑区来自 account 配置，客户端不用选择进程或后端端口。

```mermaid
sequenceDiagram
    participant C as 客户端
    participant G as gateway
    participant A as account
    participant E as etcd
    participant P as game
    C->>G: Account.Login
    G->>A: 验证凭据，取得账号 ID
    G->>G: 预留下线容量，执行 Pitaya Bind
    G->>E: 按账号 ID 查 account-owners
    Note over G: 无归属时，从已发现的 account 节点中选候选
    G->>A: 关联账号和本次连接
    A->>E: 首次关联先预留容量，再登记归属
    A-->>G: 确认绑定与登录次序
    G->>E: 按账号 ID 查 game-owners
    opt 已有 game 负责人
        G->>P: 换绑到本次连接
        P-->>G: 确认绑定
    end
    G->>A: 复核本次连接
    G->>G: 处理旧连接并开放业务
    G-->>C: LoginRep
    C->>G: ListZones，查询区服与自己的角色
    G->>A: 按账号一次查询角色，按配置的区服汇总
    A-->>G: 按区服分好的目录
    G-->>C: ListZonesRep
    opt 单独点击创建角色
        C->>G: Roles.Create
        G->>A: 核对绑定并创建角色档案
        A-->>G: 新档案的 RoleInfo
        G-->>C: CreateRoleRep
    end
    C->>G: Enter，带区服和可选的角色 ID
    alt 未指定角色，当前连接也未关联 game
        G->>A: 按区选角，空区创建首个档案
        A-->>G: 要进入的角色 ID
    else 已指定角色或当前连接已关联 game
        G->>A: 校验区服准入，带角色 ID 时校验归属及状态
    end
    G->>E: 按账号 ID 查 game-owners
    Note over G: 无归属时，从已发现的 game 节点中选候选
    opt 当前连接尚未确认这次 game 归属
        G->>P: 请求关联当前连接
        P->>E: 首次分配先预留容量再登记，已有归属则核对
        P-->>G: 确认绑定
    end
    G->>P: Enter，按需初始化并加载角色
    opt 未指定角色且 game 确认当前没有在线角色
        P-->>G: 需要选角
        G->>A: 按区选角，空区创建首个档案
        A-->>G: 要进入的角色 ID
        G->>P: 携带角色 ID 进入
    end
    P-->>G: 加载完成，返回当前角色状态
    G-->>C: EnterRep
```

## 选角与归属

选服页可用一次 `Account.ListZones` 请求取得各区和自己的角色。点“创建”时，gateway 定向调用负责本账号的 account，事务提交角色档案后即返回，整个过程无需选择 game。超时可刷新角色列表确认。点空区直接进入时，同样由 account 建档，再交给 game 初始化。game 首次进入失败时可再次进入这个已有角色，详见[角色与进入游戏](accounts-and-roles.md)。

首次分配时，由调用方选候选节点，接收方有容量才尝试登记。若另一节点已先登记，且候选明确回复自己没有执行绑定，网关最多再定向调用该负责人一次。已有归属继续指向原节点；新增 game 只参与今后的首次分配。节点暂时不可达时不会自动改派。

客户端成功收到 `LeaveRep` 时可返回选角；`save_confirmed` 表示最后保存是否得到确认。账号在连接关闭前仍在线。显式 `Enter` 时，如果网关记着上一次归属，会重新核对：归属已释放时重新选点，归属已变更时返回 `GAME-RELOGIN-REQUIRED`，查询失败时保留记录。网关在当前连接收到有效 Enter 回包后，普通请求使用原 game 节点和本地绑定，跳过逐次 etcd 健康探测。刚顶号的连接若已换绑、且 game 仍保留在线角色，也可能在显式 Enter 前通过常规 RPC 执行请求；客户端应先发 Enter 取得完整状态。具体调用见[道具请求流程](business-request-flow.md)。

重复 `Enter` 时，account 拒绝选角或网关查询 game 归属出错，原角色的普通请求仍可按原绑定转发。`Enter` 和 `Leave` 本身都走常规 RPC。原绑定未变且网关确认 RPC 没有发出时，后续普通请求仍可跳过 etcd 探测。归属已释放或变更，或 RPC 已发出但结果未知时，网关清除进服标记，等下一次 `Enter` 成功后才恢复这一转发方式。

## 同一账号再次登录

同网关的两条连接共用一个账号条目。凭据通过并预留名额后，Pitaya Bind 处理同网关旧连接。account、game 分别确认新绑定后，网关分别转移对它们的下线通知责任。跨网关时，新网关在后端换绑和登录末尾检查后，按旧绑定通知旧网关关闭指定连接。换绑保留后端的在线角色；重连后客户端可请求 `Enter` 获取当前状态。

新绑定确认后，关闭旧连接的通知最多等 500 毫秒，并且最多使用登录剩余时间的一半。account 和 game 如果记着不同的旧连接，两次通知共用这段时间。旧网关不回包时，新网关记录警告，继续完成新登录。

如果 account 已确认新连接、game 仍用旧连接，新连接此时断开，网关按两处各自记住的身份发送下线通知。若换绑请求已发出而回包未知，也保留待确认目标，由后端核对实际连接。登录接线失败可导致新连接关闭，此时重新登录。

## 本机启动第二个网关

复制 `configs/gateway.json` 为 `configs/gateway-2.local.json`，将 `address` 改为 `127.0.0.1:3251`。保持同一环境的 prefix 和集群连接设置，日志文件或诊断口须独立。在另一个准备好 gateway 凭据的终端执行：

```bat
scripts\Start.bat gateway configs\gateway-2.local.json
```

示例客户端可用 `-url ws://127.0.0.1:3251/` 连接第二个网关。它会在有限次请求后自行退出；观察顶号时须让第一条客户端连接保持在线。
