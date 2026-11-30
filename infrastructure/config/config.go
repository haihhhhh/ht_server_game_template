// config 只读取和校验运行参数，不创建数据库、网络或业务对象。
package config

import (
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/url"
	"os"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/haihhhhh/ht_server_game_template/infrastructure/logging"
)

type Base struct {
	IDNode         int64          `json:"id_node"`
	NATS           string         `json:"nats"`
	Etcd           string         `json:"etcd"`
	Prefix         string         `json:"prefix"`
	PrivateNetwork bool           `json:"private_network"`
	Tables         string         `json:"tables"`
	DBQueues       int            `json:"db_queues"`
	DSN            string         `json:"mysql_dsn,omitempty"`
	Instance       string         `json:"instance"`
	Log            logging.Config `json:"log"`
	// 以下字段由进程环境提供，NATS 密码也可从指定的文件读取。
	NATSUser           string `json:"-"`
	NATSPassword       string `json:"-"`
	DevTicket          string `json:"-"`
	DiagnosticsAddress string `json:"-"`
	DiagnosticsToken   string `json:"-"`
	Pprof              bool   `json:"-"`
	Trace              bool   `json:"-"`
	natsPasswordErr    error
}

func Default() Base {
	return Base{
		IDNode:   -1,
		NATS:     "nats://127.0.0.1:14222",
		Etcd:     "http://127.0.0.1:12379",
		Prefix:   "ht_game_dev",
		Tables:   "tables/exported",
		DBQueues: 4,
		Log:      logging.Default(),
	}
}

func Path(defaultPath string) string {
	configPath := flag.String("config", defaultPath, "项目 JSON 配置路径")
	flag.Parse()
	return *configPath
}

func Read(path string, target any) error {
	if path == "" {
		return errors.New("config: empty file path")
	}
	f, err := os.Open(path)
	if err != nil {
		return errors.New("config: cannot open file")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() > 65536 {
		return errors.New("config: file too large or unreadable")
	}
	d := json.NewDecoder(io.LimitReader(f, 65537))
	d.DisallowUnknownFields()
	if err = d.Decode(target); err != nil {
		return errors.New("config: invalid JSON or unknown field")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errors.New("config: trailing JSON")
	}
	return nil
}
func (c *Base) Environment() {
	for name, dest := range map[string]*string{
		"HT_NATS":              &c.NATS,
		"HT_NATS_USER":         &c.NATSUser,
		"HT_NATS_PASSWORD":     &c.NATSPassword,
		"HT_ETCD":              &c.Etcd,
		"HT_INSTANCE":          &c.Instance,
		"HT_DEV_TICKET":        &c.DevTicket,
		"HT_DIAGNOSTICS_ADDR":  &c.DiagnosticsAddress,
		"HT_DIAGNOSTICS_TOKEN": &c.DiagnosticsToken,
		"HT_LOG_LEVEL":         &c.Log.Level,
	} {
		if value, ok := os.LookupEnv(name); ok {
			*dest = value
		}
	}
	// 独立部署时，以当前服务的配置为准；旧部署仍可仅通过环境变量提供连接串。
	if c.DSN == "" {
		c.DSN = os.Getenv("HT_MYSQL_DSN")
	}
	c.Pprof = os.Getenv("HT_PPROF") == "1"
	c.Trace = os.Getenv("HT_TRACE") == "1"
	c.natsPasswordErr = nil
	if path := os.Getenv("HT_NATS_PASSWORD_FILE"); path != "" {
		c.NATSPassword, c.natsPasswordErr = readNATSPasswordFile(path)
	}
}
func (c Base) Validate() error {
	if c.Prefix == "" || len(c.Prefix) > 64 || strings.ContainsAny(c.Prefix, "/\\") || len(c.Instance) > 128 {
		return errors.New("config: invalid base limits")
	}
	if _, err := c.NATSConnection(); err != nil {
		return err
	}
	for _, value := range []string{c.Etcd} {
		u, e := url.Parse(value)
		if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return errors.New("config: invalid cluster endpoint")
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return errors.New("config: unsupported cluster endpoint scheme")
		}
	}
	if c.DiagnosticsAddress != "" && c.DiagnosticsToken == "" {
		return errors.New("config: diagnostic token required")
	}
	return c.Log.Validate()
}

// ValidateDatabase 只由实际使用数据库的服务调用。
func (c Base) ValidateDatabase() error {
	if c.DBQueues < 1 || c.DBQueues > 8 {
		return errors.New("config: invalid database queue count")
	}
	if c.DSN == "" {
		return errors.New("config: 请在当前服务的配置文件填写 mysql_dsn，或设置 HT_MYSQL_DSN")
	}
	if parsed, err := mysql.ParseDSN(c.DSN); err != nil || parsed.DBName == "" {
		return errors.New("config: invalid MySQL DSN or missing database name")
	}
	return nil
}
