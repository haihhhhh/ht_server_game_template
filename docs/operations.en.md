# Build, shut down and recover

[简体中文](operations.md) · **English**

## Prepare a release

1. Pin source revisions for the template, framework, protocol and tables, as well as build tool versions. Follow [run from source](getting-started.en.md) to generate the protocol, generate the tables and run `Build`, in that order. If any step fails, discard the artifacts from that run.
2. Deploy the appropriate `bin` executables, each process's JSON configuration and the complete `tables/exported` directory for game. Supply access to the backing services and each process's credentials. The generated protocol and table Go code is compiled into the programs. A runtime host only needs the exported runtime data and configuration alongside its executables. Retain source revisions and file digests for each release.
3. Set `mysql_dsn`, including the database name, in each of the account, game and world configuration files. Grant application read/write access and the DDL permissions needed for migrations. When services connect to the same database they serialize GORM AutoMigrate with a named lock. Before rolling back a binary, check compatibility with the schema, message IDs and table package. See [MySQL connection settings](service-config.en.md#mysql-connection-settings).
4. Generate the companion client's mappings from the same protocol source. The template does not send application protocol mappings during the handshake or check the client's protocol version. Supply NATS users, MySQL credentials and diagnostic tokens at deployment.

### Build an offline gateway image with GitHub Actions

The [Build gateway workflow](../.github/workflows/build-gateway.yml) runs only when triggered manually. It does not log in to a deployment machine or push images to a registry. It needs no server address, SSH private key or application password.

1. Choose the version. The workflow uses the `master` commit selected for this run. Its matching framework, protocol and table revisions are recorded in [source-revisions.json](../ops/ci/source-revisions.json). Update this list when updating dependencies. By default, the workflow downloads the source from the three corresponding public repositories.
2. Once the workflow is on GitHub's default branch, open **Actions → Build gateway → Run workflow** and select `master` and `release`. The runner prepares the pinned tools, generates protocols and tables, compiles all five entry points and runs `go vet`. It packages only gateway as a Linux/amd64 image.
3. After success, open **that run's page** and download `gateway-linux-amd64-<run-number>-<attempt-number>` under Artifacts. Unzip the outer ZIP file. Inside, `gateway.tar` is the importable image archive, `release.json` records versions and image/artifact digests, and `SHA256SUMS` verifies the delivered files. The workflow retains artifacts for 14 days by default. Keep an external copy of releases you need for longer.
4. Transfer all three files to the test machine. Run `sha256sum -c SHA256SUMS` in the receiving directory before importing `gateway.tar`. The tag looks like `ht-gateway:run-123-1`. Rerunning the same build gets a different attempt number. The image contains only the gateway program. Mount a readable gateway JSON file at `/etc/ht/gateway.json` and supply NATS credentials in the runtime environment. For offline use, deploy the imported tag and set its pull policy to `Never`.

To check that failed builds stop delivery, trigger separate runs from the same workflow with `fail-protocol` and `fail-build`. The first introduces a protocol syntax error in the temporary source checkout. The second introduces a gateway compilation error. The relevant generation or compilation step should fail, packaging and upload should be skipped, and **the run should have no release artifact to download**. A failure at an unrelated step such as tool download does not verify the selected failure. An artifact from another run cannot stand in for it.

## Normal shutdown and upgrades

Before release or rollback, check that the services' protocols, table package and database schema work together. The client fetches zones and roles in one `Account.ListZones` call. When the first entry creates a role, account creates the role record and game initializes its gameplay data. If an update changes these interfaces or formats, switch affected clients and services in the same maintenance window.

First stop accepting new users at the deployment entry point. Keep account, game, world, NATS and etcd running and enter `stop` in the gateway console. Gateway stops accepting new logins and player requests and sends existing connections through its four disconnect queues. It notifies each backend that has a binding. An account-only connection notifies account. If game has been associated, game also receives a notification even if the player has not entered a role. Notifications already queued for naturally disconnected clients drain with these tasks. All four queues share one deadline of up to four seconds. Gateway then closes its transport. Stop the application services next and the backing services last.

Each service has a single ten-second normal shutdown deadline, including the gateway's disconnect wait. Shutdown returns an error if a disconnect task cannot be enqueued, a backend does not acknowledge it, or work remains at the deadline. Check the connection ID and backend logs against the ownership records. Use the console `stop` command for normal maintenance. Pitaya itself handles Ctrl+C and SIGTERM and may start stopping at the same time as the template. Those signals do not guarantee that the notifications go out before NATS closes. A missing discovery entry only tells you that discovery no longer lists the node. Check save results and ID generator claims separately. The template does not proactively migrate online players.

### Check compatibility with older versions

Older versions may keep game ownership in `accounts/`. Mixing these with versions that use `game-owners/` lets two game processes claim the same account because they check different etcd paths. To upgrade an existing environment, drain players as described above and stop every old gateway and game process. Verify that neither `accounts/` nor `game-owners/` under the same `/ht-game/<prefix>/` contains leftover ownership records. Then start the new gateway and game processes together. If old records remain, check the owner and save result individually using the next section. A rollback likewise requires draining players, checking both directories and switching the whole group. A fresh environment uses `game-owners`.

When upgrading from a version in which game created roles, move `roles_per_zone` from the game configuration to account and update the matching protocol. For a new environment, follow [accounts, roles and entry](accounts-and-roles.en.md).

The new role column `needs_game_init` defaults to false for existing rows. Account explicitly sets it to true for newly created role records. Before rolling back to older services, stop admitting new requests and verify that no roles await initialization. The read-only query `SELECT COUNT(*) FROM roles WHERE needs_game_init = TRUE` returns their count. If it is greater than zero, use the new game version to complete first-entry initialization for those roles, or remain on the new version. Simply changing the flag to false would omit starter gameplay data. Old game binaries cannot initialize these new records correctly. Restore the matching configuration and protocol artifacts as part of rollback.

## Recover manually after a failure

1. Pause new requests for the affected scope. Retain the service type, original `server_id`, allocation ID and corresponding logs. Confirm that the old process is stopped, cannot restart automatically, and has no outstanding database writes. A timeout alone does not establish any of these.
2. Check the last saved MySQL records for the affected account, role or Boss. Periodic saves can lose changes that have not reached the database. Account or player exit logs may report save failures.
3. Find **the exact record for this scope** in etcd. Under `/ht-game/<prefix>/`, `account-owners` points to account nodes, `game-owners` to game nodes and `bosses` to shared-service nodes. The keys encode the scope with unpadded URL-safe Base64. Compare the record's `scope`, `server_id` and `allocation_id`, and record its current revision.
4. Once you have confirmed that neither the old process nor its old writes can resume, use an etcd transaction to compare the record revision and remove only the matching ownership entry. If the record changed, check again to avoid deleting a new assignment. After you restore traffic, new requests can obtain a new assignment and load persisted state. For an ID generator node claim, follow the [separate recovery procedure](service-config.en.md#id-generator-node-id_node).

Keep the affected scope isolated if you cannot rule out further writes from the old node. An ownership record cannot stop a write already sent to the database. If restoring from backup, restore to a separate database first. Check migration versions and critical data before deciding what traffic or data to switch.

## Adjust the business clock

All services should use the same environment's etcd and `prefix`, and their machine clocks should stay synchronized. Enter these commands in any service's local console.

| Command | Effect |
| --- | --- |
| `clock` | Shows system time, business time and the current offset for this machine. |
| `clock offset 24h`, `clock offset -30m` | Sets the offset to the supplied duration. Repeating it does not accumulate the offset. |
| `clock set 2030-01-01T08:00:00+08:00` | Computes the offset against the issuing machine's system clock. The target must include a timezone. |
| `clock reset` | Resets the offset to zero. |

The offset is stored at `/ht-game/<prefix>/clock/offset`. The issuing process applies it after a successful write. Other processes watch for changes. At startup each process reads the latest value. A temporarily disconnected process uses its last known offset. Run `clock reset` when finished with diagnostics.

Role business dates follow the offset. Player ticks, save intervals and durations online use actual elapsed time. Moving the business clock backward does not delay the next tick. RPC timeouts, heartbeats, log timestamps and Snowflake IDs use independent time bases. To prevent duplicate daily rewards, have the project record claims by business date.
