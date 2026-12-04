# 账号、角色与进入游戏

**简体中文** · [English](accounts-and-roles.en.md)

账号把渠道用户映射为项目自己的 `int64` 编号。角色是属于某个账号、某个逻辑区的长期档案。玩家进入角色后，game 才创建内存中的 `Player`，加载角色资料、背包等组件。

## 登录与注册

1. 客户端发送 `Account.Login`，每次都填写正整数 `channel_id`，并提供 `credential` 或 `username`。gateway 把请求交给 `account.Credentials.Authenticate`。account 按部署配置查找渠道，拒绝缺失或未知的渠道编号。
2. account 在一个 DB 队列任务里，按 `(channel_id, subject)` 查找账号。已有账号直接返回；首次登录才执行可选的注册检查 `BeforeCreate`、生成账号 ID 并写库。数据库对渠道和用户标识的组合设有唯一索引。写入后按这个组合回读，即使两个 account 节点同时注册，也会拿到同一个账号 ID。
3. 仅 `normal` 状态允许登录。gateway 取得账号编号后绑定当前连接，与在线账号的负责人关联；已有 game 归属时还要更新 game 的绑定。登录不会创建角色。[在线账号管理](online-accounts.md)

| 已提供的字段（均需渠道 ID） | account 如何处理 |
| --- | --- |
| 有 `credential`，可带 `username` | 用该渠道配置的验证函数交换授权码或验证签名。函数返回渠道确认的稳定用户标识。请求包含用户名时，由该验证函数按平台规则核对。校验失败立即结束，即使开启手输登录也不回退。 |
| 只有 `username` | 部署显式设置 `allow_test_login: true` 才接受。输入渠道内的用户标识会命中该账号，首次输入新标识按通常规则注册。 |

### 配置登录渠道

客户端、account 的 JSON 配置和账号表共用同一个数字 `channel_id`。配置中的 `verifier` 填项目在 account 启动时登记的验证函数名。模板提供的手输登录配置如下。

```json
{
  "allow_test_login": true,
  "channels": [{ "channel_id": 1 }]
}
```

例如，在测试环境导入一条 `channel_id=1002`、`subject=alice` 的账号后，配置渠道 1002 并启用手输登录，客户端传 `channel_id=1002` 和 `username=alice` 就能进入这个账号。使用另一个渠道编号登录时，即使也输入 `alice`，查找的也是该渠道自己的账号。

正式部署关闭 `allow_test_login`，省略该字段时也会关闭。模板的 `channelVerifiers` 初始为空；项目需要在 account 启动入口登记平台验证函数，再把函数名填入渠道的 `verifier`。验证函数负责向平台换取用户身份或验证签名，所用密钥由部署环境提供。只改 JSON 不会自动接入任何平台。渠道编号是大于零的 `uint32`，稳定用户标识最多 191 个 UTF-8 字节，登录凭据最多 4 KiB。[账号服务启动入口](../servers/account/server.go) · [账号查询与创建](../servers/account/internal/account/repository.go)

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
