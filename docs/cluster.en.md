# Login, role selection, and game nodes

[简体中文](cluster.md) · **English**

Clients connect only to gateway. Gateway calls account and game over Pitaya/NATS RPC. Account configuration defines the logical zones available to characters. Clients do not select a backend process or port.

```mermaid
sequenceDiagram
    participant C as Client
    participant G as gateway
    participant A as account
    participant E as etcd
    participant P as game
    C->>G: Account.Login
    G->>A: Verify credentials and obtain account ID
    G->>G: Reserve disconnect capacity and run Pitaya Bind
    G->>E: Look up account ID in account-owners
    Note over G: Without an owner, select a discovered account node as a candidate
    G->>A: Attach the account and this connection
    A->>E: On first attachment, reserve capacity before claiming ownership
    A-->>G: Confirm binding and login order
    G->>E: Look up account ID in game-owners
    opt The account already has a game owner
        G->>P: Switch the binding to this connection
        P-->>G: Confirm binding
    end
    G->>A: Recheck this connection
    G->>G: Handle the old connection and enable business requests
    G-->>C: LoginRep
    C->>G: ListZones to retrieve zones and the account's roles
    G->>A: Query roles once for the account and group them by configured zone
    A-->>G: Return the list grouped by zone
    G-->>C: ListZonesRep
    opt User explicitly selects Create role
        C->>G: Roles.Create
        G->>A: Check the binding and create the role record
        A-->>G: RoleInfo for the new role
        G-->>C: CreateRoleRep
    end
    C->>G: Enter with a zone and optional role ID
    alt No role ID and this connection has no game binding
        G->>A: Select a role in the zone or create its first role if empty
        A-->>G: Role ID to enter
    else A role was specified or this connection already has a game binding
        G->>A: Check zone admission and, if supplied, role ownership and status
    end
    G->>E: Look up account ID in game-owners
    Note over G: Without an owner, select a discovered game node as a candidate
    opt This connection has not confirmed this game assignment
        G->>P: Attach the current connection
        P->>E: Reserve capacity and claim a first assignment, or check the existing assignment
        P-->>G: Confirm binding
    end
    G->>P: Enter the role, initializing and loading as needed
    opt No role ID and game confirms there is no role online
        P-->>G: Role selection required
        G->>A: Select a role in the zone or create the first role if empty
        A-->>G: Role ID to enter
        G->>P: Enter with the role ID
    end
    P-->>G: Loading complete, return current character state
    G-->>C: EnterRep
```

## Role selection and ownership

The zone selection screen can fetch all zones and the user's roles with one `Account.ListZones` request. When the user selects Create, gateway calls the account node that owns the account. It returns once the transaction commits the role record. No game node is selected at this point. After a timeout, refresh the role list to check the result. Entering an empty zone directly also creates a record on account before game initializes it. If first entry fails on game, the same existing role can enter again. See [Accounts, roles, and entering the game](accounts-and-roles.en.md).

On first assignment, the caller selects a candidate. The receiving node tries to claim ownership only if it has capacity. If another node claimed it first and the candidate explicitly reports that it did not perform the binding, gateway can make at most one more targeted call to the owner. Existing assignments stay on their original nodes. A new game node participates in future first assignments. A temporarily unreachable owner does not trigger automatic reassignment.

A client can return to role selection when it receives `LeaveRep`. Its `save_confirmed` field indicates whether the final save was confirmed. The account remains online until the connection closes. On an explicit `Enter`, gateway rechecks the last assignment if it has one. If the assignment was released, it selects a node again. If ownership changed, it returns `GAME-RELOGIN-REQUIRED`. A lookup failure leaves the record intact. After gateway receives a valid Enter reply on the current connection, ordinary requests use the original game node and local binding without probing etcd on each request. A replacement connection that has bound to game can sometimes send ordinary requests via the normal RPC path before explicit entry if the role is still online. Clients should send Enter first to obtain the full state. [Item request flow](business-request-flow.en.md)

On a repeated `Enter`, if account rejects the role selection or gateway cannot look up game ownership, ordinary requests for the existing role can still use the original binding. `Enter` and `Leave` always use normal RPC. If the original binding has not changed and gateway confirms the RPC was never sent, later ordinary requests can still skip the etcd probe. Gateway clears the entry marker if the assignment was released or changed, or if the RPC was sent and its outcome is unknown. A successful `Enter` restores this forwarding mode.

## A second login to the same account

Two connections for the same account on one gateway share one account entry. Once credentials are verified and capacity is reserved, Pitaya Bind handles the old connection on that gateway. As account and game each confirm the new binding, gateway transfers responsibility for notifying that backend of a disconnect. When the connections are on different gateways, the new gateway finishes backend replacement and the final login check, then uses the old binding to ask the old gateway to close that specific connection. Backend replacement preserves the online character. After reconnecting, the client can request `Enter` to get its current state.

After confirmation of the new binding, notifications to close the old connection can use up to 500 milliseconds and at most half the remaining login time. If account and game remember different old connections, their two notifications share that budget. If the old gateway does not reply, the new gateway logs a warning and continues the login.

Suppose account confirmed the new connection but game still uses the old one. If the new connection now closes, gateway sends disconnect notifications using the respective identities recorded for those backends. If a replacement request was sent and its reply is unknown, gateway keeps the pending target so the backend can check the actual connection. A failure to establish the login bindings can close the new connection. The user must then log in again.

## Run a second gateway locally

Copy `configs/gateway.json` to `configs/gateway-2.local.json` and change `address` to `127.0.0.1:3251`. Keep the same environment prefix and cluster connection settings. Give the instance its own log file and diagnostics port if using them. In another terminal with the gateway credentials available, run:

```bat
scripts\Start.bat gateway configs\gateway-2.local.json
```

The sample client can connect to the second gateway with `-url ws://127.0.0.1:3251/`. It normally exits after a finite number of requests. Keep the first client connection online to observe a replacement login.
