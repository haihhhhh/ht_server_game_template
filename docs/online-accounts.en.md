# Online accounts

[简体中文](online-accounts.md) · **English**

Any account node can authenticate credentials. Once verification succeeds, gateway finds the node that owns the account and calls it directly to update the connection. The owner keeps the account data in memory and runs a separate loop for each online account. Returning to character selection releases the player object on game and keeps the account online on account.

## First attachment and replacing a connection

```mermaid
sequenceDiagram
    participant G as gateway
    participant E as etcd
    participant A as Candidate or owning account node
    participant D as Local DB queue on account
    G->>E: Look up the account in account-owners
    G->>A: Accounts.Attach with connection identity and assignment ID
    alt First claim
        A->>A: Reserve local capacity for this account
        A->>E: Register this node if the account is still unassigned
    else Resume an existing assignment
        A->>E: Check the owner node and assignment ID
    end
    opt First load on this node
        A->>D: Query the account record and wait outside the account loop
        D-->>A: Return the query result
    end
    A->>A: Check status and update the binding in the account loop
    A-->>G: Return assignment and current binding, plus the previous binding if replaced
```

If several nodes compete on first assignment, only the node that claims the account loads it. If the candidate reports that another node owns it, gateway forwards the attachment to that owner at most once. An unknown ownership or RPC outcome returns an error. Replacing the connection keeps the loaded account data. The same account ID can point to account2 under `account-owners` and game3 under `game-owners`. A user who has logged in without entering a character may have only the first record. [Gateway attachment](../servers/gateway/internal/connection/backend_binding.go) · [Account manager](../servers/account/internal/account/account_manager.go)

## List and create roles

Once bound, the client calls `Account.ListZones` to fetch all zones and existing roles at once. This request shares the account's loop with connection replacement, admission checks, explicit role creation, and finding or creating a role on first entry. When a request reaches the front, it checks the connection and account status, then performs the query or creation. It waits inside the loop if it needs a DB result. A single-zone role query is an internal account command. There is no separate client endpoint for it. Later operations on the same account wait, while other accounts run their own loops. They share the DB queues and connection pool. [Account command handler](../servers/account/internal/handler/session_command.go)

For example, if the old connection starts creating a role first, a replacement waits until creation finishes. If the replacement binds first, the pending creation request from the old connection is rejected before it reaches the database.

## Modify, save, and release

- An authorized service entry point calls `AccountManager.Call(ctx, accountID, bytes, fn)` to run an operation on the online account's loop. Inside the callback, `Account.Data()` returns a copy and `SetStatus` changes the status. This entry point handles only accounts online on the current node. The caller authenticates the request and locates the owner. A direct database edit can be overwritten by in-memory data. [Online account object](../servers/account/internal/account/online_account.go)
- At each save interval, account submits a copy of a changed `status` to the DB queue and updates its last-submitted value once the queue accepts the task. Database execution failures are logged. Tasks are not replayed automatically.
- When account receives a disconnect notification, it waits for any attachment or replacement already in progress on that account. It then checks the original assignment and current connection. This work takes no slot in the ordinary request queue and continues if gateway times out. A notification for an old connection is ignored. When the current connection closes, the account stops accepting new work. Background cleanup waits for queued commands, then submits remaining changes. Even without new changes, it waits up to five seconds for the last submitted save. If the loop panics, cleanup skips collecting a final set of changes but still waits for work already submitted.
- A failed save or wait timeout is logged. Account then attempts to delete the original assignment only if it still matches. A communication failure leaves the local entry in its closing state. The node retries deletion of that assignment every three seconds and rejects reattachment during this time. It removes the local entry after confirming deletion or learning that the assignment no longer matches. Background cleanup ends if the process terminates. An unreachable node's ownership records are not released automatically. [Shutdown and release](../servers/account/internal/account/release.go)
