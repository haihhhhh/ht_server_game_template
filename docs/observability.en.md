# Logging and diagnostics

[简体中文](observability.md) · **English**

Before reading configuration, all four services write JSON logs to standard error with `instance` set to `starting`. After that, application `slog` and Pitaya share the process's configured log output. Each entry includes `service` and `instance`. A successful startup also logs the Pitaya `server_id` for that run. All four example service JSON files specify the `custom` format and `info` level. Omitting log configuration selects the built-in JSON format. Both default to console output with file logging disabled.

The framework and template use plain English in the runtime `msg` field. Use stable text for each event and put variable values such as the instance, address and request ID in separate fields for filtering and search. Third-party messages keep their original text. Existing redaction applies to sensitive values. Source code comments explain business behavior in Simplified Chinese.

## Configure service logs

Edit `log` in the service's configuration and restart that service. When started from the template root, gateway reads [configs/gateway.json](../configs/gateway.json) by default. If you passed `-config`, edit the specified file. This example also enables file output. Relative paths resolve from the working directory. Give each process its own log file.

```json
{
  "log": {
    "level": "info",
    "format": "json",
    "console": true,
    "source": false,
    "file": "logs/game-1.log",
    "max_mb": 20,
    "backups": 3
  }
}
```

`log.format` accepts `json`, `custom` and `text`. The custom format puts the timestamp, level, message and fields on one line. When `log.source` is `true`, it includes the file name and line number before the message.

```text
[2026-11-24 10:30:15.042] [INFO] Service started {service : gateway} {instance : gw-1} {component : runtime} {server_id : 94779a98-af61-41b7-941d-ba60dc571d14} {address : 127.0.0.1:3250}
```

`log.level` selects the minimum level. In ascending order, common values are `debug`, `info`, `warn` and `error`. The default is `info`. `HT_LOG_LEVEL` at process startup overrides the file for both application and Pitaya logs.

The startup command hint is an Info event with `component=console`. An unknown command produces a Warn event, and a table reload failure produces an Error event. Manual `status` and `clock` queries print their results directly in the current terminal, so the operator can read them with file-only logging or a Warn threshold.

The template's etcd client and MySQL driver also use the service logger. Filter by `component=etcd` to see retry counts and gRPC codes, or by `component=database` and `stage=driver` for driver failures. Pitaya v2.11.24 opens another etcd client for service discovery. Upstream writes that client's low-level errors to standard error and does not expose a way to configure its logger.

Application and Pitaya logs share the destinations specified by `console` and `file`. Rotation keeps the current file and up to `backups` backups. `max_mb` accepts 1–1024 MiB and `backups` accepts 1–20. A file that cannot be opened fails startup. On a runtime write failure the logger tries standard error and reports an output problem at most once per minute. Logging is synchronous, so a slow disk can extend the caller's execution time.

In a request handler, use `observability.Logger(ctx)` to preserve `request_id`. Filter on `component` and `stage` to trace a request or save operation. Periodic saves have their own batch IDs. An admission log confirms the queue accepted a task. Check the execution result to determine whether the write succeeded. Debug logging shows Pitaya session creation and handshake events for connection diagnostics. Keep credentials and raw request or reply bodies out of application logs even at Debug level.

## Enable metrics and profiling

1. Set `HT_DIAGNOSTICS_ADDR=127.0.0.1:9091` and a 32–512-byte `HT_DIAGNOSTICS_TOKEN` on the process to monitor, then restart it. Give each instance its own loopback port. Without an address the service opens no diagnostics listener.
2. Send a GET request to `/metrics` with `Authorization: Bearer <token>`. The endpoint exposes Go, process and request metrics. Services that open a database also expose `ht_save_pending` and `ht_save_pending_bytes`. These count unfinished database tasks and their estimated bytes, including reads and writes.
3. To use the [Prometheus example](../ops/monitoring/prometheus.yml), store the same token in `diagnostics-token.local` beside its configuration and adjust `targets` to reachable loopback ports. The sample scrapes every 15 seconds. The [alert rules](../ops/monitoring/alerts.yml) fire `GameMetricsUnavailable` when scrapes have failed for one minute and resolve it when scrapes recover. Import the [sample dashboard](../ops/monitoring/dashboard.json) into an existing Grafana instance.
4. To profile performance, set `HT_PPROF=1` in the same process to enable `/debug/pprof/`. It requires the same credential. The diagnostics server handles up to two authenticated requests concurrently. CPU profiles and traces default to five seconds and accept `seconds=1` through `5`. Restrict access to profiles, which may contain application memory.

## Distributed tracing

With `HT_TRACE=1` the service uses Pitaya's Jaeger/OpenTracing configuration. The service name is `ht-gateway`, `ht-account`, `ht-game` or `ht-world`, with a 1% sampling probability. Provide a compatible Jaeger receiver in the deployment. To investigate a specific failed request, correlate the service logs by `request_id` first, then use its trace if it was sampled.
