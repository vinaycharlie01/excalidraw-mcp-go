package config

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func load(transport string, env map[string]string) (*Config, error) {
	return LoadFrom(func(k string) string { return env[k] }, transport)
}

func TestLoadFrom_Defaults(t *testing.T) {
	t.Parallel()
	c, err := load("", nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Transport != TransportStdio || c.HTTP.Host != "127.0.0.1" || c.HTTP.Port != 3001 || len(c.HTTP.AllowedOrigins) != 0 ||
		c.Store.Kind != StoreFile || c.Store.MaxCheckpoints != 100 || c.ExportDir != "" || !c.ListCheckpoints || c.RequestTimeout != 30*time.Second {
		t.Errorf("defaults = %+v", c)
	}
	if c, err = load(TransportHTTP, nil); err != nil || c.ListCheckpoints {
		t.Errorf("a shared HTTP server lists checkpoints by default (%v)", err)
	}
}

func TestLoadFrom_Values(t *testing.T) {
	t.Parallel()
	c, err := load("", map[string]string{
		"MCP_TRANSPORT": "http", "PORT": "8080", "EXCALIDRAW_ALLOWED_ORIGINS": "https://a.example, http://localhost:6274",
		"EXCALIDRAW_STORE": "redis", "KV_REST_API_URL": "https://kv.example", "KV_REST_API_TOKEN": "t",
		"EXCALIDRAW_LIST_CHECKPOINTS": "true", "EXCALIDRAW_REQUEST_TIMEOUT": "5s",
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.HTTP.Port != 8080 || !reflect.DeepEqual(c.HTTP.AllowedOrigins, []string{"https://a.example", "http://localhost:6274"}) ||
		c.Store.RedisURL != "https://kv.example" || c.Store.RedisToken != "t" || !c.ListCheckpoints || c.RequestTimeout != 5*time.Second {
		t.Errorf("config = %+v", c)
	}
}

func TestLoadFrom_Invalid(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		env  map[string]string
		want string
	}{
		"transport": {map[string]string{"MCP_TRANSPORT": "carrier-pigeon"}, "MCP_TRANSPORT"},
		"port":      {map[string]string{"PORT": "99999"}, "PORT"},
		"store":     {map[string]string{"EXCALIDRAW_STORE": "floppy"}, "EXCALIDRAW_STORE"},
		"origin":    {map[string]string{"EXCALIDRAW_ALLOWED_ORIGINS": "https://a.example/path"}, "ALLOWED_ORIGINS"},
		"bool":      {map[string]string{"EXCALIDRAW_LIST_CHECKPOINTS": "maybe"}, "LIST_CHECKPOINTS"},
		"timeout":   {map[string]string{"EXCALIDRAW_REQUEST_TIMEOUT": "-1s"}, "REQUEST_TIMEOUT"},
		"redis":     {map[string]string{"EXCALIDRAW_STORE": "redis", "UPSTASH_REDIS_REST_URL": "http://plain.example"}, "https"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := load("", tt.env); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want it to mention %s", err, tt.want)
			}
		})
	}
}
