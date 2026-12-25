// Package config loads the server configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Transports.
const (
	TransportStdio = "stdio"
	TransportHTTP  = "http"
)

// Checkpoint stores.
const (
	StoreFile   = "file"
	StoreMemory = "memory"
	StoreRedis  = "redis"
)

const (
	defaultPort           = 3001
	defaultMaxCheckpoints = 100
	defaultShareTimeout   = 30 * time.Second
)

// Config is the full server configuration.
type Config struct {
	Transport string // MCP_TRANSPORT: stdio | http
	HTTP      HTTP
	Store     Store
	// ExportDir is EXCALIDRAW_EXPORT_DIR; empty disables writing files.
	ExportDir string
	// ListCheckpoints is EXCALIDRAW_LIST_CHECKPOINTS. It defaults to true on
	// stdio, where there is one user, and false on HTTP.
	ListCheckpoints bool
	RequestTimeout  time.Duration // EXCALIDRAW_REQUEST_TIMEOUT
	Logging         Logging
}

// HTTP configures the Streamable HTTP transport.
type HTTP struct {
	Host string // HOST
	Port int    // PORT
	// AllowedOrigins is EXCALIDRAW_ALLOWED_ORIGINS: browser origins that may
	// call the server, or "*". Empty refuses all cross-origin browser calls.
	AllowedOrigins []string
}

// Store configures where checkpoints are kept.
type Store struct {
	Kind           string // EXCALIDRAW_STORE
	Dir            string // EXCALIDRAW_CHECKPOINT_DIR
	MaxCheckpoints int    // EXCALIDRAW_MAX_CHECKPOINTS
	RedisURL       string // UPSTASH_REDIS_REST_URL or KV_REST_API_URL
	RedisToken     string // UPSTASH_REDIS_REST_TOKEN or KV_REST_API_TOKEN. Never log it.
}

// Logging configures structured logging.
type Logging struct {
	Level  string // LOG_LEVEL
	Format string // LOG_FORMAT: json | text
}

// Load reads the configuration from the process environment. A non-empty
// transport overrides MCP_TRANSPORT.
func Load(transport string) (*Config, error) { return LoadFrom(os.Getenv, transport) }

// LoadFrom reads configuration through getenv (injectable for tests).
func LoadFrom(getenv func(string) string, transport string) (*Config, error) {
	r := reader{getenv: getenv}
	if transport == "" {
		transport = r.str("MCP_TRANSPORT", TransportStdio)
	}
	cfg := &Config{
		Transport: transport,
		HTTP: HTTP{
			Host:           r.str("HOST", "127.0.0.1"),
			Port:           r.integer("PORT", defaultPort, 0, 65535),
			AllowedOrigins: r.list("EXCALIDRAW_ALLOWED_ORIGINS"),
		},
		Store: Store{
			Kind:           r.str("EXCALIDRAW_STORE", StoreFile),
			Dir:            r.str("EXCALIDRAW_CHECKPOINT_DIR", defaultCheckpointDir()),
			MaxCheckpoints: r.integer("EXCALIDRAW_MAX_CHECKPOINTS", defaultMaxCheckpoints, 1, 100_000),
			RedisURL:       r.str("UPSTASH_REDIS_REST_URL", r.str("KV_REST_API_URL", "")),
			RedisToken:     r.str("UPSTASH_REDIS_REST_TOKEN", r.str("KV_REST_API_TOKEN", "")),
		},
		ExportDir:       r.str("EXCALIDRAW_EXPORT_DIR", ""),
		ListCheckpoints: r.boolean("EXCALIDRAW_LIST_CHECKPOINTS", transport == TransportStdio),
		RequestTimeout:  r.duration("EXCALIDRAW_REQUEST_TIMEOUT", defaultShareTimeout),
		Logging:         Logging{Level: r.str("LOG_LEVEL", "info"), Format: r.str("LOG_FORMAT", "json")},
	}
	r.check(cfg)

	return cfg, errors.Join(r.errs...)
}

// defaultCheckpointDir prefers the user's cache directory over the shared
// temporary one, where another local user could prepare the path.
func defaultCheckpointDir() string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}

	return filepath.Join(base, "excalidraw-mcp-go", "checkpoints")
}

type reader struct {
	getenv func(string) string
	errs   []error
}

func (r *reader) fail(format string, args ...any) {
	r.errs = append(r.errs, fmt.Errorf(format, args...))
}

func (r *reader) check(c *Config) {
	switch c.Transport {
	case TransportStdio, TransportHTTP:
	default:
		r.fail("MCP_TRANSPORT %q is unknown: use stdio or http", c.Transport)
	}
	switch c.Store.Kind {
	case StoreFile, StoreMemory:
	case StoreRedis:
		u, err := url.Parse(c.Store.RedisURL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			r.fail("EXCALIDRAW_STORE=redis needs UPSTASH_REDIS_REST_URL (or KV_REST_API_URL) with an https URL")
		}
		if c.Store.RedisToken == "" {
			r.fail("EXCALIDRAW_STORE=redis needs UPSTASH_REDIS_REST_TOKEN (or KV_REST_API_TOKEN)")
		}
	default:
		r.fail("EXCALIDRAW_STORE %q is unknown: use file, memory or redis", c.Store.Kind)
	}
	for _, o := range c.HTTP.AllowedOrigins {
		u, err := url.Parse(o)
		if o != "*" && (err != nil || u.Host == "" || o != u.Scheme+"://"+u.Host) {
			r.fail("EXCALIDRAW_ALLOWED_ORIGINS: %q is not an origin such as https://example.com", o)
		}
	}
	if c.RequestTimeout <= 0 {
		r.fail("EXCALIDRAW_REQUEST_TIMEOUT must be positive")
	}
}

func (r *reader) str(key, def string) string {
	if v := strings.TrimSpace(r.getenv(key)); v != "" {
		return v
	}

	return def
}

func (r *reader) list(key string) []string {
	out := []string{}
	for v := range strings.SplitSeq(r.getenv(key), ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}

	return out
}

func (r *reader) integer(key string, def, minV, maxV int) int {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < minV || n > maxV {
		r.fail("%s must be a number between %d and %d", key, minV, maxV)
	}

	return n
}

func (r *reader) boolean(key string, def bool) bool {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		r.fail("%s: %w", key, err)
	}

	return b
}

func (r *reader) duration(key string, def time.Duration) time.Duration {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		r.fail("%s: %w", key, err)
	}

	return d
}
