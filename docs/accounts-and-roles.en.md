# Accounts, roles, and entering the game

[简体中文](accounts-and-roles.md) · **English**

An account maps a user from a login channel to the game's own `int64` ID. A role is a persistent character record belonging to one account in one logical zone. When the user enters a role, game creates an in-memory `Player` and loads the components that hold the character's profile, inventory, and other gameplay data.

## Login and registration

1. The client sends `Account.Login` with a positive `channel_id` and either a `credential` or a `username`. Gateway forwards the request to `account.Credentials.Authenticate`. Account looks up the channel in its deployment configuration and rejects a missing or unknown channel ID.
2. In one DB queue task, account looks up the account by `(channel_id, subject)`. It returns an existing account directly. On first login it runs the optional `BeforeCreate` registration check, generates an account ID, and writes the record. A unique index covers the channel and user identifier. Account reads the record back using that pair, so two account nodes registering the same user concurrently obtain the same account ID.
3. Only an account with status `normal` can log in. Gateway binds the current connection to the returned account ID and attaches it to the node that owns the online account. If a game node already owns the player, gateway also updates the binding on that node. Login does not create a role. [Online accounts](online-accounts.en.md)

| Fields supplied in addition to the channel ID | How account handles them |
| --- | --- |
| `credential`, optionally with `username` | The channel's verifier exchanges an authorization code or verifies a signature. It returns the stable user identifier confirmed by the platform. If the request supplies a username, the verifier checks it according to that platform's rules. A failed check ends the attempt even when username-only login is enabled. |
| `username` only | The deployment must explicitly set `allow_test_login: true`. Entering an existing identifier logs in to that channel's account. A new identifier follows the usual registration path. |

### Configure login channels

The client, the account service's JSON configuration, and the accounts table all use the same numeric `channel_id`. A channel's `verifier` names a verification function that the project registers when account starts. The template includes this configuration for username-only login.

```json
{
  "allow_test_login": true,
  "channels": [{ "channel_id": 1 }]
}
```

For example, import an account with `channel_id=1002` and `subject=alice` into a test environment, configure channel 1002, and enable username-only login. A client can then enter that account with `channel_id=1002` and `username=alice`. Using another channel ID with the same username looks up a separate account in that channel.

Disable `allow_test_login` in production. Omitting the field also disables it. The template starts with an empty `channelVerifiers` registry. Register the platform verification function at the account startup entry point, then put its name in the channel's `verifier` field. The function exchanges credentials for a platform identity or verifies a signature using secrets supplied by the deployment. Editing the JSON alone does not connect a platform. A channel ID is a positive `uint32`. A stable user identifier can contain up to 191 UTF-8 bytes and a login credential up to 4 KiB. [Account startup](../servers/account/server.go) · [Account lookup and creation](../servers/account/internal/account/repository.go)

The `BeforeCreate` callback runs inside a DB task and may run concurrently for different calls. Use it only for admission checks. Put rewards, external service calls, and other database tasks in the relevant business operation.

## List zones, select a role, and create a role

| Client operation | Handled by | Result |
| --- | --- | --- |
| `Account.ListZones` | account | Returns each configured zone's ID, name, availability, and role summaries for the current account. A zone without roles still appears with an empty list. |
| `Roles.Create` | account | Creates a role record in an open zone. It appears in the list on success. This does not reserve a game node or grant starter items. If the call times out, refresh the list to check the result. |
| `Player.Enter` | gateway coordinates account and game | Confirms the zone and role. On first entry, game writes the initial gameplay data, loads the player, and returns their full state. |

Suppose there is a character named Qinghe in zone 1 and none in zone 2. An empty `ListZonesReq{}` returns Qinghe under zone 1 and an empty list under zone 2. Refreshing this list never creates a character. To enter zone 2 directly, send `Enter` with its zone ID and leave `role_id` at 0. Account creates the first role if none exists. If there is exactly one role and it is active, account selects it. Multiple roles produce `GAME-CHOOSE-ROLE` so the client can prompt the user. A single disabled role cannot enter. When a player logs in through another gateway and already has a role online in the requested zone, that role takes precedence even if the zone has other roles. Leave the current role before switching roles or zones.

Games with an explicit character creation screen can send `Roles.Create` first and pass the returned role ID to `Enter`. A missing, disabled, or incorrectly owned role produces `GAME-ROLE-FORBIDDEN`. Closed zones remain visible but do not allow creation or entry. [Account commands and role admission](../servers/account/internal/handler/session_command.go) · [Zone configuration](../configs/account.json)

Even if a returning client omits `role_id`, game uses the actual ID of the online role to recheck its account and role status before resuming it. If the role has since been disabled, `Enter` returns `GAME-ROLE-FORBIDDEN`. Gameplay components such as inventory continue to use their existing in-memory state. [Resuming an online role](../servers/game/internal/player/player_manager.go)

Account creates the record in a transaction on its local DB queue. It first locks the account row and checks the account status, then checks the number of roles in the zone. Explicit creation and automatic first-role creation share the same limit. The default is one role per account per zone. `roles_per_zone` accepts 1–100 and disabled roles count toward the limit. Display names may be empty and otherwise have a 64-byte limit. When multiple roles are allowed, repeating an explicit creation request manually may create another role.

New role records are marked for first-entry initialization. On first entry, game locks that role and, in one database transaction, checks the marker, writes the profile, grants three challenge attempts and five starter experience items, and clears the marker. A failed step rolls back the transaction so entering the same role can retry. If the transaction committed but its reply was lost, a retry loads the existing data. Modules that start empty can write their first record when data appears. Returning roles do not receive starter items again, even if their inventory is empty. [Gameplay initialization](../servers/game/internal/player/storage/initialize.go)
