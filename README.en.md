# Go game server template

[简体中文](README.md) · **English**

Run a player session from login to a saved character, then follow the same code to add your own gameplay. This Go project uses [ht_server_frame](https://github.com/haihhhhh/ht_server_frame/blob/master/README.en.md) and Pitaya and includes a working client.

| Service | Responsibility |
| --- | --- |
| [gateway](servers/gateway/) | Accepts client WebSocket connections, coordinates login and connection replacement, and forwards requests to the node responsible for the account or player. |
| [account](servers/account/) | Verifies channel identities, finds or creates accounts, lists characters by zone and creates character records. |
| [game](servers/game/) | Loads the selected character, runs each player's requests and ticks in order, and periodically saves changes. The template includes a character profile, inventory and personal challenge attempts. |
| [world](servers/world/) | Runs shared gameplay. Players connected to different game nodes can attack the same world boss in their zone. |

Services communicate over NATS RPC. etcd tracks service instances and assignments. MySQL stores accounts, characters and gameplay data. The [experience item walkthrough](docs/business-request-flow.en.md) shows one request crossing the gateway, game process and player components.

## First run

1. Follow [Run from source](docs/getting-started.en.md). Put this repository beside the [framework](https://github.com/haihhhhh/ht_server_frame/blob/master/README.en.md), [protocol definitions](https://github.com/haihhhhh/ht_server_game_protocol/blob/master/README.en.md) and [game tables](https://github.com/haihhhhh/ht_server_game_tables/blob/master/README.en.md). Generate the protocol and tables, then build.
2. Prepare NATS, etcd and MySQL. Configure and start account, game and gateway. Start world as well to try the boss encounter.
3. From the template root, run the command below. With the development configuration, a new account gets a character the first time it enters a zone where it has none. The client uses one experience item, prints the remaining quantity, experience and level, then leaves the character.

```sh
go run ./cmd/client -channel-id 1 -username alice -zone default -use-exp-item 1
```

The example accepts username-only login on a trusted development network. Before serving real players, disable that option and [connect your channel verifier](docs/accounts-and-roles.en.md#configure-login-channels).

## Find your way around

| What you want to do | Start here |
| --- | --- |
| Create your own project | [Create a project](docs/create-project.en.md) |
| Follow startup, login and node assignment | [Service and component relationships](docs/core-struct-assembly.en.md) · [Login and character selection](docs/cluster.en.md) |
| Add a protocol message, table or gameplay feature | [Development guide](docs/development.en.md) · [Player modules](docs/player-modules.en.md) · [Game tables and reloading](docs/data-models.en.md) |
| Decide where shared state lives and how to save it | [World boss example](docs/public-service.en.md) · [State ownership](docs/state-scopes.en.md) · [Database service](docs/database.en.md) |
| Deploy, monitor and maintain a service | [Service configuration](docs/service-config.en.md) · [Logs and metrics](docs/observability.en.md) · [Offline images, shutdown and recovery](docs/operations.en.md) |

A routine gameplay reply confirms the in-memory change. Database saves run periodically. A failed node can lose recent changes, and players who still have an owner are not automatically reassigned. See the [next major version roadmap](https://github.com/haihhhhh/ht_server_frame/blob/master/TODO.en.md) for the open design questions.

[MIT license](LICENSE)
