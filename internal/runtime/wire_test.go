package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MontFerret/api"
	"github.com/MontFerret/api/debugger"
	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/uapi"
	"github.com/MontFerret/wire/client"
	"github.com/MontFerret/wire/server"
)

const testVersion = "test-core-version"

func TestWireAddressAndBindFailure(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"localhost:0", "127.0.0.1:0"},
		{"127.3.2.1:42", "127.3.2.1:42"},
		{"[::1]:0", "[::1]:0"},
		{"[::ffff:127.0.0.1]:4321", "127.0.0.1:4321"},
	} {
		if got, err := loopbackAddress(tc.input); err != nil || got != tc.want {
			t.Errorf("loopbackAddress(%q) = %q, %v", tc.input, got, err)
		}
	}
	for _, address := range []string{":0", "0.0.0.0:0", "[::]:0", "[fe80::1]:0", "any.test:0", "localhost", "localhost:http", "localhost:65536"} {
		if _, err := loopbackAddress(address); err == nil {
			t.Errorf("accepted %q", address)
		}
	}

	listener, err := net.Listen("tcp", DefaultWireAddress)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	engine := openEngine(t, t.TempDir())
	err = WithWire(t.Context(), engine, testVersion, listener.Addr().String(), func(string) error {
		t.Fatal("announced an occupied listener")
		return nil
	}, func(context.Context) error {
		t.Error("started local execution after bind failure")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "listen for Wire") {
		t.Fatalf("bind error = %v", err)
	}
}

