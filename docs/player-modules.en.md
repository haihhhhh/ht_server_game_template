# Player gameplay modules

[简体中文](player-modules.md) · **English**

Each gameplay package under `servers/game/internal/player/modules/` owns its online component, protocol handlers, and restoration function. `PlayerComponents` assembles the components for one player. After the player enters a role, one loop processes that character's requests and periodic callbacks in order.

## Inside an experience item request

1. In `inventory/restore.go`, `modules.Register` registers the component, its restoration function, and its prerequisite, `profile`. During restoration, inventory checks that the profile is available and keeps a `RoleProgress` interface to it. Both components keep the address of the same `components.Config` field. [Restoring inventory](../servers/game/internal/player/modules/inventory/restore.go)
2. Inventory registers a component method in `action.go`. The dispatcher looks up the method by request type. Once inside the player loop, it passes that player's inventory as the receiver. [Request registration](../servers/game/internal/player/modules/inventory/action.go)
3. `HandleUseExpItem` calls `UseExpItem` directly on the same component. It reads the configuration, checks stock, the level requirement, and the experience cap, then deducts items and asks the profile component to update experience. The response contains the item ID, remaining quantity, experience, and level. [Item rules](../servers/game/internal/player/modules/inventory/use_exp_item.go) · [Full request flow](business-request-flow.en.md)

```go
func init() {
    modules.RegisterLocalAction(Feature, (*Module).HandleUseExpItem)
}
```

For a new ordinary request, declare the Req and Rep in the protocol repository and regenerate the gateway forwarder. Use `RegisterLocalAction` for a handler that only reads or updates player memory. Its method takes the request alone. Use `RegisterAction` for a handler that queries a database or calls another service. Its method takes `ctx` and the request, as in the [world Boss challenge](../servers/game/internal/player/modules/challenge/world_boss.go). Both run on the same player queue. The queue estimates the cost of a request as its encoded Protobuf size plus 128 bytes.

## Add a gameplay package

- Define a component under `modules/<feature>/` and implement `Name`, `AfterLoad`, `Enter`, `Leave`, `Snapshot`, and `OnSaveQueued`. Implement `Tick(time.Time)` if the component needs periodic work. Implement `FillClientState(*pb.PlayerState)` if its data belongs in a full client sync. [Component interfaces](../servers/game/internal/player/modules/module.go)
- Register the component in its own `restore.go`. The restoration function takes `components` and `data`. Read already assembled dependencies from `components` and the selected role from `data.Role`. If the component needs more saved data, add its model to the project's `Models()` and extend `modules.LoadData` and `storage.Load`. Write initial values in game's first-entry transaction. An empty inventory can belong to an existing role. Only the role's first-initialization marker controls starter rewards. [Loading](../servers/game/internal/player/storage/load.go) · [Initial data](../servers/game/internal/player/storage/initialize.go)
- After adding or removing a gameplay package, run `go run ./tools/moduleimports` from the template root, or run the Build script to generate the imports automatically. Editing methods in an existing package does not require regenerating the import list. Leave generated files out of Git.

### Push after a request reply

A component that needs to send a notification after a reply embeds `*modules.ReplyPushes` and stores `&components.ReplyPushes` during restoration. For example, the profile's `ApplyExp` calls `profileModule.PostPush(&pb.LevelUpNotice{Level: level})` when the level actually increases. Inventory returns `UseExpItemRep` as usual. Both travel back to gateway in one internal RPC. Gateway first queues the reply on the original connection's Pitaya send queue, then queues the collected notifications there in order. [Profile example](../servers/game/internal/player/modules/profile/experience.go) · [Message flow](business-request-flow.en.md)

Each request has its own notification collection. A failed request, panic, or one-way Notify does not leave pushes for the next request. If the original connection closes after the reply, remaining notifications may not arrive. Use current state to recover on reconnect. Use `Player.Push` for immediate notifications independent of a reply.

Attached messages must be registered and fit within the internal RPC and gateway size limits. If a business operation has already changed memory and the push turns out to be too large or cannot be encoded, the request returns an error but the in-memory changes still apply. Clients should check state with `Current` before repeating actions such as item consumption.

## Entry, ticks, and exit

Game checks component names and dependencies at startup. A duplicate name, missing prerequisite, or dependency cycle causes startup to return an error. Once validated, all players use the same assembly order. [Component registry](../servers/game/internal/player/modules/registry.go)

`PlayerManager.load` reads the selected role and its module data in one DB task for the account. After restoring all components in dependency order, it runs each component's `AfterLoad`. Only after those checks succeed does it run `Enter` and mark the player ready. Replacing the connection does not run `Enter` again. If an existing role has no saved row for a module, the loader supplies a zero value and a missing-record flag. It does not reissue the five starter items or three challenge attempts. [Restoration order](../servers/game/internal/player/enter.go)

- `profile` holds the role profile, preferences, and experience. Saving a name change updates only `roles.name`. Refreshing the role list reads the saved name.
- `inventory` holds item quantities, with up to 1,000,000 of one item and at most 256 distinct item types. A save copies only changed entries, batch-deletes those now at zero, and batch-inserts or updates the rest. [Inventory saves](../servers/game/internal/player/modules/inventory/inventory.go)
- `online_stats` increments the entry count on entry. On Tick and exit, it updates online seconds using actual elapsed time. It does not require a separate client endpoint.
- `challenge` holds the player's remaining challenge attempts. Game opens the Boss ownership registry at startup. When restoring a role's challenge component, game calls its `BindWorld` and passes the registry and RPC entry point. The component checks both dependencies in `AfterLoad`. On attack, challenge looks up the node that owns the Boss. It spends one attempt only after world reports success. [Game assembly](../servers/game/server.go) · [Challenge assembly](../servers/game/internal/player/modules/challenge/restore.go) · [World Boss example](public-service.en.md)

For gameplay dates, use the time passed to a callback or the `components.BusinessNow` function obtained during restoration. For elapsed online time, use `components.OnlineDuration()`. Changing the business clock through GM leaves the real Tick and save intervals unchanged. If a slow request spans several ticks, the loop runs one update without replaying missed ticks. [Player scheduling](../servers/game/internal/player/tick.go)

Periodic saves and exit both collect changes through `Snapshot`. Return `nil` for an unchanged component. Each task provides a `Write` function that reads an **independent copy**. For variable-length strings or batches, include an estimate in `ExtraBytes`. The save entry point counts 128 bytes per nonempty snapshot plus the extra estimate. A successful enqueue calls `OnSaveQueued`, allowing modules to clear the changes included in that task. Changes remain marked if enqueueing fails. Later database execution failures are logged. Some module writes may succeed while others fail. On disconnect, game first waits for the loop to stop, runs the leave callbacks, submits remaining changes, and waits up to five seconds for the player's last submitted task. [Save entry point](../servers/game/internal/player/storage/save.go)
