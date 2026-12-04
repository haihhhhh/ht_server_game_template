# Requests and replies

[简体中文](protocol-replies.md) · **English**

Pair each request with its reply using `service/rpc` in the companion protocol repository's `game.proto`. Add the messages to the catalog, then run `scripts/Generate-Protocol.bat` or `sh scripts/Generate-Protocol.sh`. Clients generate types and mappings from the same definitions. The network layer matches calls by request sequence number and identifies message types by message ID. A business handler returns its concrete Protobuf reply.

| Method | Request | Successful reply |
| --- | --- | --- |
| Account.Login | LoginReq | LoginRep, containing the internal account ID |
| Account.ListZones | ListZonesReq (empty request) | ListZonesRep, containing all logical zones and this account's roles in each zone. The list is empty where no role exists. |
| Roles.Create | CreateRoleReq | CreateRoleRep, containing the committed role record. Gameplay data is initialized on first entry. |
| Player.Enter | EnterReq | EnterRep, containing the role's complete client-visible state |
| Player.Current | CurrentReq | CurrentRep, containing the explicitly requested complete client-visible state |
| Player.SetPreferences | SetPreferencesReq | SetPreferencesRep, containing the updated settings |
| Player.UseExpItem | UseExpItemReq | UseExpItemRep, containing the item ID, remaining count, experience and level |
| Player.AttackBoss | AttackBossReq | AttackBossRep, containing the Boss's remaining health and the player's remaining attempts |
| Player.Leave | LeaveReq | LeaveRep, containing the final save acknowledgement flag from the exit flow |

A gameplay reply returns the current values relevant to that action. After item use, for example, the client replaces its local quantity with `remaining_count` and removes the item when the value is zero. Game assembles the full `PlayerState` on entry or an explicit `Current` request. Failed requests use the Pitaya error channel. The client reads the error code from the error packet. See the [sample client](../cmd/client/main.go) and [item request flow](business-request-flow.en.md).

Account and role IDs are Protobuf `int64` values. Copy the role ID from the list into `EnterReq.role_id` unchanged. Zero requests automatic role selection. In JavaScript, use the chosen generator's 64-bit representation. A plain Number can lose precision for large IDs. Update both sides when changing message IDs or field types. The connection does not negotiate the version of the application message IDs.

To add an ordinary player method, declare its RPC on the `Player` service, regenerate the gateway forwarder and register the handler on the corresponding player component. A successful reply describes the result of the action. Online state such as experience and items is saved periodically afterward. See [register a component method](player-modules.en.md).
