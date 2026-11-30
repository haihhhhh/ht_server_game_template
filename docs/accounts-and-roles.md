# 账号、角色与进入游戏

账号把渠道用户映射为项目自己的 `int64` 编号。角色是属于某个账号、某个逻辑区的长期档案。玩家进入角色后，game 才创建内存中的 `Player`，加载角色资料、背包等组件。

## 登录与注册

1. 客户端发送 `Account.Login`，每次都填写正整数 `channel_id`，并提供 `credential` 或 `username`。gateway 把请求交给 `account.Credentials.Authenticate`。account 按部署配置查找渠道，拒绝缺失或未知的渠道编号。
2. account 按渠道和用户标识查询账号。未命中时才进入创建流程，再查一次、执行可选的 `BeforeCreate` 并使用发号器创建账号。数据库的 `(channel, subject)` 唯一索引处理并发注册。同一身份再次登录会取得同一个账号编号。
3. 仅 `normal` 状态允许登录。gateway 取得账号编号后绑定当前连接，与在线账号的负责人关联；已有 game 归属时还要更新 game 的绑定。登录不会创建角色。[在线账号管理](online-accounts.md)

| 已提供的字段（均需渠道 ID） | account 如何处理 |
| --- | --- |
| 有 `credential`，可带 `username` | 用该渠道配置的验证函数交换授权码或验证签名。函数返回渠道确认的稳定用户标识。请求包含用户名时，由该验证函数按平台规则核对。校验失败立即结束，即使开启手输登录也不回退。 |
| 只有 `username` | 部署显式设置 `allow_test_login: true` 才接受。输入渠道内的用户标识会命中该账号，首次输入新标识按通常规则注册。 |

#### 配置与已有数据

在 account 的 JSON 中配置 `channels`。每项的 `id` 是客户端传来的数字，`account_channel` 是账号表 `channel` 列使用的稳定值。`verifier` 填本项目在 account 启动代码里登记的验证函数名称。本机示例使用以下两项配置：

```json
{
  "allow_test_login": true,
  "channels": [{ "id": 1, "account_channel": "development" }]
}
```

例如，旧库里用 `partner` 和 `alice` 标识某个账号。导入测试库后，配置渠道 `{"id": 1002, "account_channel": "partner"}` 并启用手输登录，客户端传 `channel_id=1002` 和 `username=alice` 就能进入原账号。输入其他标识可能注册新账号。升级客户端时重新生成协议，每个 account 实例使用同一套渠道映射；修改已使用的映射会改变新请求查询的账号范围。旧配置里的 `login_mode` 应删除。

正式部署关闭 `allow_test_login`（省略为关闭），为每个渠道配置已接入的验证函数。一个项目可以在同一进程里接入多个渠道；密钥由具体验证函数从该部署的密钥配置中取得。数据库渠道值和稳定用户标识按 UTF-8 字节计分别最多 32 和 191 字节，登录凭据最多 4 KiB。[账号服务启动入口](../servers/account/server.go) · [账号查询与创建](../servers/account/internal/account/repository.go)

注册准入回调 `BeforeCreate` 在 DB 任务中执行，可能并发调用，只做检查。发奖、调用外部服务和提交其他数据库任务应放到相应的业务流程中。

## 列区、选角和创建

| 客户端操作 | 谁处理 | 结果 |
| --- | --- | --- |
| `Account.ListZones` | account | 返回配置中各区的编号、名称、开放状态和当前账号的角色摘要。没有角色的区也会返回，角色列表为空。 |
| `Roles.Create` | account | 在开放区创建角色档案，成功就能在列表里看到。此时不占用 game 节点，也不发初始道具。调用超时后刷新列表确认结果。 |
| `Player.Enter` | gateway 协调 account 和 game | 确认区服和角色，game 首次进入时写入必需的玩法数据，随后加载玩家并返回完整状态。 |

例如一区已有「青禾」、二区没有角色。客户端发送空的 `ListZonesReq{}`，一区的角色列表里有「青禾」，二区的角色列表为空。刷新列表不会建角。点击二区可以直接发 `Enter`，传区服并把 `role_id` 留为 0。账号在该区没有角色时，account 创建首个；只有一个正常角色时选中它。已有多个时返回 `GAME-CHOOSE-ROLE` 让客户端选择；仅有一个且已禁用时拒绝进入。跨网关重登后，同区已有在线角色时优先恢复当前角色，即使区内还有其他角色。切换角色或区服前需要先离开当前角色。

有显式建角界面的项目可以先发 `Roles.Create`，再把返回的角色 ID 传给 `Enter`。指定角色缺失、归属不符或被禁用时返回 `GAME-ROLE-FORBIDDEN`。关闭的区仍可查看，禁止在该区创建或进入。[账号指令与角色准入](../servers/account/internal/handler/session_command.go) · [区服配置](../configs/account.json)

重登时即使省略 `role_id`，game 恢复在线角色前也会用它的实际 ID 查询账号和角色的最新状态。角色在上次进入后被禁用时，本次 `Enter` 会返回 `GAME-ROLE-FORBIDDEN`。背包等玩法数据继续使用已有的内存状态。[恢复在线角色](../servers/game/internal/player/player_manager.go)

account 在本进程的 DB 队列里执行建档事务，先锁账号行并检查状态，再核对本区数量。显式创建和自动建首个角色共用数量约束。每账号每区默认一个角色，`roles_per_zone` 可取 1–100，已禁用角色也计数。显示名允许空，非空最多 64 字节。开放多角色时，手动重复显式创建可能产生多个档案。

新档案带有“等待首次初始化”的标记。game 在角色第一次进入时锁住该角色，在同一个数据库事务里确认标记、写入角色资料、3 次挑战机会和 5 个初始经验道具，并清除标记。某一步失败则整笔回滚，下次进入同一个角色可重试；若已提交但响应丢失，重试只加载已有数据。天然为空的模块可在第一次产生数据时写入。已有角色即使背包为空也不会再次领取初始道具。[玩法初始化](../servers/game/internal/player/storage/initialize.go)
