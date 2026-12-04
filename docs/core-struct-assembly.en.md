# How the four services fit together

[简体中文](core-struct-assembly.md) · **English**

Game creates its `PlayerManager` at startup. When a player first enters a role, the manager creates an entry and an empty `Player`. The player starts handling ordinary requests only after the role data has loaded, the inventory and other components have been restored, and their entry callbacks have completed.

A solid arrow shows creation, ownership, or lifecycle management. A dotted arrow shows one object using another in the same process. A thick arrow is an RPC across processes through Pitaya and NATS. Each service process has its own `App`, `Host`, and Pitaya instance. [How the framework assembles App, Host, and Pitaya](https://github.com/haihhhhh/ht_server_frame/blob/master/docs/architecture/01-modules.en.md)

```mermaid
flowchart TB
    subgraph F["Startup objects in each process"]
        R["runtime.Resources<br/>Resources selected by this service"]
        A["app.App"]
        H["host.Host<br/>Starts and stops modules in dependency order"]
        N["Pitaya<br/>Sessions and request dispatch"]
        R -.->|supplies resources during assembly| A
        A --> H
        A -->|assembles via ht.transport| N
    end

    subgraph GW["gateway · Client connections"]
        L["handler.Account.Login"]
        C["connection.Manager"]
        E["accountEntry<br/>Current connection and backend bindings"]
        L -.-> C
        C -->|users| E
    end
    subgraph AC["account · Accounts and role records"]
        V["CredentialRPC"] -.-> AS["account.Service<br/>Verifies credentials and finds or creates accounts"]
        AR["AccountSessionRPC"] -.-> AM["AccountManager"]
        AR -.-> RS["roles.Service<br/>Zones and role records"]
        AM -->|users| SL["accountSlot<br/>Online Account and account loop"]
    end
    subgraph GM["game · Online characters"]
        GS["PlayerSessionsLifecycle<br/>Session cleanup and shutdown"] -->|Sessions| GR["PlayerSessionRPC<br/>Checks bindings and dispatches requests"]
        GR -.-> PM["PlayerManager"]
        PM -->|onlinePlayersByAccount| PE["onlinePlayerEntry<br/>Player loop"]
        PE -->|state| P["Player"]
        P -.->|uses playerManager to push messages| PM
        P -->|components| PC["modules.PlayerComponents"]
        PC --> INV["inventory.Module<br/>Inventory"]
        PC --> PF["profile.Module<br/>Role profile"]
        PC --> OS["onlinestats.Module<br/>Online statistics"]
        PC --> CH["challenge.Module<br/>Personal challenge attempts"]
        INV -.->|profile field of type RoleProgress| PF
    end
    subgraph WD["world · Shared Boss"]
        WR["BossRPC"] -.-> BS["boss.Service"]
        BS --> ST["bossState<br/>Current Boss HP"]
    end

    H -->|gateway Host| C
    H -->|account Host| AM
    H -->|game Host| PM
    H -->|game Host| GS
    H -->|world Host| BS
    L ==>|Credentials.Authenticate| V
    C ==>|Accounts.Attach / Accounts.HandleSessionCommand| AR
    C ==>|Cluster.Dispatch| GR
    CH ==>|Boss.Claim / Boss.Attack| WR
```

## What each service builds at startup

`runtime.Run` creates `runtime.Resources` for the process. Each service's `Run` opens the resources it needs, constructs its managers, and passes objects that should start and stop with the process to `runtime.NewApp` as `host.Entry` values. For example, game's `players` depends on `database` and `tables`, and `player_sessions` depends on `players`. RPC entry points register separately with Pitaya. Their handlers call the corresponding manager. [Shared startup](../infrastructure/runtime/server.go) · [Process resources](../infrastructure/runtime/resources.go)

| Service entry point | Built when the process starts | State created after login or on demand |
| --- | --- | --- |
| [gateway](../servers/gateway/server.go) | `connection.Manager` uses account and game ownership lookups to locate backends. Pitaya manages the underlying client connections and sessions. | An `accountEntry` for each account tracks the current connection and the binding confirmed by account and by game. A replacement login on the same gateway can reuse the entry. |
| [account](../servers/account/server.go) | `account.Service` verifies channel identities and finds or creates accounts. `AccountManager` manages online accounts. `roles.Service` provides zones and role records. All three use the process's database service. | An `accountSlot` holds the online account and its executor. An account can have multiple role records. Creating one on the zone selection screen does not require entering game. |
| [game](../servers/game/server.go) | `PlayerManager` holds the database and the component loader. The loader reads configuration tables. When game assembles challenge, it passes the game App and Boss ownership lookup directly to that module. | An account can bind to game before it chooses a role and loads the `Player`. Each online role has its own executor, gameplay components, and save helper. |
| [world](../servers/world/server.go) | `BossRPC` calls `boss.Service`, which queues requests by Boss scope. | A `bossState` holds the Boss HP that all players in that scope share. Each character's challenge component keeps its own remaining attempts. |

## From login to an inventory action

1. **Verify the account.** On gateway, `handler.Account.Login` goes through `app.HandleRequest` to `handleLogin`. Before binding, `App.Login` calls `verifyLogin`, which sends an RPC to `account.Credentials.Authenticate`. `Credentials` is the registered component name. The receiving Go method on account is `(*CredentialRPC).Authenticate`. Once the account ID has returned and the current session is bound, gateway calls `(*connection.Manager).ConfirmBackendBindings` to have the backends confirm the connection. [Gateway login](../servers/gateway/internal/handler/login.go) · [Registration](../servers/account/routes.go) · [Receiving method](../servers/account/internal/handler/credential_rpc.go)
2. **Enter a role.** On game, `PlayerManager.load` uses `storage.Load` to read role and gameplay data. Then `modules.Loader.Load` restores components in dependency order. Each role gets its own `PlayerComponents`. During restoration the inventory gets this character's profile and keeps it as a `RoleProgress` interface for later calls. The Player becomes ready once every component completes entry. [Loading the role](../servers/game/internal/player/enter.go) · [Assembling components](../servers/game/internal/player/modules/load.go) · [Restoring inventory](../servers/game/internal/player/modules/inventory/restore.go)
3. **Use an item.** Gateway's `PlayerForwarder` hands the request to `connection.Manager.ForwardPlayer`, which forwards it to the game node responsible for this player. Once the request reaches the player loop, the framework and template have decoded and dispatched it. Inventory's `HandleUseExpItem` handles the item and updates the profile's experience through `RoleProgress`. The reply reports the affected item's remaining quantity, experience, and level. A later periodic save submits the changes to the DB queue. [Gateway forwarding](../servers/gateway/internal/connection/player_forward.go) · [Inventory handler](../servers/game/internal/player/modules/inventory/action.go) · [Full message flow](business-request-flow.en.md)

For character-specific gameplay, add a [player module](player-modules.en.md). Each online character gets an instance. For a separate service that owns shared state, see the [world Boss example](public-service.en.md).
