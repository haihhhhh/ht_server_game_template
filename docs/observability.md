# 日志与诊断

**简体中文** · [English](observability.en.md)

四个服务在读取配置前把 JSON 日志写到标准错误，实例字段为 `starting`。读取配置后，项目用 `slog` 写的日志和 Pitaya 日志共用该进程的日志输出，每条都带 `service` 和 `instance`。启动成功时还能看到本次 Pitaya 的 `server_id`。模板随附的四份服务 JSON 都指定 `custom` 格式和 `info` 等级。省略日志配置时，程序才使用内置的 JSON 格式。两种情况下默认都写控制台，文件输出关闭。

框架和模板用简明英文写运行日志的 `msg`。同一事件使用固定文字，把实例、地址、请求编号等变化值放在独立字段里，方便搜索和过滤。第三方库的消息保留原文，敏感值沿用现有脱敏规则。代码注释用简体中文说明业务含义。

## 配置服务日志

在对应服务的配置文件中修改 `log`，改完重启该服务。从模板根目录启动网关时，默认读取 [configs/gateway.json](../configs/gateway.json)。如果启动时传了 `-config`，请修改指定的文件。以下示例也开启文件输出，路径相对于进程工作目录，每个进程应使用独立文件。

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

`log.format` 支持 `json`、`custom` 和 `text`。`custom` 按时间、等级、消息和字段排成一行；`log.source` 为 `true` 时，消息前会显示文件名和行号。例如：

```text
[2026-11-24 10:30:15.042] [INFO] Service started {service : gateway} {instance : gw-1} {component : runtime} {server_id : 94779a98-af61-41b7-941d-ba60dc571d14} {address : 127.0.0.1:3250}
```

`log.level` 设置最低输出等级。常用值从低到高是 `debug`、`info`、`warn`、`error`。默认 `info`，启动进程时设置的 `HT_LOG_LEVEL` 优先于文件。等级过滤同时作用于业务日志和 Pitaya 日志。

服务启动时的命令提示按 Info 记录，字段为 `component=console`。未知命令按 Warn 记录，配置表重载失败按 Error 记录。手动输入 `status` 或 `clock` 时，查询结果直接返回当前终端，因此日志只写文件或等级设为 Warn 时也能查看。

模板创建的 etcd 客户端和 MySQL 驱动也使用服务日志。可以按 `component=etcd` 查重试次数和 gRPC 错误码，按 `component=database`、`stage=driver` 查驱动异常。Pitaya v2.11.24 的服务发现另建了一个 etcd 客户端，上游把该客户端的底层错误写到标准错误，未提供配置其日志器的入口。

两者共用 `console` 和 `file` 指定的输出，文件达到轮转条件时，保留当前文件和至多 `backups` 个备份。`max_mb` 范围 1–1024 MiB，`backups` 为 1–20。文件打不开会导致启动失败；运行中写入失败时尝试向标准错误输出，输出故障提示每分钟至多一次。日志为同步写入，慢磁盘会延长调用时间。

请求处理中用 `observability.Logger(ctx)` 保留 `request_id`，按 `component` 和 `stage` 查找同一请求或一次保存的执行过程。周期保存有自己的批次标识。入队日志说明队列已接收任务；要判断数据库写入，请看执行结果。排查连接时，Debug 可看到 Pitaya 的会话建立和握手事件。即使在 Debug 级别，也应避免把凭据、请求原包和回包正文写进业务日志。

## 开启监控和采样

1. 给要监控的进程设置 `HT_DIAGNOSTICS_ADDR=127.0.0.1:9091` 和 32–512 字节的 `HT_DIAGNOSTICS_TOKEN`，重启进程。每个实例使用独立的回环端口。未设置地址时没有诊断监听。
2. 向 `/metrics` 发 GET 请求，带 `Authorization: Bearer <令牌>`。包括 Go、进程和请求指标；打开 DB 的服务还提供 `ht_save_pending` 和 `ht_save_pending_bytes`。这两个值统计待完成的数据库任务及估算字节，含查询和写入。
3. 用[Prometheus 样例](../ops/monitoring/prometheus.yml)时，将同一令牌保存在配置旁的 `diagnostics-token.local`，调整 `targets` 为实际可达的回环端口。样例每 15 秒抓取一次；[规则](../ops/monitoring/alerts.yml)中 `GameMetricsUnavailable` 在抓取失败条件持续 1 分钟后触发，抓取恢复后解除。已有 Grafana 可导入[样例看板](../ops/monitoring/dashboard.json)。
4. 需要诊断性能时，在同一进程设置 `HT_PPROF=1` 启用 `/debug/pprof/`。接口同样需要凭据，诊断服务最多并行处理两个已认证请求。CPU profile 与 trace 默认采样 5 秒，可指定 `seconds=1` 至 `5`。采样文件可能包含业务内存，应限制访问。

## 链路追踪

设置 `HT_TRACE=1` 后，服务调用 Pitaya 的 Jaeger/OpenTracing 配置，服务名为 `ht-gateway`、`ht-account`、`ht-game` 或 `ht-world`，采样概率 1%。部署环境需另行提供兼容的 Jaeger 接收端。排查一条具体失败请求时，先按日志中的 `request_id` 关联各服务，再查看有采样记录的链路。
