package checkpoint

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
)

func scene(id string) diagram.Scene {
	return diagram.Scene{Elements: []diagram.Element{{"type": "rectangle", "id": id}}}
}

// fakeRedis answers the commands the adapter uses, like the Upstash REST API.
func fakeRedis(t *testing.T) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	data := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"WRONGPASS"}`))

			return
		}
		var cmd []any
		if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
			t.Errorf("command: %v", err)

			return
		}
		key, _ := cmd[1].(string)
		var result any
		switch cmd[0] {
		case "SET":
			if len(cmd) != 5 || cmd[3] != "EX" || cmd[4] != float64(30*24*60*60) {
				t.Errorf("SET without the 30 day expiry: %v", cmd[3:])
			}
			data[key], _ = cmd[2].(string)
			result = "OK"
		case "GET":
			if v, ok := data[key]; ok {
				result = v
			}
		case "DEL":
			result = 0
			if _, ok := data[key]; ok {
				result = 1
			}
			delete(data, key)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": result})
	}))
	t.Cleanup(srv.Close)

	return srv
}

func openFile(t *testing.T, dir string, keep int) *File {
	t.Helper()
	f, err := OpenFile(dir, keep)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })

	return f
}

// TestStores holds every adapter to the same contract.
func TestStores(t *testing.T) {
	t.Parallel()
	srv := fakeRedis(t)
	stores := map[string]port.CheckpointStore{
		"file":   openFile(t, filepath.Join(t.TempDir(), "new", "dir"), 10),
		"memory": NewMemory(10),
		"redis":  NewRedis(srv.URL, "secret", srv.Client()),
	}
	for name, s := range stores {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			if _, err := s.Load(ctx, "a"); !errors.Is(err, port.ErrNotFound) {
				t.Errorf("Load of a missing id = %v, want ErrNotFound", err)
			}
			if err := s.Delete(ctx, "a"); !errors.Is(err, port.ErrNotFound) {
				t.Errorf("Delete of a missing id = %v, want ErrNotFound", err)
			}
			for _, id := range []string{"one", `two "ü"`} { // the second save overwrites
				if err := s.Save(ctx, "a", scene(id)); err != nil {
					t.Fatal(err)
				}
				got, err := s.Load(ctx, "a")
				if err != nil || len(got.Elements) != 1 || got.Elements[0].ID() != id {
					t.Fatalf("Load = %v, %v; want %q", got, err, id)
				}
			}
			if err := s.Save(ctx, "big", scene(strings.Repeat("x", diagram.MaxInputBytes))); !errors.Is(err, port.ErrTooLarge) {
				t.Errorf("Save of a huge scene = %v, want ErrTooLarge", err)
			}
			if err := s.Delete(ctx, "a"); err != nil {
				t.Errorf("Delete: %v", err)
			}
			if _, err := s.Load(ctx, "a"); !errors.Is(err, port.ErrNotFound) {
				t.Errorf("Load after Delete = %v, want ErrNotFound", err)
			}
		})
	}
}

func TestListers_KeepTheNewest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	type store interface {
		port.CheckpointStore
		port.CheckpointLister
	}
	for name, s := range map[string]store{"file": openFile(t, dir, 3), "memory": NewMemory(3)} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for i := range 5 {
				id := fmt.Sprint("c", i)
				if err := s.Save(t.Context(), id, scene(id)); err != nil {
					t.Fatal(err)
				}
				if name == "file" { // file systems may round times
					when := time.Now().Add(time.Duration(i-10) * time.Minute)
					if err := os.Chtimes(filepath.Join(dir, id+".json"), when, when); err != nil {
						t.Fatal(err)
					}
				}
			}
			list, err := s.List(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			for _, c := range list {
				got += c.ID + " "
			}
			if got != "c4 c3 c2 " {
				t.Errorf("List = %q, want the three newest first", got)
			}
		})
	}
}

func TestFile_StaysInsideItsDirectory(t *testing.T) {
	t.Parallel()
	parent := t.TempDir()
	f := openFile(t, filepath.Join(parent, "cp"), 5)
	if err := f.Save(t.Context(), "../escape", scene("x")); err == nil {
		t.Error("Save followed .. out of the directory")
	}
	if _, err := os.Stat(filepath.Join(parent, "escape.json")); err == nil {
		t.Error("a file was written outside the directory")
	}
}

func TestFile_Concurrent(t *testing.T) {
	t.Parallel()
	f := openFile(t, t.TempDir(), 100)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if err := f.Save(context.Background(), "same", scene(fmt.Sprint(i))); err != nil {
				t.Errorf("Save: %v", err)
			}
			if _, err := f.Load(context.Background(), "same"); err != nil {
				t.Errorf("Load saw a partial file: %v", err)
			}
		})
	}
	wg.Wait()
}

func TestRedis_Errors(t *testing.T) {
	t.Parallel()
	srv := fakeRedis(t)
	_, err := NewRedis(srv.URL, "wrong", srv.Client()).Load(t.Context(), "a")
	if err == nil || !strings.Contains(err.Error(), "WRONGPASS") {
		t.Errorf("Load with a bad token = %v", err)
	}
	if err != nil && strings.Contains(err.Error(), "wrong\"") {
		t.Errorf("the error leaks the token: %v", err)
	}
}
