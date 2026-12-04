# A shared service in practice: the world Boss

[简体中文](public-service.md) · **English**

The player loop on game updates a character's remaining challenge attempts. A separate Boss loop on world updates the HP shared by all attackers. The client calls `Player.AttackBoss` through gateway. Game and world each save their part periodically.

## Request and save flow

```mermaid
sequenceDiagram
 participant C as Client
 participant W as Gateway
 participant G as Player loop on the owning game
 participant P as World service
 participant B as Loop for this Boss
 participant E as Shared ownership registry in etcd
 participant D as MySQL
 C->>W: Player.AttackBoss without damage or node parameters
 W->>G: Forward to the bound game over Pitaya NATS RPC
 G->>G: Check that the role has entered and has attempts left
 G->>E: Look up the Boss node and assignment ID
 opt No Boss owner yet
 G->>G: Choose a candidate world node
 G->>P: Boss.Claim prepares the Boss without dealing damage
 P->>P: Reserve local capacity for the scope
 P->>E: Register this node if the scope is still unassigned
 alt This candidate claims the scope
 P->>D: Load the Boss through world's DB queue
 D-->>P: Return saved data or no record
 Note over P: With no record, start at 1000 HP without writing to the DB yet
 P-->>G: Return this node's assignment once ready
 else Another world node has already claimed it
 P->>P: Release the unused reservation
 P-->>G: Return the existing owner without loading or dealing damage
 end
 end
 G->>P: Boss.Attack with Boss scope, assignment ID, and damage
 Note over G,P: The first candidate and the actual owner can be different world nodes
 P->>P: Find the local Boss by scope, wait for loading, then check the assignment ID
 P->>B: Enqueue the attack
 B->>B: Recheck the assignment ID before deducting HP and mark the change for saving
 B-->>P: Remaining HP
 P-->>G: Remaining HP
 G->>G: Spend one challenge attempt and mark the change
 G-->>W: Remaining HP and attempts
 W-->>C: AttackBossRep
 Note over G,P: Reply after the in-memory update without waiting for the database
 G->>D: Periodically save personal attempts via game's DB queue
 B->>D: Periodically save Boss HP via world's DB queue
```

## Attack from the client

1. Follow [Getting started](getting-started.en.md) to prepare the infrastructure, username-only login for the test environment, and configuration tables. Generate and build the project, then start `account`, `game`, and `gateway`. Each service uses its own NATS credentials.
2. From the template root, run `scripts\Start.bat world configs\world.local.json` on Windows or `sh scripts/Start.sh world configs/world.local.json` on Linux. World reads the database configuration prepared above. Start account and game with their respective local configurations as well. Gateway can use its default configuration.
3. In a client terminal, run `go run ./cmd/client -channel-id 1 -username alice -zone default -boss`. The client logs in, lists zones and roles, enters a role, updates its preferences, attacks once, and leaves. If the Boss started at 1000 HP and a new role started with three attempts, the first successful attack leaves 990 HP and two attempts. Existing roles and Bosses use their current values.

## Who owns and saves each value

- Each logical zone has one Boss. Its scope key is `boss:` followed by the Base64URL-encoded zone name. Game looks up ownership before attacking. With no owner, it selects a candidate world node and sends only `Boss.Claim`. The candidate reserves capacity before it registers. Only the node that claims the scope loads its data. Game sends one `Boss.Attack` to the actual owner. [Personal attempts and RPC](../servers/game/internal/player/modules/challenge/world_boss.go) · [World ownership and loading](../servers/world/internal/boss/ownership.go)
- World waits for the Boss to be ready and checks the assignment ID before enqueueing and again before deducting HP. The client cannot supply a damage value. The sample rule on game deals 10 damage. An already defeated Boss rejects the attack. After a successful reply, game spends one personal attempt. Both services mark their own changes. [Boss request handler](../servers/world/internal/boss/boss_rpc.go)
- Game and world each try to save every 10 seconds by default. World allows up to 128 scopes by default. Each scope can queue 64 tasks with an estimated total size limit of 1 MiB. A player's disconnect does not release the shared Boss. Adding a world node provides capacity for new scopes. The same Boss still takes damage in order on its original loop. [World configuration](../configs/world.json)
- During normal shutdown, world first waits for all Boss loops to stop. If that times out, it returns an error and does not read memory that might still be changing. Once the loops stop, it submits each Boss's remaining changes and waits for that Boss's last submitted save. Only scopes that finish successfully release their assignments. Errors identify the scopes that failed cleanup or saving. Confirm the old process and its writes have stopped before handling those scopes manually. [Shutdown implementation](../servers/world/internal/boss/boss_service.go)

## What an RPC timeout means

World may have deducted HP even though game never received the reply. Game then does not spend a personal attempt. The two database saves can also succeed or fail independently. The example does not resend or compensate for an attack automatically. While the player loop waits for this RPC, the player's later work queues behind it. A shared service must not call synchronously back into the same player loop that is waiting for it. This example has no daily reset, Boss respawn, or reward distribution.
