package checkpoint

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
)

const (
	redisKeyPrefix = "cp:"
	redisTTL       = 30 * 24 * time.Hour
	// The value comes back JSON-escaped inside the reply, which at worst
	// doubles the quotes and backslashes.
	maxRedisReply = 2*diagram.MaxInputBytes + 1024
)

// Redis stores checkpoints through the Upstash REST API. Keys and values match
// the original server's, so both can share a database. It is not a
// port.CheckpointLister: such a database serves many users.
type Redis struct {
	url, token string
	client     *http.Client
}

var _ port.CheckpointStore = (*Redis)(nil)

// NewRedis returns a store for the given REST endpoint.
func NewRedis(url, token string, client *http.Client) *Redis {
	return &Redis{url: url, token: token, client: client}
}

// Save implements port.CheckpointStore.
func (r *Redis) Save(ctx context.Context, id string, s diagram.Scene) error {
	data, err := encode(s)
	if err != nil {
		return err
	}
	_, err = r.command(ctx, "SET", redisKeyPrefix+id, string(data), "EX", int(redisTTL.Seconds()))

	return err
}

// Load implements port.CheckpointStore.
func (r *Redis) Load(ctx context.Context, id string) (diagram.Scene, error) {
	reply, err := r.command(ctx, "GET", redisKeyPrefix+id)
	if err != nil {
		return diagram.Scene{}, err
	}
	var value *string
	if err := json.Unmarshal(reply, &value); err != nil {
		return diagram.Scene{}, fmt.Errorf("decoding redis reply: %w", err)
	}
	if value == nil {
		return diagram.Scene{}, port.ErrNotFound
	}

	return decode([]byte(*value))
}

// Delete implements port.CheckpointStore.
func (r *Redis) Delete(ctx context.Context, id string) error {
	reply, err := r.command(ctx, "DEL", redisKeyPrefix+id)
	if err != nil {
		return err
	}
	if string(reply) == "0" {
		return port.ErrNotFound
	}

	return nil
}

// command sends one Redis command and returns its raw result.
func (r *Redis) command(ctx context.Context, args ...any) (json.RawMessage, error) {
	body, err := json.Marshal(args)
	if err != nil {
		return nil, fmt.Errorf("encoding redis command: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("building redis request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+r.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling redis: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxRedisReply))
	if err != nil {
		return nil, fmt.Errorf("reading redis reply: %w", err)
	}
	var reply struct {
		Result json.RawMessage `json:"result"`
		Error  string          `json:"error"`
	}
	decodeErr := json.Unmarshal(data, &reply)
	switch {
	case reply.Error != "":
		return nil, errors.New("redis: " + reply.Error)
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("redis: unexpected status %d", res.StatusCode)
	case decodeErr != nil:
		return nil, fmt.Errorf("decoding redis reply: %w", decodeErr)
	}

	return reply.Result, nil
}
