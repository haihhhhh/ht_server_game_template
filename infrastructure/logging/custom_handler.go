package logging

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// customHandler 的派生实例各自保存字段和组名，共用一把锁，保证每行完整写到控制台和文件。
type customHandler struct {
	writer io.Writer
	mu     *sync.Mutex
	level  slog.Level
	source bool
	group  string
	fields string
}

func newCustomHandler(writer io.Writer, level slog.Level, source bool) *customHandler {
	return &customHandler{
		writer: writer,
		mu:     new(sync.Mutex),
		level:  level,
		source: source,
	}
}

func (h *customHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level
}

func (h *customHandler) Handle(_ context.Context, record slog.Record) error {
	var line strings.Builder
	if !record.Time.IsZero() {
		line.WriteByte('[')
		line.WriteString(record.Time.Format("2006-01-02 15:04:05.000"))
		line.WriteString("] ")
	}
	line.WriteByte('[')
	line.WriteString(record.Level.String())
	line.WriteString("] ")
	if h.source {
		if source := record.Source(); source != nil {
			line.WriteString(filepath.Base(source.File))
			line.WriteByte(':')
			line.WriteString(strconv.Itoa(source.Line))
			line.WriteByte(' ')
		}
	}
	line.WriteString(singleLine(record.Message))
	line.WriteString(h.fields)
	record.Attrs(func(attr slog.Attr) bool {
		appendField(&line, h.group, attr)
		return true
	})
	line.WriteByte('\n')
	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := io.WriteString(h.writer, line.String())
	return err
}

func (h customHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	var fields strings.Builder
	fields.WriteString(h.fields)
	for _, attr := range attrs {
		appendField(&fields, h.group, attr)
	}
	h.fields = fields.String()
	return &h
}

func (h customHandler) WithGroup(name string) slog.Handler {
	if name != "" {
		h.group += name + "."
	}
	return &h
}

func appendField(line *strings.Builder, group string, attr slog.Attr) {
	attr.Value = attr.Value.Resolve()
	if attr.Equal(slog.Attr{}) {
		return
	}
	if attr.Value.Kind() == slog.KindGroup {
		if attr.Key != "" {
			group += attr.Key + "."
		}
		for _, child := range attr.Value.Group() {
			appendField(line, group, child)
		}
		return
	}
	line.WriteString(" {")
	line.WriteString(singleLine(group + attr.Key))
	line.WriteString(" : ")
	line.WriteString(singleLine(attr.Value.String()))
	line.WriteByte('}')
}

// 堆栈、错误和外部消息可能含换行或终端控制字符，一条日志仍只占一行。
func singleLine(value string) string {
	if strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return strconv.Quote(value)
	}
	return value
}
