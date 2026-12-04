# Add a gameplay feature to the template

[简体中文](development.md) · **English**

Follow [run from source](getting-started.en.md) to generate the protocol, tables and player component imports, then start account, game and gateway. Start world if you want to challenge a Boss. See the [sample client](sample-client.en.md).

## Find the process to change

| Process | What it assembles at startup | Application responsibilities |
| --- | --- | --- |
| [gateway](../servers/gateway/server.go) | Connection manager and ownership lookups for account and game | [Gateway routes](../servers/gateway/routes.go) register login, zone listing, role creation, generated Player forwarding and internal connection RPCs. |
| [account](../servers/account/server.go) | ID generator, database, account ownership, online accounts and logical zone directory | Verifies credentials, binds connections to accounts, looks up roles and creates role records. Change per-zone role limits or creation rules here. |
| [game](../servers/game/server.go) | ID generator, database, configuration tables, game and Boss ownership, player manager | [Game routes](../servers/game/routes.go) register session and player requests. First entry writes starter data. Player components handle gameplay afterward. |
| [world](../servers/world/server.go) | Database, shared-state ownership and Boss state | The internal `Boss.Claim` RPC claims a scope. `Boss.Attack` changes its health. |

```mermaid
flowchart LR
    C[Client] <-->|WebSocket| G[gateway]
    G <-->|Pitaya RPC| N[NATS]
    N <--> A[account]
    N <--> P[game]
    N <--> W[world]
    A --> AQ[Account DB queues]
    P --> PQ[Game DB queues]
    W --> WQ[World DB queues]
    AQ --> DB[(MySQL)]
    PQ --> DB
    WQ --> DB
    E[(etcd)] -. Node discovery and ownership .- G
    E -.- A
    E -.- P
    E -.- W
```

NATS carries internal RPCs to nodes. etcd provides node discovery and ownership records. Each process holds its own application state and saves it to the database. See [NATS configuration](nats.en.md) for addresses and credentials.

## Two representations of an account ID

Application code uses `accountID int64` for the database's `Account.ID`. Pitaya binding and ownership lookups use `accountUID string`, the decimal representation of the same account ID. For example, account `123456` has UID `"123456"`. The template stores that string in `access.Identity.UserID`.

At login, call `clusterlink.AccountUID(accountID)` to obtain the binding value. When application code needs the numeric primary key from a binding, use `clusterlink.ParseAccountID(accountUID)` and handle its error. See [account ID conversion](../common/clusterlink/account_id.go).

## Add an inventory request

1. Define the request and reply in the protocol source `game.proto`, add them to the message catalog and declare the RPC on the `Player` service. Return the current values relevant to this operation. See [requests and replies](protocol-replies.en.md).
2. From the template root, run `scripts/Generate-Protocol.bat` or `sh scripts/Generate-Protocol.sh`. The generated `PlayerForwarder` forwards the request through gateway to the game process that owns the role. Keep business logic out of generated files.
3. Register the component method in its gameplay package. Inventory uses `modules.RegisterLocalAction(Feature, (*Module).HandleUseExpItem)` because it only changes memory. Its method receives the request directly. For actions that wait on a database or RPC, use `RegisterAction` to receive the request's `ctx`. The dispatcher retrieves the component instance on the player's loop. See the [inventory entry point](../servers/game/internal/player/modules/inventory/action.go) and the [Boss entry point](../servers/game/internal/player/modules/challenge/world_boss.go).
4. Implement the gameplay in the same package. Inventory checks stock and usage rules, then asks the role component whether it can gain experience. In the same callback, it consumes the item, grants the experience and returns the dedicated reply. See the [item method](../servers/game/internal/player/modules/inventory/use_exp_item.go) and the [numbered request flow](business-request-flow.en.md).

For an entire new gameplay package, register its restore function in `modules/<feature>/restore.go`. After adding or removing a package, run `go run ./tools/moduleimports` or the Build script. For a shared entry point or an endpoint that must work before login, also consider service registration and admission requirements. Ordinary player actions need neither handwritten gateway forwarding nor a new internal command enum value.

## Add persistence, configuration or shared gameplay

| Task | Where to change the template |
| --- | --- |
| Add a database model | Define the GORM model in `common/model/database` and add it to `Models()`. For a new independent entity such as an account or role, obtain its `int64` primary key from the configured `IDGenerator.Next()`. Related rows can use existing IDs or composite keys. See [database service](database.en.md). |
| Load and save player data | Add the query result to `modules.LoadData` and read it in the same DB task in `player/storage/load.go`. The component receives the data during restoration. Its `Snapshot` supplies an independent copy and a write method. Use `FillClientState` for fields needed in full client state synchronization. See [player modules](player-modules.en.md). |
| Give a new role starter items or other initial data | Use the supplied transaction in [game's first-entry initialization](../servers/game/internal/player/storage/initialize.go). Returning an error rolls back the starter data and leaves the role record created by account available for the next entry attempt. |
| Read designer-authored configuration | Generate the raw tables with Luban and add lookups and checks in `common/gamedata`. Player components share one read-only configuration version for a request. See [data types and reload](data-models.en.md). |
| Let multiple players modify shared state | Follow the [World Boss example](public-service.en.md). Look up the owning node by scope and change its state via a targeted RPC. Avoid a synchronous callback to a player who is waiting for that RPC's result. |

## Three concurrency rules for application code

1. **Change data on the loop that owns it.** Requests and ticks execute in order for one player. An authorized in-process management endpoint can use `PlayerManager.CallTrusted` for a player online on that node, or `AccountManager.Call` for an online account. The caller must verify permission and ownership first.
2. **Give background work independent data.** Copy changed fields into the save task. Keep online player objects, component pointers and mutable maps or slices out of DB tasks. A process executes one account's DB tasks in sequence. Writes to different modules can partially succeed.
3. **Use manager locks for lookups and state transitions.** Game checks the binding and player state before enqueueing a request and again when it executes. Gateway's `acquireReadyConnection` waits for that account's turn, then checks that its connection is still valid. Immediately defer `client.slot.releaseTurn()` and issue the RPC from the current goroutine. If you already hold the turn, call the backend directly. Trying to acquire the same turn twice waits until the call times out. For a game-to-player push, gateway checks the binding separately to avoid waiting on a forwarder that is itself waiting for a reply. See [queue a player request](../servers/game/internal/player/call.go) and [targeted pushes](player-messages.en.md).

Use `components.BusinessNow()` or the business timestamp supplied by the lifecycle method for ordinary gameplay time. Use `components.OnlineDuration()` for elapsed time online. Moving the business date backward with a GM command does not rewind ticks or save timers. See the [operations guide](operations.en.md) for startup, shutdown, clock commands and manual recovery.
