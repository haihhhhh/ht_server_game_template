# Follow an experience item request from client to database

[简体中文](business-request-flow.md) · **English**

This walkthrough starts with a player who has logged in, selected a role, and entered game. The client sends a `UseExpItemReq`. On success it receives a `UseExpItemRep` containing the item ID, remaining quantity, experience, and level. The step numbers also appear in source comments. Search for `R04`, `R09`, or `S02`, for example, to find the relevant code.

Look for `TODO(业务扩展)` in the source to find places to add gameplay.

## Request and response (R01–R12)

```mermaid
sequenceDiagram
    participant C as Client
    box gateway process
        participant W as Numeric protocol adapter and Pitaya
        participant F as PlayerForwarder
        participant G as connection.Manager
    end
    participant N as NATS
    box game process
        participant H as PlayerSessionRPC
        participant M as PlayerManager
        participant Q as Player executor
        participant P as Player and PlayerComponents
        participant I as inventory.Module
        participant R as profile.Module
    end
    C->>W: R01 Catalog.EncodeRequest encodes the message number and payload, then the client sends UseExpItemReq
    W->>F: R02 protocolDecoder.Decode restores the route and Pitaya calls UseExpItem
    F->>G: R03 HandleRequest checks the ClientSession identity, creates an empty Rep, and passes it to ForwardPlayer
    G->>G: R04 acquireReadyConnection takes this account's turn, then forwardPlayerAction checks the game binding
    G->>N: R05 send packs the request with EncodeRequest and calls game.Cluster.Dispatch via RPCToBoundServer
    N->>H: R06 Dispatch checks the OnlineRPCSession identity, then receive decodes the internal envelope and request
    H->>M: R06 RequestOwner checks the connection and reads its local assignment
    M-->>H: Return the assignment, then receive checks the account, assignment ID, and game node
    H->>H: R07 playerRequest calls modules.Prepare to find the request type, task size, and function to run
    H->>M: R08 PlayerManager.Call looks up the binding and current player entry
    M->>Q: R08 playerEntry.loop.Call queues work on this player's executor
    Q->>M: R08 When its turn comes, checkQueued checks the binding and entry again
    M-->>Q: On success, continue if the player is ready and the task has not been canceled
    Q->>P: R09 Player.RunAction refreshes the read-only configuration, then PlayerComponents.RunAction begins collecting pushes
    P->>I: R09 The registered function gets this player's inventory and calls HandleUseExpItem
    I->>I: R10a UseExpItem reads configuration and CheckConsume checks level and quantity
    I->>R: R10b PrepareAddExp checks the experience cap and returns the proposed experience total
    I->>I: R10c Consume deducts the items and setCount records the changed quantity
    I->>R: R10d ApplyExp sets the new experience
    opt The player gained a level
        R->>P: R10d Register LevelUpNotice through the shared ReplyPushes.PostPush
    end
    I->>I: R10e HandleUseExpItem calls Count for the remaining item quantity
    I->>R: R10e Read Experience and Level
    I-->>P: Return the populated UseExpItemRep
    P-->>Q: R11 ActionResult contains the business Response and this request's Pushes
    Q-->>M: loop.Call returns the execution result
    M-->>H: PlayerManager.Call returns and playerRequest retrieves ActionResult
    H->>H: R11 receive calls EncodeReply to pack Response and Pushes
    H-->>N: Return the internal RPC byte envelope
    N-->>G: send unpacks the Reply envelope with clusterlink.Decode
    G->>G: forwardPlayerAction calls Reply.DecodeInto to populate the forwarder's UseExpItemRep
    G->>W: App.PostPush registers Reply.PostPushes for this response
    G-->>F: ForwardPlayer returns success
    F-->>W: Return the populated UseExpItemRep
    W-->>C: R12 Original request sequence number, response message number, and UseExpItemRep
    opt A level-up notice exists and the original connection is still valid
        W-->>C: The same Agent sends LevelUpNotice next
    end
```

All of R10 runs as sequential method calls within one player's loop. Other players have their own loops. `HandleUseExpItem` and `UseExpItem` belong to the same inventory instance. The diagram shows a successful request. A validation, queue, or RPC error returns early.

The client replaces the affected fields with the current values from the Rep and removes the item if `remaining_count` is zero. Applying those values as deltas would count the change twice. On successful entry, `EnterReq` → `EnterRep.state` carries the complete `PlayerState`, including when reentering the same online role. A client can explicitly request another full sync with `CurrentReq` → `CurrentRep.state`. Ordinary actions do not trigger that call. Errors use the native error channel instead of a success Rep.

Once gateway has decoded a valid game `Enter` reply for this connection, it sends ordinary requests such as item use to the bound game. Before sending, it checks the NATS connection and looks up the original game node in Pitaya's local server list. A single etcd health-probe timeout does not block these requests. The receiving `PlayerManager` checks the connection and assignment ID at enqueue time and checks again before execution. Login, replacement, entry, and exit still use the normal RPC path. After a replacement login, the new connection can use `Enter` to fetch the full state. Until gateway has confirmed `Enter` for this connection, it uses the normal RPC path. An ordinary request can still succeed if game has kept the role online and confirmed the new binding. Attacking a Boss also requires a shared-state ownership lookup.

