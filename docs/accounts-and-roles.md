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
| `Account.ListZones` | account | 返回配置里的逻辑区编号、名称、开放状态。增加进程不改变此列表。 |
| `Roles.List` | account | 从数据库读取该账号、该区的角色摘要，包含角色状态。刷新列表不建角色。 |
| `Roles.Create` | account 校验区服，game 执行创建 | 创建档案和初始组件记录，不分配在线玩家归属。调用超时后刷新角色列表确认结果。 |
| `Player.Enter` | account 做准入检查，gateway 关联 game，game 选择或创建角色 | 首次进入成功返回完整状态。已有在线角色时须先离开才能更换角色或逻辑区。 |

客户端传逻辑区 ID，例如 `default`。关闭的逻辑区可以查看，不能创建或进入。配置见 [account.json](../configs/account.json)。指定 `role_id` 时，角色缺失、归属不符或角色被禁用均向客户端返回 `GAME-ROLE-FORBIDDEN`。传 0 时，没有角色就创建首个，恰有一个可用角色就进入，存在多个角色则返回 `GAME-CHOOSE-ROLE` 要求选择；仅有的角色被禁用也会拒绝进入。[目录与准入](../servers/account/internal/handler/session_command.go) · [角色选择](../servers/game/internal/role/repository.go)

创建事务先锁账号行、确认账号正常，再按区检查数量。每区默认一个角色，`roles_per_zone` 可取 1–100，已禁用角色也计数。显示名允许空，非空最多 64 字节。不同创建请求没有业务去重编号；开放多角色时，每个成功的显式创建请求都可能产生新档案。

新角色的资料、三次挑战机会、五个初始经验道具在同一事务中创建，其中任何一项失败都会回滚。增加新手初始数据时，在初始化回调中使用传入的事务。不在加载已有角色时发放新手奖励。[角色初始化](../servers/game/internal/player/storage/initialize.go)
