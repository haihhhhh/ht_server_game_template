# Template development conventions

[简体中文](AGENTS.md) · **English**

The project owns the business code in `common/` and `servers/`. It imports the framework through `go.mod`. When adding gameplay, start with the extension points in the [development guide](docs/development.en.md) and [player modules](docs/player-modules.en.md).

Protocol definitions live in the sibling `ht_server_game_protocol` repository. Table sources live in `ht_server_game_tables`. After changing the sources, run the repository's generation scripts. Git ignores the output directories. Use the [sample client](docs/sample-client.en.md) to exercise changes to login, character selection, ordinary requests or leaving a character.