func TestWireSharesRuntimeAndServesDebugger(t *testing.T) {
	root := t.TempDir()
	scriptDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "settings.yaml"), []byte("active: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scriptDir, "settings.yaml"), []byte("active: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine := openEngine(t, root)
	query := `return [length(@numbers), csv::decode("name\nAda"), yaml::decode(io::fs::read("settings.yaml")), demo::greet(@name)]`
	path := writeQuery(t, scriptDir, query)
	params := map[string]any{"numbers": []any{1, 2}, "name": "Ada"}

	announced := make(chan struct{})
	local := make(chan []byte, 1)
	finish := make(chan struct{})
	address, _, wait := startWire(t, engine, func(ctx context.Context) error {
		select {
		case <-announced:
		default:
			return errors.New("local execution started before Wire readiness")
		}

		result, err := RunFile(ctx, engine, path, params)
		if err != nil {
			return err
		}

		local <- result
		select {
		case <-finish:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}, announced)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	remote, err := client.New(ctx, address, client.WithInsecure())
	if err != nil {
		t.Fatal(err)
	}

	exercise := func() {
		defer closeHandle(t, remote)
		if version, err := remote.Version(ctx); err != nil || version != testVersion {
			t.Fatalf("Wire version = %q, %v", version, err)
		}

		defaultSource := api.NewSource("default-root.fql", `return yaml::decode(io::fs::read("settings.yaml"))`)
		defaultOutput, err := remote.Run(ctx, defaultSource)
		if err != nil {
			t.Fatal(err)
		}
		defer closeHandle(t, defaultOutput)
		content, err := defaultOutput.Collect(ctx)
		if err != nil || content == nil || string(content.Data) != `{"active":false}` {
			t.Fatalf("remote default root = %+v, %v", content, err)
		}

		output, err := remote.Run(ctx, api.NewSource(path, query), api.WithParams(params), api.WithFSRoot(scriptDir))
		if err != nil {
			t.Fatal(err)
		}
		defer closeHandle(t, output)
		content, err = output.Collect(ctx)
		want := string(receive(t, local))
		if err != nil || content == nil || string(content.Data) != want {
			t.Fatalf("local = %s, remote = %+v, %v", want, content, err)
		}

		testRemoteDebugger(t, ctx, remote)
	}
	exercise()
	close(finish)
	if err := wait(); err != nil {
		t.Fatal(err)
	}

	conn, err := new(net.Dialer).DialContext(ctx, "tcp", address)
	if err == nil {
		conn.Close()
		t.Fatal("Wire kept listening after the local run finished")
	}
}

// Local and remote sessions see the same Contrib modules, including the ones
// that open files through the rooted filesystem.
func TestWireServesDocumentModules(t *testing.T) {
	dir := t.TempDir()
	for _, fixture := range []string{
		"../../examples/documents/excel-analytics/budget.xlsx",
		"../../examples/documents/pdf-extraction/invoice.pdf",
		"../../examples/documents/archive-inventory/release.zip",
	} {
		data, err := os.ReadFile(fixture)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(fixture)), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	query := `return {
  toml: toml::decode("[app]\nport = 80"),
  xml: xml::text(xml::decode("<a>b</a>")),
  sheets: document::xlsx::sheets(document::xlsx::open("budget.xlsx")),
  pages: document::pdf::open("invoice.pdf").pageCount,
  entries: length(archive::list("release.zip"))
}`
	want := `{"toml":{"app":{"port":80}},"xml":"b","sheets":["Budget","Actuals"],"pages":2,"entries":8}`
	path := writeQuery(t, dir, query)
	engine := openEngine(t, t.TempDir())

	local := make(chan []byte, 1)
	finish := make(chan struct{})
	address, _, wait := startWire(t, engine, func(ctx context.Context) error {
		result, err := RunFile(ctx, engine, path, nil)
		if err != nil {
			return err
		}
		local <- result
		select {
		case <-finish:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}, nil)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	remote, err := client.New(ctx, address, client.WithInsecure())
	if err != nil {
		t.Fatal(err)
	}
	func() {
		defer closeHandle(t, remote)
		output, err := remote.Run(ctx, api.NewSource(path, query), api.WithFSRoot(dir))
		if err != nil {
			t.Fatal(err)
		}
		defer closeHandle(t, output)
		content, err := output.Collect(ctx)
		if err != nil || content == nil {
			t.Fatalf("remote = %+v, %v", content, err)
		}
		// Compare decoded values: Ferret does not promise an object key order.
		got := receive(t, local)
		if !sameJSON(t, got, want) || !sameJSON(t, content.Data, want) {
			t.Fatalf("local = %s, remote = %s, want %s", got, content.Data, want)
		}
	}()
	close(finish)
	if err := wait(); err != nil {
		t.Fatal(err)
	}
}

func testRemoteDebugger(t *testing.T, ctx context.Context, remote api.Runtime) {
	t.Helper()
	src := api.NewSource("debug.fql", "let who = \"debugger\"\nreturn demo::greet(who)")
	plan, err := remote.CompileDebug(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandle(t, plan)
	session, err := plan.NewDebugSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandle(t, session)

	requests := []debugger.BreakpointRequest{{Position: api.Position{Line: 2, Column: 1}}}
	breakpoints, err := session.ReplaceBreakpoints(ctx, src.Name, requests)
	if err != nil || len(breakpoints) != 1 || !breakpoints[0].Bound {
		t.Fatalf("breakpoints = %+v, %v", breakpoints, err)
	}
	entry, err := session.Start(ctx)
	if err != nil || entry == nil || entry.Reason != debugger.ReasonEntry || entry.Location.SourceName != src.Name {
		t.Fatalf("entry = %+v, %v", entry, err)
	}
	stopped, err := session.Continue(ctx)
	if err != nil || stopped == nil || stopped.Reason != debugger.ReasonBreakpoint ||
		stopped.Location.SourceName != src.Name || stopped.Location.Line != 2 {
		t.Fatalf("stop = %+v, %v", stopped, err)
	}
	locals, err := session.FrameLocals(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, local := range locals {
		if local.Name == "who" && strings.Contains(local.Value.Display, "debugger") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("debugger did not expose who: %+v", locals)
	}

	complete, err := session.Continue(ctx)
	if err != nil || complete == nil || complete.Error != nil || complete.Reason != debugger.ReasonCompleted ||
		complete.Output == nil || string(complete.Output.Data) != `"Hello, debugger!"` {
		t.Fatalf("completion = %+v, %v", complete, err)
	}
}

func TestWireCancellationSettlesBothSessionsBeforeEngineClose(t *testing.T) {
	started := make(chan struct{}, 2)
	finished := make(chan error, 2)
	var sessionCloses, planCloses atomic.Int32
	planErr := errors.New("test plan close failure")
	engine := openEngine(t, t.TempDir(),
		ferret.WithBeforeRunHook(func(ctx context.Context) (context.Context, error) {
			started <- struct{}{}
			return ctx, nil
		}),
		ferret.WithAfterRunHook(func(_ context.Context, err error) error {
			finished <- err
			return nil
		}),
		ferret.WithSessionCloseHook(func() error {
			sessionCloses.Add(1)
			return nil
		}),
		ferret.WithPlanCloseHook(func() error {
			planCloses.Add(1)
			return planErr
		}),
		ferret.WithEngineCloseHook(func() error {
			if sessionCloses.Load() != 2 || planCloses.Load() != 2 {
				return fmt.Errorf("engine closed after %d session closes and %d plan closes", sessionCloses.Load(), planCloses.Load())
			}
			return nil
		}),
	)

	const fixture = "testdata/wait.fql"
	waitSource, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	address, stop, wait := startWire(t, engine, func(ctx context.Context) error {
		_, err := RunFile(ctx, engine, fixture, nil)
		return err
	}, nil)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	remote, err := client.New(ctx, address, client.WithInsecure())
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()

	plan, err := remote.Compile(ctx, api.NewSource("remote-wait.fql", string(waitSource)))
	if err != nil {
		t.Fatal(err)
	}
	defer plan.Close()
	session, err := plan.NewSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The server must settle these live handles when hosting ends.
	defer session.Close()
	remoteDone := make(chan error, 1)
	go func() {
		output, err := session.Run(ctx)
		if err == nil {
			_, err = output.Collect(ctx)
			err = errors.Join(err, output.Close())
		}
		remoteDone <- err
	}()

	receive(t, started)
	receive(t, started)
	stop()
	if err := wait(); !errors.Is(err, context.Canceled) || !errors.Is(err, planErr) ||
		!strings.Contains(err.Error(), "shut down Wire") {
		t.Fatalf("shutdown error = %v", err)
	}
	if err := receive(t, remoteDone); err == nil {
		t.Error("remote wait completed without observing server shutdown")
	}
	for range 2 {
		if err := receive(t, finished); !errors.Is(err, context.Canceled) {
			t.Errorf("run settled with %v", err)
		}
	}
	if err := engine.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWirePropagatesServingAndListenerCloseFailure(t *testing.T) {
	engine := openEngine(t, t.TempDir())
	wire, err := server.New(uapi.Wrap(engine, testVersion))
	if err != nil {
		t.Fatal(err)
	}

	acceptErr := errors.New("accept failure")
	closeErr := errors.New("listener close failure")
	release := make(chan struct{})
	listener := failingListener{
		release: release, closed: make(chan struct{}), acceptErr: acceptErr, closeErr: closeErr,
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err = serveWire(ctx, wire, listener, func(string) error { return nil }, func(ctx context.Context) error {
		close(release)
		<-ctx.Done()
		return ctx.Err()
	})
	if !errors.Is(err, acceptErr) || !errors.Is(err, closeErr) || !errors.Is(err, context.Canceled) {
		t.Fatalf("serve error = %v", err)
	}
}

type failingListener struct {
	release             <-chan struct{}
	closed              chan struct{}
	acceptErr, closeErr error
}

func (l failingListener) Accept() (net.Conn, error) {
	select {
	case <-l.release:
		return nil, l.acceptErr
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l failingListener) Close() error {
	close(l.closed)
	return l.closeErr
}

func (l failingListener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)} }

func startWire(t *testing.T, engine *ferret.Engine, run func(context.Context) error, announced chan struct{}) (string, context.CancelFunc, func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	ready := make(chan string, 1)
	done := make(chan struct{})
	var result error
	go func() {
		defer close(done)
		result = WithWire(ctx, engine, testVersion, DefaultWireAddress, func(address string) error {
			if announced != nil {
				close(announced)
			}
			ready <- address
			return nil
		}, run)
	}()
	t.Cleanup(func() {
		cancel()
		receive(t, done)
	})

	select {
	case <-done:
		t.Fatalf("Wire ended before readiness: %v", result)
		return "", nil, nil
	case address := <-ready:
		return address, cancel, func() error {
			receive(t, done)
			return result
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for Wire readiness")
		return "", nil, nil
	}
}

func sameJSON(t *testing.T, data []byte, want string) bool {
	t.Helper()
	var actual, expected any
	if err := json.Unmarshal(data, &actual); err != nil {
		t.Fatalf("invalid JSON %q: %v", data, err)
	}
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(actual, expected)
}

func closeHandle(t *testing.T, handle interface{ Close() error }) {
	t.Helper()
	if err := handle.Close(); err != nil {
		t.Errorf("close %T: %v", handle, err)
	}
}
