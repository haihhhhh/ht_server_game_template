# 从源码启动

**简体中文** · [English](getting-started.en.md)

## 准备四个平级目录

```text
工作目录/
  ht_server_frame/
  ht_server_game_template/
  ht_server_game_protocol/
  ht_server_game_tables/
```

四仓首次下载时，可在一个空的父目录执行：

```sh
git clone https://github.com/haihhhhh/ht_server_frame.git
git clone https://github.com/haihhhhh/ht_server_game_template.git
git clone https://github.com/haihhhhh/ht_server_game_protocol.git
git clone https://github.com/haihhhhh/ht_server_game_tables.git
cd ht_server_game_template
```

模板通过 `go.mod` 的 `replace` 读取框架。另两个仓库分别提供 Protobuf 协议和 Luban 配置表源文件。要复现某次流水线构建，请使用该模板提交的 [source-revisions.json](../ops/ci/source-revisions.json) 中列出的三个配套提交。从模板根目录运行以下命令。

## 生成和构建

构建机准备 Go 1.27.2、本平台的 protoc 25.1、Luban 5.1.0 和 .NET 8 运行时。Go 用于生成和编译，.NET 用于运行 Luban 转表。只部署已构建的二进制和表包时，运行机无需安装上述工具。下面的 Windows CMD 示例假设 Go 和 .NET 在 PATH 中，`tools` 是你自行准备的平级工具目录；根据实际位置修改路径。

```bat
set "LUBAN_DLL=%CD%\..\tools\luban-5.1.0\Luban\Luban.dll"
scripts\Install-ProtocolTools.bat "..\tools\protoc\bin\protoc.exe"
scripts\Generate-Protocol.bat
scripts\Generate-Tables.bat
scripts\Build.bat
```

Linux 运行相同名称的脚本，使用 Linux 版 protoc：

```sh
export LUBAN_DLL="$PWD/../tools/luban-5.1.0/Luban/Luban.dll"
sh scripts/Install-ProtocolTools.sh ../tools/protoc/bin/protoc
sh scripts/Generate-Protocol.sh
sh scripts/Generate-Tables.sh
sh scripts/Build.sh
```

每步成功后再继续。`GO_EXE`、`DOTNET_EXE` 可以指定工具位置。安装脚本把 protoc 复制到模板的 `.tools/protobuf/bin` 并准备固定版本的 protoc-gen-go v1.31.0。`Build` 生成玩家模块导入文件，编译 gateway、account、game、world、client 并执行 `go vet ./...`。如使用 IDE 构建，先生成协议和表格，再运行 `go run ./tools/moduleimports`。

## 准备基础服务

- 启动 NATS 和 etcd。模板样例使用 `nats://127.0.0.1:14222` 和 `http://127.0.0.1:12379`。Windows 开发环境可先按框架指南生成配置并手工启动 etcd，再用模板配置启动有四个服务用户的 NATS。[本机 etcd 步骤](https://github.com/haihhhhh/ht_server_frame/blob/master/docs/implementation/local-services.md) · [模板 NATS 配置](nats.md)
- 在 MySQL 创建业务库，例如 `CREATE DATABASE ht_game_dev CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;`。将 `configs/account.json`、`game.json`、`world.json` 分别复制为同目录下的 `account.local.json`、`game.local.json`、`world.local.json`。在三个副本的 `mysql_dsn` 中分别填写各服务可访问的地址、凭据和相同的业务库名。各数据库用户需要相应的 DDL 和读写权限。[连接串格式](service-config.md#配置各服务的-mysql-地址)
- 各服务须使用同一环境的 NATS、etcd 和 `prefix`。每个服务进程单独设置 `HT_NATS_USER` 为服务名、`HT_NATS_PASSWORD` 为其在 NATS 上的密码。
- 本机账号配置开启 `allow_test_login` 并启用渠道 1。示例客户端用 `-channel-id 1 -username alice` 登录，首次在这个渠道输入新名字时创建账号。测试正式数据副本或对接平台的配置见[账号登录方式](accounts-and-roles.md)。
- 确认 `account` 和 `game` 的 `id_node` 不重复。样例分别使用 1 和 2，其他发号进程也要分配独立编号。见[配置说明](service-config.md)。

## 运行

从模板根目录分别在三个终端执行，每个终端使用对应服务的环境变量。以下命令让 account 和 game 读取刚填写的本机配置，gateway 使用默认的 `configs/gateway.json`。

```bat
scripts\Start.bat account configs\account.local.json
scripts\Start.bat game configs\game.local.json
scripts\Start.bat gateway
```

在客户端终端执行 `bin\client.exe -channel-id 1 -username alice -zone default -use-exp-item 1`。需要挑战 Boss 时，在另一个终端运行 `scripts\Start.bat world configs\world.local.json` 并为客户端添加 `-boss`。Linux 启动方式相同，例如 `sh scripts/Start.sh game configs/game.local.json`，客户端使用 `./bin/client`。更多操作见[示例客户端](sample-client.md)。

在服务终端输入 `status` 查看运行状态，输入 `stop` 正常停服。运行机需要服务程序、配置、game 的完整表包及基础服务连接，部署步骤见[运行手册](operations.md)。
