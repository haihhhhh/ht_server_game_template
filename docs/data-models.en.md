# Data types, configuration tables, and hot reload

[简体中文](data-models.md) · **English**

Using an experience item involves four kinds of data. Each has its own home in the code.

| Data type | What it holds | Where to edit it |
| --- | --- | --- |
| Configuration tables | Experience per item, minimum level to use it, and experience thresholds for each level | Maintain the source tables in the separate tables repository. The template's `common/gamedata` loads them and exposes queries. |
| Database models | How many items a role has left and how much experience it has earned | Register GORM models in [database.Models](../common/model/database/models.go). Game loads and saves them through the DB service. |
| Protocol messages | Which item to use, how many, and the values affected by this operation | Define them in the separate protocol repository and generate the Go types into `common/protocol/generated`. |
| Online objects | The live character's inventory and experience and the methods that validate, deduct, and grant them | Implement these in the inventory and profile components under `servers/game/internal/player/modules`. |

At startup, AutoMigrate uses the database model list to create tables and apply compatible schema changes. When adding a saved player field, also update loading, component restoration, saving changes, and new-role initialization. [Player modules](player-modules.en.md)

## Add or extend a configuration table

1. Update the data and Luban definitions in the sibling `ht_server_game_tables` repository. From the template root, run `scripts/Generate-Tables.bat` on Windows or `sh scripts/Generate-Tables.sh` on Linux. This produces Go types in `common/gamedata/generated` and JSON data with `manifest.json` in `tables/exported`. The generated directories stay out of Git.
2. Register the JSON files the server needs in `RequiredFiles` in [gamedata.New](../common/gamedata/load.go). This reads the manifest and creates the tables module. When the module starts or reloads, the framework checks the file digests and compatibility versions, then calls Luban's generated `NewTables` to load the original tables. The template requires `tbtext.json`, `tbitem.json`, and `tblevel.json`.
3. If the table only needs lookup by ID, follow [item.go](../common/gamedata/item.go) and return the values gameplay needs. For a derived lookup, see [level.go](../common/gamedata/level.go). It builds a level index at load time. At runtime `LevelForExp` looks up the level for a given amount of experience.
4. Add cross-table checks to [ValidateGameplay](../common/gamedata/gameplay.go). The current checks require the starter item to exist, levels to start at 1 and increase without gaps, the first experience threshold to be 0, and later thresholds to increase. They also validate item experience and required levels. Gameplay only sees a version after the entire set passes.

## Publish and read a new version

At the running game console, enter `reload-tables <bundle-directory>`. The directory must contain a matching manifest and the complete set of exported files. The current compatibility identifiers are `gameplay-v2` and `gameplay-reader-v2`. If loading, index construction, or validation fails, the previous snapshot stays active. Reload each game process separately. [Reload entry point](../infrastructure/runtime/console.go)

```mermaid
flowchart LR
    A[Load original tables] --> B[Build level index and validate]
    B -->|Success| C[Replace the entire configuration snapshot]
    D[Player loop starts handling a request] --> E[Player.RunAction reads the current snapshot once]
    C -. Published version .-> E
    E --> F[Inventory checks item count and required level]
    F --> G[Profile uses the same version to check the experience cap]
    G --> H[Inventory deducts items and profile updates experience and level]
    H --> I[Return updated item quantity, experience, and level]
```

Inventory and profile both retain the same `PlayerComponents.Config` address when restored. `RefreshConfig` replaces the read-only view. The loaded tables and level index are shared within the process, without copying all tables for each player. A reload during a request cannot mix two versions in that request. Changing a table does not automatically rewrite online experience or grant rewards. [Component configuration](../servers/game/internal/player/modules/load.go) · [Business request entry point](../servers/game/internal/player/player.go)
