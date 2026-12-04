# 配置 NATS 和集群地址

**简体中文** · [English](nats.en.md)

gateway、account、game 和 world 都通过 NATS 通信。同一环境的四个用户放入同一个 NATS account（消息命名空间），可以相互调用。业务账号、角色和当前连接由服务处理。环境内任一 NATS 凭据都具有该消息空间的访问能力，按服务分别注入和保管密码。

## 本机启动

1. 在启动 NATS 的终端设置 `HT_NATS_GATEWAY_PASSWORD`、`HT_NATS_ACCOUNT_PASSWORD`、`HT_NATS_GAME_PASSWORD`、`HT_NATS_WORLD_PASSWORD`，为各用户提供密码。
2. 在模板根目录运行 `nats-server -c ops/nats/server.conf`。该[配置文件](../ops/nats/server.conf)监听 `127.0.0.1:14222`，四个用户都在 `GAME_DEV` 消息空间。
3. 启动每个游戏服务前，在该进程的环境中设置 `HT_NATS_USER` 和 `HT_NATS_PASSWORD`。例如 game 使用用户名 `game` 和上面为 game 设置的密码。模板将二者编码进 Pitaya RPC 客户端和服务端的连接配置，JSON 和日志中不要写密码。

也可以给游戏服务设置 `HT_NATS_PASSWORD_FILE`，值为单行 UTF-8 密码文件的路径。指定文件时优先读取该文件，路径相对于启动时的工作目录；改密码后重启服务生效。

## 多地址和跨机部署

`nats` 或 `HT_NATS` 接受 `nats://IP:端口`、`tls://IP:端口`，最多 16 个，逗号分隔。只填写地址，URL 内的用户名、密码、路径和查询参数会被拒绝。`tls://` 使用 NATS 客户端的系统信任证书，证书须适用于所填 IP。

gateway 的 `address` 决定客户端从哪里连接，默认监听 `127.0.0.1:3250`。让局域网内的客户端联调时，将其改为网关机器的局域网 IP 和端口即可。NATS 和 etcd 分别使用 `nats`、`etcd` 中的回环或私网 IP。它们部署在另一台机器时，填写对方实际监听的内网地址。etcd 使用 `http://IP:端口`，两种服务的主机部分都须是 IP 字面值。

多个 NATS 地址只向客户端提供可连接的节点。部署 NATS 集群时，另行配置节点间的 routes、认证和一致的账号信息。不同环境使用隔离的消息空间；etcd 的 `prefix` 只区分发现及相应业务键，不能隔离 NATS 消息。
