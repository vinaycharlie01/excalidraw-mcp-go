// Package excalidrawcom is the adapter of port.Sharer: it uploads documents to
// excalidraw.com and reads share links back. Documents are encrypted here; the
// key travels only in the fragment of the link, never to the server.
package excalidrawcom

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
)

const (
	// DefaultAPI is Excalidraw's document storage.
	DefaultAPI = "https://json.excalidraw.com/api/v2"

	appURL        = "https://excalidraw.com/"
	formatVersion = 1  // concatBuffers version
	keySize       = 16 // AES-128
	maxReply      = 64 << 10
)

// Client talks to the storage API.
type Client struct {
	api    string
	client *http.Client
}

var _ port.Sharer = (*Client)(nil)

// New returns a client for the API at base, normally DefaultAPI.
func New(base string, client *http.Client) *Client { return &Client{api: base, client: client} }

// Share implements port.Sharer.
func (c *Client) Share(ctx context.Context, document []byte) (string, error) {
	payload, key, err := seal(document)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.api+"/post/", bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("building upload request: %w", err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	res, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("uploading: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusRequestEntityTooLarge {
		return "", fmt.Errorf("the diagram is %w for excalidraw.com", port.ErrTooLarge)
	}
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("upload failed with status %d", res.StatusCode)
	}
	var reply struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxReply)).Decode(&reply); err != nil {
		return "", fmt.Errorf("decoding upload reply: %w", err)
	}
	if reply.ID == "" {
		return "", errors.New("upload reply has no id")
	}

	return appURL + "#json=" + reply.ID + "," + base64.RawURLEncoding.EncodeToString(key), nil
}

// Only the id and key are taken from a link, so it cannot point the server at
// another host.
var reLink = regexp.MustCompile(`^https://excalidraw\.com/?#json=([a-zA-Z0-9_-]{1,128}),([a-zA-Z0-9_-]{22})$`)

// Fetch implements port.Sharer.
func (c *Client) Fetch(ctx context.Context, link string) ([]byte, error) {
	m := reLink.FindStringSubmatch(link)
	if m == nil {
		return nil, diagram.Invalidf("not an excalidraw.com share link; it must look like https://excalidraw.com/#json=<id>,<key>")
	}
	key, err := base64.RawURLEncoding.DecodeString(m[2])
	if err != nil {
		return nil, diagram.Invalidf("the key of the share link is malformed")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api+"/"+m[1], http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("building download request: %w", err)
	}
	res, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("downloading: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("shared diagram %w", port.ErrNotFound)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed with status %d", res.StatusCode)
	}
	payload, err := readLimited(res.Body)
	if err != nil {
		return nil, err
	}

	return open(payload, key)
}

func readLimited(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, diagram.MaxInputBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading shared diagram: %w", err)
	}
	if len(data) > diagram.MaxInputBytes {
		return nil, fmt.Errorf("the shared diagram is %w: the limit is %d bytes", port.ErrTooLarge, diagram.MaxInputBytes)
	}

	return data, nil
}

// encoding tells Excalidraw how to read the payload. "pako@1" is zlib.
type encoding struct {
	Version     int    `json:"version"`
	Compression string `json:"compression"`
	Encryption  string `json:"encryption"`
}

// seal builds Excalidraw's v2 binary format:
//
//	concat(encoding, iv, AES-GCM(zlib(concat(metadata, document))))
func seal(document []byte) (payload, key []byte, err error) {
	var compressed bytes.Buffer
	z := zlib.NewWriter(&compressed)
	if _, err := z.Write(concat([]byte("{}"), document)); err != nil {
		return nil, nil, fmt.Errorf("compressing: %w", err)
	}
	if err := z.Close(); err != nil {
		return nil, nil, fmt.Errorf("compressing: %w", err)
	}
	key = make([]byte, keySize)
	_, _ = rand.Read(key) // never fails: it aborts the program instead
	gcm, err := newGCM(key)
	if err != nil {
		return nil, nil, err
	}
	iv := make([]byte, gcm.NonceSize())
	_, _ = rand.Read(iv)
	meta, err := json.Marshal(encoding{Version: 2, Compression: "pako@1", Encryption: "AES-GCM"})
	if err != nil {
		return nil, nil, fmt.Errorf("encoding metadata: %w", err)
	}

	return concat(meta, iv, gcm.Seal(nil, iv, compressed.Bytes(), nil)), key, nil
}

// open reverses seal.
func open(payload, key []byte) ([]byte, error) {
	parts, err := split(payload, 3)
	if err != nil {
		return nil, err
	}
	var meta encoding
	if err := json.Unmarshal(parts[0], &meta); err != nil || meta.Version != 2 || meta.Compression != "pako@1" || meta.Encryption != "AES-GCM" {
		return nil, errors.New("the shared diagram uses an unsupported format")
	}
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(parts[1]) != gcm.NonceSize() {
		return nil, errMalformed
	}
	compressed, err := gcm.Open(nil, parts[1], parts[2], nil)
	if err != nil {
		return nil, diagram.Invalidf("the shared diagram cannot be decrypted: the key in the link is wrong")
	}
	z, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("decompressing: %w", err)
	}
	inner, err := readLimited(z)
	if err != nil {
		return nil, err
	}
	if parts, err = split(inner, 2); err != nil {
		return nil, err
	}

	return parts[1], nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("preparing cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("preparing cipher: %w", err)
	}

	return gcm, nil
}

var errMalformed = errors.New("the shared diagram is malformed")

// concat joins buffers as [version][len][data][len][data]..., all big endian.
func concat(parts ...[]byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, formatVersion)
	for _, p := range parts {
		out = binary.BigEndian.AppendUint32(out, uint32(len(p))) //nolint:gosec // bounded by MaxInputBytes
		out = append(out, p...)
	}

	return out
}

// split reverses concat, expecting exactly n parts.
func split(data []byte, n int) ([][]byte, error) {
	if len(data) < 4 || binary.BigEndian.Uint32(data) != formatVersion {
		return nil, errMalformed
	}
	data = data[4:]
	parts := make([][]byte, 0, n)
	for len(data) > 0 {
		if len(data) < 4 {
			return nil, errMalformed
		}
		size := uint64(binary.BigEndian.Uint32(data))
		data = data[4:]
		if size > uint64(len(data)) {
			return nil, errMalformed
		}
		parts = append(parts, data[:size])
		data = data[size:]
	}
	if len(parts) != n {
		return nil, errMalformed
	}

	return parts, nil
}
