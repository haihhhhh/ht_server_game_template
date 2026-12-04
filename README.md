# Go 游戏服务端项目模板

**简体中文** · [English](README.en.md)

这是一套可以从登录一路运行到角色存档的 Go 多进程游戏服务端。它基于 [ht_server_frame](https://github.com/haihhhhh/ht_server_frame) 和 Pitaya。你可以用随附客户端体验一次完整流程，再沿同一条代码路径写自己的玩法。

| 服务 | 负责什么 |
| --- | --- |
| [gateway](servers/gateway/) | 接收客户端 WebSocket 连接，处理登录与顶号，将请求送到负责该账号或玩家的节点。 |
| [account](servers/account/) | 验证渠道身份、查找或创建账号，返回各区已有角色，创建角色档案。 |
| [game](servers/game/) | 加载所选角色，按玩家顺序处理请求和 Tick，定期保存变化。角色资料、背包和个人挑战次数都有可参考的实现。 |
| [world](servers/world/) | 演示多人共享的玩法。来自不同 game 的玩家可以挑战同一区的世界 Boss。 |

服务之间通过 NATS RPC 通信。etcd 记录有哪些节点、各账号和 Boss 由谁负责；MySQL 保存账号、角色和玩法数据。想看一次请求究竟经过哪些组件，可以从[使用经验道具的流程图](docs/business-request-flow.md)读起。

## 第一次运行

1. 按[从源码启动](docs/getting-started.md)把本仓与[框架](https://github.com/haihhhhh/ht_server_frame)、[协议源](https://github.com/haihhhhh/ht_server_game_protocol)、[配置表源](https://github.com/haihhhhh/ht_server_game_tables)放在同一父目录，生成协议和配置表，再编译。
2. 准备 NATS、etcd、MySQL，配置并启动 account、game 和 gateway。体验 Boss 时再启动 world。
3. 在模板根目录运行下面的命令。使用开发配置时，新账号会在首次进入空区时得到角色。客户端会使用一个经验道具，打印剩余数量、经验与等级，最后离开角色。

```sh
go run ./cmd/client -channel-id 1 -username alice -zone default -use-exp-item 1
```

示例配置允许在内网直接输入用户名登录。部署到有真实玩家的环境前，请关闭这条入口并[接入自己的渠道验证](docs/accounts-and-roles.md#配置登录渠道)。

## 按需要阅读

| 我想做什么 | 从哪里开始 |
| --- | --- |
| 基于模板创建自己的项目 | [创建项目](docs/create-project.md) |
| 看懂启动、登录和节点分工 | [四个服务的组件关系图](docs/core-struct-assembly.md) · [登录与选角时序图](docs/cluster.md) |
| 加一条协议、一张表或一个玩法 | [开发指南](docs/development.md) · [玩家组件](docs/player-modules.md) · [配置表与热更新](docs/data-models.md) |
| 设计多人共享状态和保存方式 | [世界 Boss 示例](docs/public-service.md) · [状态由谁处理](docs/state-scopes.md) · [数据库服务](docs/database.md) |
| 部署、观察和维护 | [服务配置](docs/service-config.md) · [日志与监控](docs/observability.md) · [离线镜像、正常停服与恢复](docs/operations.md) |

普通玩法成功回包时，修改已作用于在线内存，数据库按周期保存。节点异常退出可能丢失尚未保存的变化，当前也不会自动把仍有归属的玩家交给另一节点。后续打算解决的问题见[下个大版本的工作清单](https://github.com/haihhhhh/ht_server_frame/blob/master/TODO.md)。

[MIT 许可证](LICENSE)
