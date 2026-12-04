# Run from source

[简体中文](getting-started.md) · **English**

## Set up four sibling checkouts

```text
workspace/
  ht_server_frame/
  ht_server_game_template/
  ht_server_game_protocol/
  ht_server_game_tables/
```

To clone the repositories for the first time, start in an empty parent directory.

```sh
git clone https://github.com/haihhhhh/ht_server_frame.git
git clone https://github.com/haihhhhh/ht_server_game_template.git
git clone https://github.com/haihhhhh/ht_server_game_protocol.git
git clone https://github.com/haihhhhh/ht_server_game_tables.git
cd ht_server_game_template
```

The template uses a `replace` directive in `go.mod` to load the framework. The other two repositories provide the Protobuf definitions and Luban table sources. To reproduce a workflow build, check out the three companion revisions listed in [source-revisions.json](../ops/ci/source-revisions.json) at that template commit. Run the commands below from the template root.

## Generate and build

The build machine needs Go 1.27.2, protoc 25.1 for its platform, Luban 5.1.0 and the .NET 8 runtime. Go runs the generators and builds the services. .NET runs Luban. A machine that only runs the built binaries and table package does not need these tools. The Windows CMD example assumes Go and .NET are on `PATH` and that you have placed the other tools in a sibling `tools` directory. Adjust the paths to match your machine.

```bat
set "LUBAN_DLL=%CD%\..\tools\luban-5.1.0\Luban\Luban.dll"
scripts\Install-ProtocolTools.bat "..\tools\protoc\bin\protoc.exe"
scripts\Generate-Protocol.bat
scripts\Generate-Tables.bat
scripts\Build.bat
```

On Linux, use the corresponding shell scripts and the Linux protoc binary.

```sh
export LUBAN_DLL="$PWD/../tools/luban-5.1.0/Luban/Luban.dll"
sh scripts/Install-ProtocolTools.sh ../tools/protoc/bin/protoc
sh scripts/Generate-Protocol.sh
sh scripts/Generate-Tables.sh
sh scripts/Build.sh
```

Continue only after each step succeeds. Set `GO_EXE` or `DOTNET_EXE` to use a specific executable. The install script copies protoc into the template's `.tools/protobuf/bin` and prepares protoc-gen-go v1.31.0. `Build` generates the player module imports, compiles gateway, account, game, world and client, then runs `go vet ./...`. If building in an IDE, first generate the protocol and tables, then run `go run ./tools/moduleimports`.

## Prepare the backing services

- Start NATS and etcd. The examples use `nats://127.0.0.1:14222` and `http://127.0.0.1:12379`. On Windows, follow the framework guide to generate the development configuration and start etcd manually. Use the template's four-user configuration to start NATS. See [local etcd setup](https://github.com/haihhhhh/ht_server_frame/blob/master/docs/implementation/local-services.en.md) and [template NATS configuration](nats.en.md).
- In MySQL, create the application database, for example with `CREATE DATABASE ht_game_dev CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;`. Under `configs`, copy `account.json`, `game.json` and `world.json` to `account.local.json`, `game.local.json` and `world.local.json` respectively. In each copy set `mysql_dsn` to the address and credentials accessible to that service and the same database name. Each database user needs the appropriate DDL, read and write permissions. See [connection settings](service-config.en.md#mysql-connection-settings).
- Use the same environment's NATS, etcd and `prefix` across services. For each process, set `HT_NATS_USER` to the service name and `HT_NATS_PASSWORD` to that user's NATS password.
- The local account configuration enables `allow_test_login` and channel 1. The sample client logs in with `-channel-id 1 -username alice`. A new name on this channel creates an account the first time it is used. For testing a copy of production data or integrating a platform, see [account login methods](accounts-and-roles.en.md).
- Give account and game different `id_node` values. The examples use 1 and 2. Assign a distinct number to every additional process that issues IDs. See [service configuration](service-config.en.md).

## Run the services

From the template root, run the following in three separate terminals with each service's own environment variables. Account and game read the local configuration files you just prepared. Gateway uses `configs/gateway.json` by default.

```bat
scripts\Start.bat account configs\account.local.json
scripts\Start.bat game configs\game.local.json
scripts\Start.bat gateway
```

In the client terminal run `bin\client.exe -channel-id 1 -username alice -zone default -use-exp-item 1`. To challenge a Boss, start `scripts\Start.bat world configs\world.local.json` in a fourth terminal and add `-boss` to the client command. Linux uses the same service arguments, for example `sh scripts/Start.sh game configs/game.local.json` and `./bin/client`. See the [sample client](sample-client.en.md) for more operations.

Enter `status` in a service terminal to inspect it and `stop` for normal shutdown. Runtime deployment needs the service binaries, configuration, a complete table package for game, and access to the backing services. See the [operations guide](operations.en.md).
