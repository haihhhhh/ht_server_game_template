# 公共服务示例：玩家挑战世界 Boss

**简体中文** · [English](public-service.en.md)

个人挑战次数由 game 的玩家循环修改，公共血量由 world 的 Boss 循环修改。客户端通过 gateway 调用 `Player.AttackBoss`，两份数据分别定期保存。

## 调用与保存

```mermaid
sequenceDiagram
 participant C as 客户端
 participant W as 网关
 participant G as 玩家所在 game 的循环
 participant P as world 服务
 participant B as 该 Boss 的循环
 participant E as etcd公共归属
 participant D as MySQL
 C->>W: Player.AttackBoss（无伤害和节点参数）
 W->>G: 向已绑定的 game 转发请求（Pitaya NATS RPC）
 G->>G: 校验已进入、剩余挑战次数
 G->>E: 查询 Boss 所在节点和本次分配编号
 opt 尚无 Boss 归属
 G->>G: 选择候选 world
 G->>P: Boss.Claim（只准备，不扣血）
 P->>P: 先预留本地范围容量
 P->>E: 条件登记本节点
 alt 本候选登记成功
 P->>D: 经 world DB 队列加载 Boss
 D-->>P: 返回存档或无记录
 Note over P: 无记录时使用初始血量 1000，本步不写库
 P-->>G: 准备完成，返回本节点归属
 else 其他 world 已登记
 P->>P: 释放本次未使用的预留
 P-->>G: 返回既有负责人，不加载、不扣血
 end
 end
 G->>P: Boss.Attack（Boss 范围、本次分配编号、伤害）
 Note over G,P: 首次候选和实际负责人可能不是同一 world
 P->>P: 按范围找本机 Boss，加载中就等待，再核对分配编号
 P->>B: 攻击入队
 B->>B: 扣血前再次核对分配编号，成功扣血后标记待保存
 B-->>P: 剩余血量
 P-->>G: 剩余血量
 G->>G: 扣除一次挑战次数、标记变化
 G-->>W: 血量和剩余次数
 W-->>C: AttackBossRep
 Note over G,P: 内存修改完成即回复，不逐次等数据库
 G->>D: game DB 队列定期保存个人次数
 B->>D: 经 world DB 队列定期保存 Boss 血量
```

## 从客户端发起攻击

1. 按[入门说明](getting-started.md)准备基础服务、内网用户名登录和配置表，完成生成与构建，先启动 `account`、`game` 和 `gateway`。每个服务使用自己的 NATS 凭据。
2. 从模板根目录执行 `scripts\Start.bat world configs\world.local.json`（Windows）或 `sh scripts/Start.sh world configs/world.local.json`（Linux），让 world 读取上一步填写的数据库配置。account 和 game 也各自指定对应的本机配置；gateway 可直接用默认配置。
3. 在客户端终端运行 `go run ./cmd/client -channel-id 1 -username alice -zone default -boss`。客户端登录、查询逻辑区和角色列表、进入角色、更新偏好，然后攻击一次并离开。对初始血量 1000 的 Boss，拥有三次挑战机会的新角色首次攻击成功会看到血量 990、剩余次数 2。已有角色或 Boss 则按其当前状态计算。

## 分工与保存

- 每个逻辑区有一个 Boss，范围键为 `boss:` 加上区服名的 Base64URL 编码。攻击时 game 查询归属；尚无归属时先选候选 world，只发 `Boss.Claim`。候选先预留容量再登记，只有取得归属的节点加载数据。game 向实际负责人发送一次 `Boss.Attack`。[个人次数与 RPC](../servers/game/internal/player/modules/challenge/world_boss.go) · [world 的认领和加载](../servers/world/internal/boss/ownership.go)
- world 等该 Boss 就绪，在入队前及扣血前核对分配编号。客户端不能传伤害值。game 的示例规则固定伤害为 10，Boss 已死亡会拒绝攻击。成功回复后 game 扣一次个人机会，两边分别标记变化。[Boss 请求入口](../servers/world/internal/boss/boss_rpc.go)
- game 与 world 默认各自每 10 秒尝试保存。world 的默认上限为 128 个范围，每范围可排队 64 条任务，按估算值限制为 1 MiB。一个玩家断开连接不释放公共 Boss。增加 world 可以接纳新范围，同一个 Boss 仍由原循环顺序扣血。[world 配置](../configs/world.json)
- 正常停服时 world 先等所有 Boss 循环停止。停循环超时会返回错误，不读取仍可能变化的内存。停止成功后逐个 Boss 提交剩余变化、等最后一笔已提交的保存，并只对成功收尾的范围释放归属。异常或保存失败的范围记入错误，应在确认旧进程与旧写入已结束后人工处理。[停服实现](../servers/world/internal/boss/boss_service.go)

## RPC 超时意味着什么

world 可能已扣血，而 game 没收到回复，因此不会扣个人次数；两边写库也可能各自成功或失败。示例不会自动重发攻击或补偿。玩家循环等这次 RPC 期间，该玩家的后续任务会排队，公共服务不能同步回调正在等待它的同一玩家循环。该例没有每日重置、Boss 重生或奖励发放逻辑。
