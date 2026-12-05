package runtime

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/encoding"
	encodingjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	value "github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestRunReportsEncodingAndCleanupFailures(t *testing.T) {
	encodeErr := errors.New("encoding failed")
	sessionErr := errors.New("session cleanup failed")
	planErr := errors.New("plan cleanup failed")
	var steps []string
	host, err := New(t.TempDir(), io.Discard, Config{},
		ferret.WithEncodingCodec("application/json", brokenJSON{err: encodeErr}),
		ferret.WithSessionCloseHook(func() error {
			steps = append(steps, "session")
			return sessionErr
		}),
		ferret.WithPlanCloseHook(func() error {
			steps = append(steps, "plan")
			return planErr
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	engine := host.Engine
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})

	data, err := RunFile(t.Context(), engine, writeQuery(t, t.TempDir(), "return 42"), nil)
	if data != nil || !errors.Is(err, encodeErr) || !errors.Is(err, sessionErr) || !errors.Is(err, planErr) {
		t.Fatalf("RunFile = %q, %v", data, err)
	}
	if !slices.Equal(steps, []string{"session", "plan"}) {
		t.Fatalf("cleanup order = %v", steps)
	}
}

func TestLocalSessionFilesystemIsReadOnly(t *testing.T) {
	root := t.TempDir()
	scriptDir := filepath.Join(t.TempDir(), "example ")
	if err := os.MkdirAll(scriptDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := writeQuery(t, scriptDir, `return io::fs::write("unexpected.txt", "data")`)
	engine := openEngine(t, root)
	if _, err := RunFile(t.Context(), engine, path, nil); err == nil {
		t.Fatal("expected the session override to inherit the read-only policy")
	}
	if _, err := os.Stat(filepath.Join(scriptDir, "unexpected.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected file from a read-only session: %v", err)
	}

	if err := os.WriteFile(filepath.Join(scriptDir, "data.yml"), []byte("local: true"), 0o600); err != nil {
		t.Fatal(err)
	}
	path = writeQuery(t, scriptDir, `return yaml::decode(io::fs::read("data.yml"))`)
	data, err := RunFile(t.Context(), engine, path, nil)
	if err != nil || string(data) != `{"local":true}` {
		t.Fatalf("example-local asset read = %q, %v", data, err)
	}
}

type brokenJSON struct {
	encodingjson.Codec
	err error
}

func (codec brokenJSON) EncodeWith() encoding.EncoderConfigurer {
	return codec.Codec.EncodeWith().PreHook(func(context.Context, value.Value) error {
		return codec.err
	})
}

func openEngine(t *testing.T, root string, options ...ferret.Option) *ferret.Engine {
	t.Helper()
	return openHost(t, root, Config{}, options...).Engine
}

func openHost(t *testing.T, root string, config Config, options ...ferret.Option) *Host {
	t.Helper()
	host, err := New(root, io.Discard, config, options...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	return host
}

func writeQuery(t *testing.T, dir, text string) string {
	t.Helper()
	path := filepath.Join(dir, "query.fql")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	select {
	case result := <-ch:
		return result
	case <-timer.C:
		t.Fatal("timed out waiting for test event")
		var zero T
		return zero
	}
}
