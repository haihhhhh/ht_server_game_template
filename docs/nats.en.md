# Configure NATS and cluster addresses

[简体中文](nats.md) · **English**

Gateway, account, game and world communicate through NATS. The four service users in one environment share a NATS account (a messaging namespace), so they can call one another. The game services manage player accounts, roles and current connections. Every NATS credential in the environment grants access to its message namespace. Supply and protect each service's password separately.

## Start NATS locally

1. In the terminal that will start NATS, set `HT_NATS_GATEWAY_PASSWORD`, `HT_NATS_ACCOUNT_PASSWORD`, `HT_NATS_GAME_PASSWORD` and `HT_NATS_WORLD_PASSWORD` to supply the passwords for the four users.
2. From the template root, run `nats-server -c ops/nats/server.conf`. The [configuration file](../ops/nats/server.conf) listens on `127.0.0.1:14222` and places all four users in the `GAME_DEV` account.
3. Before starting a game service, set `HT_NATS_USER` and `HT_NATS_PASSWORD` in that process's environment. For example, game uses the username `game` and the password assigned to game above. The template encodes both values into the Pitaya RPC client and server connection settings. Keep passwords out of JSON and logs.

Alternatively, set `HT_NATS_PASSWORD_FILE` for a service to the path of a single-line UTF-8 password file. The file takes precedence when specified. Relative paths resolve from the process's startup working directory. Restart the service to apply a password change.

## Multiple addresses and multiple hosts

`nats` or `HT_NATS` accepts up to 16 comma-separated `nats://IP:port` or `tls://IP:port` addresses. Usernames, passwords, paths and query parameters in the URL are rejected. For `tls://` the NATS client uses system trust certificates, and the certificate must be valid for the configured IP.

The gateway's `address` controls where clients connect. It defaults to `127.0.0.1:3250`. For clients on the same LAN, set it to the gateway machine's LAN IP and port. Set `nats` and `etcd` separately to their loopback or private IPs. When a dependency runs on another machine, use the private address on which it listens. etcd uses `http://IP:port`. Both services require IP literals for the host.

Multiple NATS addresses give clients a choice of nodes to connect to. To deploy a NATS cluster, configure routes between nodes, authentication and consistent account information separately. Give each environment its own messaging namespace. The etcd `prefix` separates discovery and corresponding application keys. It does not isolate NATS traffic.
