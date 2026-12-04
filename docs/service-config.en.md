# Service configuration

[简体中文](service-config.md) · **English**

When started from the template root, gateway, account, game and world each read `configs/<service>.json` by default. In GoLand, set the working directory to the template root. To use another instance's configuration, pass `-config configs/game-2.local.json` to the executable or pass the path as the second argument to the startup script, for example `scripts\Start.bat game configs\game-2.local.json`.

Startup applies built-in defaults, reads the selected file, applies supported environment overrides and validates the result. Startup fails if the file is missing, exceeds 64 KiB, contains unknown fields or contains a second JSON value. Restart the process after editing its runtime configuration. Table packages have a separate `reload-tables` command.

The gateway's `address` controls its client listener. Configure NATS and etcd separately with a loopback or private IP address and a port. See [network address examples](nats.en.md).

## Resources and defaults by service

| Service | Resources | Service-specific JSON fields and defaults |
| --- | --- | --- |
| gateway | WebSocket, connected clients, account and player ownership lookups | `address` defaults to `127.0.0.1:3250` and `max_sessions` to 128. A slot stays reserved until disconnect notification finishes. A replacement login on the same gateway reuses the account entry. |
| account | MySQL, ID generator, `account-owners`, logical zones and role directory | `roles_per_zone` 1 (per account and zone, range 1–100), `max_accounts` 128, `account_queue` 64, `save_seconds` 10. The default `zones` list contains one open zone named `default`. |
| game | MySQL, ID generator, Luban tables, `game-owners` for players and `bosses` for shared Boss state | `max_players` 128, `player_queue` 64, `tick_ms` 1000, `save_seconds` 10. |
| world | MySQL, the `bosses` ownership registry and in-memory Boss state | `max_scopes` 128, `queue_capacity` 64, `save_seconds` 10. |

All four services connect to NATS and etcd and use the environment's business clock. `db_queues` defaults to 4 and accepts 1–8 when the service opens a database. Only game opens the table package under `tables`, which defaults to `tables/exported`. The gateway looks up the same account ID in two registries. `account-owners` identifies the account node handling the online account. `game-owners` identifies the game node handling the online player. See the [configuration examples](../configs/).

Each `zones` entry has an `id`, `name` and `open` flag. Configure 1–100 entries with unique IDs. The ID and name limits are 64 and 128 bytes respectively. Give every account instance the same zone configuration. Player ticks follow elapsed time since entry. If a slow request spans several tick intervals, game runs one tick. Periodic saving starts a new interval after each attempt finishes. See [player modules](player-modules.en.md).

## MySQL connection settings

Account, game and world each read `mysql_dsn` from their own JSON file. It contains the database user, password, address, port and database name. Gateway needs no database configuration. Replace the placeholders in this example game setting.

```json
{
  "mysql_dsn": "user:password@tcp(host:3306)/database?parseTime=true&charset=utf8mb4"
}
```

For local development, copy `configs/game.json` to `configs/game.local.json`, fill in the connection string in the copy and start with `-config configs/game.local.json`. Do the same for account and world using their own files. Git ignores `configs/*.local.json` so real credentials can stay on your machine.

The template expects one shared application database. Supply a separate JSON file for each service image, using the address and credentials available to that process and the name of the application database. Account writes role records. Game reads and updates the same row on entry, so both services need read and write access to the same role table.

## Environment variables

| Variable | Purpose |
| --- | --- |
| `HT_NATS`, `HT_ETCD` | Override `nats` and `etcd` in the JSON file. See [NATS configuration](nats.en.md) for address formats, authentication and environment isolation. |
| `HT_NATS_USER`, `HT_NATS_PASSWORD`, `HT_NATS_PASSWORD_FILE` | Give each service its own NATS user. Supply the password directly or in a single-line UTF-8 file. The file takes precedence when specified. |
| `HT_MYSQL_DSN` | Supplies a connection string including the database name when the current service's `mysql_dsn` is missing or empty. |
| `HT_LOGIN_CREDENTIAL` | Platform credential or authorization code sent by the sample client. Select the channel with `-channel-id`. For internal username login, leave this variable empty and enable `allow_test_login` in account's configuration. See [login channels](accounts-and-roles.en.md). |
| `HT_INSTANCE`, `HT_LOG_LEVEL` | Override the instance label in logs and the process log level. Both apply to application and Pitaya logs. If `instance` is empty, the process generates a label for this run. The log label and the Pitaya `server_id` serve separate purposes. |
| `HT_DIAGNOSTICS_ADDR`, `HT_DIAGNOSTICS_TOKEN`, `HT_PPROF`, `HT_TRACE` | Configure the loopback diagnostics listener, access token, performance profiling and tracing. See [logging and diagnostics](observability.en.md). |

## ID generator node (id_node)

Account and game must each set `id_node` explicitly in JSON to a value from 0 through 1023. The examples use 1 and 2 respectively. Assign a distinct number to every additional ID-generating process. Processes that share an application ID space must use the same etcd registration, even when their service types or discovery prefixes differ. At startup, each process claims `/ht/idgen/nodes/<number>/owner` exclusively. The key has no TTL. Startup fails if the number is in use. Accounts and roles receive locally generated positive `int64` IDs. The Pitaya session and etcd ownership keys use the account ID in decimal text.

During normal shutdown, the generator records `last-id` and releases its own `owner` in the same etcd transaction. After an abnormal exit, confirm the old process cannot resume and preserve `last-id`. Before reusing the number, verify that the machine clock has passed the last time the old process could have issued an ID. Read the owner and its revision, then use an etcd transaction to compare that revision and delete only that owner. If you cannot establish this safely, keep the old claim and assign a previously unused number to the new process.
