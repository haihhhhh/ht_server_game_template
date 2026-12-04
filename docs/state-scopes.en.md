# Who owns player and shared state?

[简体中文](state-scopes.md) · **English**

One account can run one active character at a time on game. The player loop owns personal state such as the profile, inventory, and challenge attempts. Each logical zone's world Boss has a separate owner that game calls over internal RPC. Players in the same zone can therefore run on different game nodes and still attack the same Boss.

## Entry, requests, and exit

1. During login, gateway attaches the account to its existing game owner. If none exists, assignment waits for an explicit `Enter`. The candidate game first reserves local capacity, then claims the assignment conditionally. A candidate that loses the race can return the existing owner. A node becoming unreachable does not erase its ownership record.
2. Gateway and account first determine the role to enter. On first entry, `PlayerManager.Enter` creates a player loop. Inside that loop it checks the selected role, loads its data, and restores its components. Incoming requests can run gameplay only after loading completes and while their binding remains valid. Reentering the same online role returns its current state without calling the components' entry callbacks again.
3. Ordinary requests find the online player through game's local binding. Game checks the connection and assignment ID before enqueueing the request and again when execution starts. The handler runs on the player loop. Requests and Tick callbacks for the same player run in order. Entry, replacement, and exit also need to handle node ownership. [Queue admission checks](../servers/game/internal/player/call.go)
4. By default, gameplay Tick runs every second and the loop tries to save every 10 seconds. Scheduling uses real elapsed time and passes the service's business time to components. If a slow request spans multiple ticks, the loop runs one update. The default limit is 64 queued tasks and 1 MiB of estimated queued data per player. A game node allows up to 128 online players by default. [Scheduling](../servers/game/internal/player/tick.go) · [Game configuration](../configs/game.json)
5. Replacing a connection preserves the original loop and in-memory data. On a disconnect or explicit leave, game stops accepting new tasks, waits for the loop to stop, submits remaining changes, and waits for previously submitted saves. A save failure or timeout is logged. Ownership can still be released. A failed conditional delete of the original assignment is retried in the background. [Exit task](../servers/game/internal/handler/player_exit.go)

## Calculations involving more than one component or owner

If an operation fits on one player loop, call the components on that player directly. For example, inventory checks and deducts an item, then calls the profile component to grant experience. No other task for that player can run between these in-memory steps. [Request walkthrough](business-request-flow.en.md)

When an operation also needs shared state, the player loop performs its personal checks first, then sends a targeted call to the shared owner. In the example, world deducts Boss HP in order and game spends a player attempt after receiving the successful reply. Later requests for this player wait during the remote call. The shared service cannot call synchronously back into the same player loop while that loop is waiting for it. If the remote side has deducted HP but its reply is lost, only one side may change. The two periodic saves can also succeed or fail independently. [World Boss example](public-service.en.md)

Additional game nodes can take newly assigned players, and additional world nodes can take newly assigned Bosses. An existing online player and a heavily used Boss each remain on their original node. Before intervening manually in ownership, confirm that the old process has stopped and its outstanding saves cannot write again. [Operations guide](operations.en.md)
