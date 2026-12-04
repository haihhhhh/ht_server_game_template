# Use the sample client from login to logout

[简体中文](sample-client.md) · **English**

The local example accepts a username on channel 1. Run the following from the template root to view the zones and existing roles for `alice`. Change the name to `bob` to inspect another test account. The gateway defaults to `ws://127.0.0.1:3250/` and the logical zone to `default`. See [run from source](getting-started.en.md).

```powershell
go run ./cmd/client -channel-id 1 -username alice -directory-only
```

The table uses Windows commands. On Linux replace `bin\client.exe` with `./bin/client`.

| Scenario | Command | What the client does |
| --- | --- | --- |
| View the directory | `bin\client.exe -channel-id 1 -username alice -directory-only` | Logs in, queries all zones and this account's roles in each zone in one request, then closes the connection. |
| Enter and leave | `bin\client.exe -channel-id 1 -username alice` | Logs in, fetches the directory, enters a role, changes its preference to `sample-setting`, sends Leave and prints the save acknowledgement. Entering a zone with no role can create one automatically. |
| Use an experience item | `bin\client.exe -channel-id 1 -username alice -use-exp-item 1` | After entry, consumes one starter experience item and prints the remaining count, experience and level. Repeated runs continue to consume the role's existing items. |
| Challenge a Boss | `bin\client.exe -channel-id 1 -username alice -boss` | Requires world to be online. After entry, attacks once and prints remaining Boss health and remaining player attempts. |

Use `-url` to select another gateway and `-zone` to select a zone, for example `bin\client.exe -channel-id 1 -username alice -url ws://127.0.0.1:3251/ -zone default -directory-only`. The same username on the same channel maps to the existing account. Combining `-boss` and `-use-exp-item` makes the client attack first and use the item second.

To test a platform channel, set `HT_LOGIN_CREDENTIAL` in the client process environment to the platform credential or authorization code. Pass `-channel-id` for a channel with a configured verifier and include `-username` if that channel requires it. For internal username login, leave the environment variable empty. The client sends the numeric channel ID and the user identifier within that channel. See [account login methods](accounts-and-roles.en.md).

The client matches replies to requests using the request sequence number. If a push arrives first, the client prints the message type and continues waiting for the reply. On a business error it prints the error code returned by the server and exits. After Leave returns to role selection, the sample closes the WebSocket. This disconnect triggers account logout. See the [client source](../cmd/client/main.go).
