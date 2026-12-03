// Package config reads the server's MDB_MCP_* environment variables
// (docs/configuration.md).
package config

import (
	"errors"
	"net"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

// Transport is how MCP clients reach the server.
type Transport string

// Transports.
const (
	TransportStdio Transport = "stdio"
	TransportHTTP  Transport = "http"
)

// Config is the server configuration. ConnectionString holds credentials and
// is never logged. Durations are read as milliseconds.
type Config struct {
	ConnectionString     string        `env:"MDB_MCP_CONNECTION_STRING,notEmpty"`
	Transport            Transport     `env:"MDB_MCP_TRANSPORT" envDefault:"stdio"`
	HTTPHost             string        `env:"MDB_MCP_HTTP_HOST" envDefault:"127.0.0.1"`
	HTTPPort             int           `env:"MDB_MCP_HTTP_PORT" envDefault:"3000"`
	HTTPBodyLimit        int64         `env:"MDB_MCP_HTTP_BODY_LIMIT" envDefault:"102400"`
	DangerousHostBinding bool          `env:"MDB_MCP_DANGEROUS_HOST_BINDING" envDefault:"false"`
	IdleTimeout          time.Duration `env:"MDB_MCP_IDLE_TIMEOUT_MS" envDefault:"600000"`
	DisabledTools        []string      `env:"MDB_MCP_DISABLED_TOOLS"`
	IndexCheck           bool          `env:"MDB_MCP_INDEX_CHECK" envDefault:"false"`
	DisableServerSideJS  bool          `env:"MDB_MCP_DISABLE_SERVER_SIDE_JS" envDefault:"true"`
	MaxDocumentsPerQuery int           `env:"MDB_MCP_MAX_DOCUMENTS_PER_QUERY" envDefault:"100"`
	MaxBytesPerQuery     int           `env:"MDB_MCP_MAX_BYTES_PER_QUERY" envDefault:"16777216"`
	Timeout              time.Duration `env:"MDB_MCP_TIMEOUT_MS" envDefault:"30000"`
	QueryCountTimeout    time.Duration `env:"MDB_MCP_QUERY_COUNT_TIMEOUT_MS" envDefault:"10000"`
}

// Load reads the configuration from environ, applying defaults to unset or
// empty variables. It reports every variable that fails to parse, or else
// every rule the values break.
func Load(environ map[string]string) (Config, error) {
	cfg, err := env.ParseAsWithOptions[Config](env.Options{
		Environment: environ,
		FuncMap:     map[reflect.Type]env.ParserFunc{reflect.TypeFor[time.Duration](): parseMillis},
	})
	if err != nil {
		return cfg, err
	}
	cfg.DisabledTools = slices.DeleteFunc(cfg.DisabledTools, func(s string) bool { return s == "" })
	for i, t := range cfg.DisabledTools {
		cfg.DisabledTools[i] = strings.TrimSpace(t)
	}

	var errs []error
	if cfg.Transport != TransportStdio && cfg.Transport != TransportHTTP {
		errs = append(errs, errors.New(`MDB_MCP_TRANSPORT must be "stdio" or "http"`))
	}
	if cfg.HTTPPort < 0 || cfg.HTTPPort > 65535 {
		errs = append(errs, errors.New("MDB_MCP_HTTP_PORT must be between 0 and 65535"))
	}
	if cfg.Timeout <= 0 || cfg.QueryCountTimeout <= 0 {
		errs = append(errs, errors.New("MDB_MCP_TIMEOUT_MS and MDB_MCP_QUERY_COUNT_TIMEOUT_MS must be positive"))
	}
	if cfg.Transport == TransportHTTP && !cfg.DangerousHostBinding && !isLoopback(cfg.HTTPHost) {
		errs = append(errs, errors.New("MDB_MCP_HTTP_HOST must be a loopback address unless MDB_MCP_DANGEROUS_HOST_BINDING=true"))
	}
	return cfg, errors.Join(errs...)
}

func parseMillis(v string) (any, error) {
	ms, err := strconv.ParseInt(v, 10, 64)
	return time.Duration(ms) * time.Millisecond, err
}

// HTTPAddr is the address the HTTP transport listens on.
func (c Config) HTTPAddr() string {
	return net.JoinHostPort(c.HTTPHost, strconv.Itoa(c.HTTPPort))
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