## Periodic save (S01–S04)

Saving runs independently of the response above.

```mermaid
flowchart TD
    T["S01 onlinePlayerEntry.update<br/>Elapsed real time reaches nextSave"]
    S["S02 PlayerManager.save → storage.Saver.SubmitChanges<br/>Call Module.Snapshot in component order"]
    J{"Did any component return a copy to write?"}
    E["Finish this pass and keep LastSubmitted"]
    D["S03 database.Service.Submit<br/>Combine this account's changes in one task and select a queue with AccountKey"]
    F["Enqueue failed<br/>Return the error and keep the changes"]
    A["On acceptance, the player loop records LastSubmitted<br/>Call OnSaveQueued only on components with changes"]
    Q["S04 persistence.Queue executes the task<br/>storage.writeSnapshots calls each Save.Write in order"]
    DB[("GORM / MySQL")]
    T --> S --> J
    J -->|No| E
    J -->|Yes| D
    D -->|Rejected| F
    D -->|Accepted| A
    D -->|Accepted| Q
    Q --> DB
```

In this example, inventory collects changes by item ID. It batch-deletes items whose quantity reached zero and batch-writes the others. The profile compares current values with the last ones queued and writes changes such as the new experience total. Both copies go into one task. The database worker does not read live components. Once S03 accepts the task, the caller can clear change markers while the DB worker executes. Either may finish first.

A successful reply confirms the in-memory action. Unchanged components return an empty snapshot. If the queue rejects a task, changes remain marked. A database write failure is logged and is not retried automatically. Writes from some modules can succeed while others fail. Exit uses the same save entry point and, even if nothing new changed, waits for the last queued player save to complete or time out.

## Find the code by step number

Paths below are relative to the template root. Framework source is in the sibling framework repository.

| Step | File and entry point | When adding ordinary gameplay |
| --- | --- | --- |
| R01, R12 | `call` in [cmd/client/main.go](../cmd/client/main.go) | Extend the sample client to demonstrate the new call if useful. |
| R02 | `Decode` in the framework's `protocol/pitayawire/decoder.go`, followed by Pitaya decoding and dispatch | Usually unchanged. |
| R03 | `PlayerForwarder` in `common/protocol/generated/`, registered in [gateway/routes.go](../servers/gateway/routes.go) | Edit the protocol source, then regenerate the forwarder. |
| R04, R05, R11 | `ForwardPlayer` and `send` in [connection/player_forward.go](../servers/gateway/internal/connection/player_forward.go) | Usually unchanged. |
| R06 | `Dispatch` and `receive` in [handler/player_session_rpc.go](../servers/game/internal/handler/player_session_rpc.go) | Usually unchanged. |
| R07 | [handler/player_request.go](../servers/game/internal/handler/player_request.go) and [modules/dispatch.go](../servers/game/internal/player/modules/dispatch.go) | Usually unchanged. |
| R08 | [player/call.go](../servers/game/internal/player/call.go), using the framework's execution package | Usually unchanged. |
| R09 | `RunAction` in [player/player.go](../servers/game/internal/player/player.go) → [inventory/action.go](../servers/game/internal/player/modules/inventory/action.go) | Register the request handler in the module that owns it. |
| R10a–R10d | [inventory/use_exp_item.go](../servers/game/internal/player/modules/inventory/use_exp_item.go) and [profile/experience.go](../servers/game/internal/player/modules/profile/experience.go) | Implement the gameplay and its rules here. |
| R10e | The component method in [inventory/action.go](../servers/game/internal/player/modules/inventory/action.go) builds `UseExpItemRep` | Fill only the fields relevant to this action. Do not call `components.Current`. |
| R11, R12 | [Component ActionResult](../servers/game/internal/player/modules/post_push.go), [envelope Encode and Decode](../common/clusterlink/message.go), [EncodeReply and Reply.DecodeInto](../common/clusterlink/payload.go), and [framework replyWriter.ResponseMID](https://github.com/haihhhhh/ht_server_frame/blob/master/protocol/pitayawire/post_push.go) | Call `PostPush` on the component's push collector to send a separate message after a successful reply. |
| S01 | The `update` callback in [player/tick.go](../servers/game/internal/player/tick.go) | Scheduling usually stays unchanged. Configure the interval. |
| S02 | [storage/save.go](../servers/game/internal/player/storage/save.go) → each module's `Snapshot` | Implement the data copy and save method in the owning module. |
| S03 | `Submit` in [database/task.go](../infrastructure/database/task.go) | Usually unchanged. |
| S04 | Framework `persistence.Queue` → `Write` provided by the component's `Snapshot` → GORM | The component owns the fields to save. |

Components are assembled when the player first enters a role. Player requests run only after all components have been restored and passed `AfterLoad`. To add gameplay, see [Player modules](player-modules.en.md). Unsolicited notifications use [targeted pushes](player-messages.en.md). Normal server shutdown and an individual player disconnect share the same [exit task](../servers/game/internal/handler/player_exit.go).
