# Replies and pushes to players

[简体中文](player-messages.md) · **English**

## Reply to a request

Return the response type for the request from the player component method. Gateway and game handle the internal RPC encoding. The framework writes the response message number and preserves the original Pitaya request sequence number. After the player uses an experience item successfully, the inventory component builds a reply with the actual remaining quantity and updated character values. [Component method](../servers/game/internal/player/modules/inventory/action.go)

```go
return &pb.UseExpItemRep{
    ItemId:         request.ItemId,
    RemainingCount: inventoryModule.Count(request.ItemId),
    Experience:     inventoryModule.profile.Experience(),
    Level:          inventoryModule.profile.Level(),
}, nil
```

The client uses the values in the reply to update the affected fields. Entering a role and explicitly calling `Player.Current` return the full state. Business errors use Pitaya's error channel. [Requests and replies](protocol-replies.en.md)

## Push to the current player

Inside the owning player's loop, call `onlinePlayer.Push(ctx, notification)` on the `*player.Player`. The message type must be in the protocol catalog. The caller does not need to name a route or build a connection identifier. External management entry points must authorize the request first and reach the player loop through the owner. Do not hold on to a pointer to the online player. [Game push entry point](../servers/game/internal/player/push.go)

```mermaid
sequenceDiagram
    participant P as Player loop on game
    participant M as PlayerManager
    participant N as Pitaya / NATS RPC
    participant G as ConnectionRPC on gateway
    participant C as connection.Manager
    participant S as Pitaya Session
    participant U as Client
    P->>M: 1. Player.Push asks the manager to send
    M->>M: 2. Check the player entry, get its binding, and release the read lock
    M->>N: 3. RPCTo the specific gateway, allowing up to 3 seconds
    N->>G: 4. Connections.Push
    G->>C: 5. Look up the local connection and match the Token
    C-->>G: Match or rejection
    G->>S: 6. PushToConnection checks the identity generation and calls Session.Push
    S->>U: 7. Send through the numeric protocol adapter
    G-->>M: 8. Return the send result over RPC
    M-->>P: Return success or error
```

Gateway checks the RPC identity and target node, then checks the local binding. This step does not wait for the connection lock used to forward ordinary requests. A push started after connection replacement uses the new binding. An in-flight message cannot be recalled. A failed push is neither retried automatically nor redirected. Success does not confirm that the client has read the message. The client can synchronize state with Enter or Current after reconnecting. [Gateway receiver](../servers/gateway/internal/connection/connection_rpc.go)

| Intended recipient or order | What to use |
| --- | --- |
| The connection that sent this request | Return the specific Rep. |
| The same connection should receive the Rep first, then a notification from this operation | Use the component's [`PostPush(message)`](player-modules.en.md#push-after-a-request-reply). For example, an experience item that causes a level-up sends `UseExpItemRep` first, then `LevelUpNotice`. |
| The authenticated connection handling the current gateway request | `App.PushMessage(ctx, message)` |
| The player's current connection as known to game | `Player.Push(ctx, message)` |
| Multiple accounts | Call `App.PushToUsers(ctx, "gateway", uids, message)` with 1–128 distinct Pitaya string UIDs. The caller decides who is authorized to receive the message. The framework checks list length, duplicate UIDs, and the message type. During cross-gateway replacement, an account broadcast may reach two subscriptions. |

Targeted pushes are subject to the RPC concurrency limit and deadline. If the player loop waits for gateway to reply, that player's later tasks must wait. The business code handles send failures.
