# In-process database service

[简体中文](database.md) · **English**

The account, game and world processes each open a MySQL connection pool and a set of database task queues. The gateway does not connect to MySQL. The project ID generator issues signed 64-bit primary keys for accounts and roles. Each service's `mysql_dsn` must point to an existing database, and its database user must be able to create and migrate tables. See [MySQL connection settings](service-config.en.md#mysql-connection-settings).

## Create tables at startup

Before the service accepts requests, `database.Open` acquires a MySQL named lock and runs GORM `AutoMigrate` for each entry in `Models()` on the same database connection. Processes that share a database take turns running migrations. A process waits up to five seconds for the lock. Failure to acquire it or migrate any model fails startup. Earlier MySQL DDL statements may already have taken effect. Register new models once in the shared list and handle conversions of existing business data separately. See the [model list](../common/model/database/models.go) and [startup migrations](../infrastructure/database/schema.go).

The accounts table has a unique index on the numeric channel ID (`channel_id`) and the channel's user identifier (`subject`). If an old development database still uses string channels, start with an empty database to let startup create the current schema.

## Queue tasks and receive results

| Entry point | When to use it | What completion means |
| --- | --- | --- |
| `database.RunAndWait(ctx, service, key, size, fn)` | Account lookup at login, role selection, loading data, or a write whose result is needed immediately | The caller waits for a result or until its context ends. A timeout can occur even if a write takes effect. |
| `service.Submit(ctx, key, size, fn)` | A component submits a copy of its changes for background saving | The return value indicates whether the queue accepted the task. The returned channel delivers the final execution error. Submitted background tasks have their own execution deadline. |
| `database.WaitForSave(ctx, lastSave, submitErr)` | Waiting for the last save on exit | Reports the final save result and any error submitting the current batch. Earlier batches may already have failed. |

Within **one process**, the same key always maps to the same queue. Role reads and writes and player component saves use `database.AccountKey(accountID)`. Before registration, the key encodes the channel and user identifier. A Boss uses its scope identifier. A task callback uses its supplied DB handle and its own data. Enqueuing another task on the same queue and waiting for it would block the queue. Concurrent creation across processes still requires a unique index, lock or transaction. See [submit and wait](../infrastructure/database/task.go).

`db_queues` defaults to 4 and accepts values from 1 through 8. Each queue accepts up to 256 unfinished tasks and an estimated total of 4 MiB. The execution timeout is three seconds. The connection pool allows up to eight connections. The queue rejects work that would exceed its limits. On shutdown, the service closes all queues to new tasks, drains them and then closes the pool. `Service.Close` waits up to five seconds. If it times out, draining continues in the background as long as the process stays alive. See the [database service](../infrastructure/database/service.go).

Periodic saving combines one player's changes into one task. It writes modules in sequence, without a shared transaction across modules. An asynchronous failure is logged and is not replayed automatically. A queue local to one node cannot prevent stale writes from another node. See [component saving](../servers/game/internal/player/storage/save.go).
