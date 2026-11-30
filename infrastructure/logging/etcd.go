package logging

import (
	"context"
	"io"
	"log/slog"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"google.golang.org/grpc/status"
)

// EtcdLogger 让模板的 etcd 客户端使用当前服务的格式、等级和输出位置。
func EtcdLogger(logger *slog.Logger) *zap.Logger {
	core := etcdLogCore{handler: logger.With("component", "etcd").Handler()}
	// 日志写入失败时，项目输出器已经向标准错误回退。
	return zap.New(core, zap.AddCaller(), zap.ErrorOutput(zapcore.AddSync(io.Discard)))
}

type etcdLogCore struct{ handler slog.Handler }

func etcdLogLevel(level zapcore.Level) slog.Level {
	switch level {
	case zap.DebugLevel:
		return slog.LevelDebug
	case zap.InfoLevel:
		return slog.LevelInfo
	case zap.WarnLevel:
		return slog.LevelWarn
	default:
		return slog.LevelError
	}
}

func (core etcdLogCore) Enabled(level zapcore.Level) bool {
	return core.handler.Enabled(context.Background(), etcdLogLevel(level))
}

func (core etcdLogCore) Check(entry zapcore.Entry, checked *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if core.Enabled(entry.Level) {
		return checked.AddCore(entry, core)
	}
	return checked
}

func (core etcdLogCore) With(fields []zapcore.Field) zapcore.Core {
	core.handler = core.handler.WithAttrs(etcdLogFields(fields))
	return core
}

func (core etcdLogCore) Write(entry zapcore.Entry, fields []zapcore.Field) error {
	// zap 保存调用指令的位置，slog 定位源码时需要返回地址。
	pc := entry.Caller.PC
	if pc != 0 {
		pc++
	}
	record := slog.NewRecord(entry.Time, etcdLogLevel(entry.Level), entry.Message, pc)
	record.AddAttrs(etcdLogFields(fields)...)
	return core.handler.Handle(context.Background(), record)
}

func (etcdLogCore) Sync() error { return nil }

// 保留定位重试、队列拥塞所需的数据；原始错误和任意请求字段可能包含业务内容。
func etcdLogFields(fields []zapcore.Field) []slog.Attr {
	var attrs []slog.Attr
	for _, field := range fields {
		switch field.Key {
		case "attempt", "quorum", "queue-size", "queue-capacity", "watch-id":
			attrs = append(attrs, slog.Int64(field.Key, field.Integer))
		case "error":
			if err, ok := field.Interface.(error); ok {
				attrs = append(attrs, slog.String("grpc_code", status.Code(err).String()))
			}
		}
	}
	return attrs
}
