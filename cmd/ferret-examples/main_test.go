package main

import (
	"bytes"
	"context"
	"debug/buildinfo"
	"errors"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MontFerret/api"
	"github.com/MontFerret/wire/client"
)

func TestCommandProcess(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	binary := filepath.Join(t.TempDir(), "ferret-examples")
	build := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-o", binary, ".")
	if data, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build executable: %v\n%s", err, data)
	}
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	var version string
	for _, dep := range info.Deps {
		if dep.Path == "github.com/MontFerret/ferret/v2" {
			version = dep.Version
		}
	}
	if version == "" {
		t.Fatal("no Core dependency in executable")
	}

	for _, arg := range []string{"version", "--version"} {
		data, err := exec.CommandContext(ctx, binary, arg).CombinedOutput()
		if err != nil || string(data) != "Ferret Core "+version+"\n" {
			t.Fatalf("%s = %s, %v", arg, data, err)
		}
	}
	data, err := exec.CommandContext(ctx, binary, "help", "run").CombinedOutput()
	if err != nil || !strings.Contains(string(data), "run <path>") || !strings.Contains(string(data), "--param") {
		t.Fatalf("help = %s, %v", data, err)
	}

	t.Run("normal and Wire-enabled run", func(t *testing.T) {
		for _, wire := range []bool{false, true} {
			var stdout, stderr bytes.Buffer
			args := []string{"run", "../../examples/basics/hello.fql"}
			if wire {
				args = append(args, "--wire")
			}
			cmd := exec.CommandContext(ctx, binary, args...)
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Run(); err != nil || stdout.String() != "\"Hello, world!\"\n" {
				t.Fatalf("run (wire=%v) = %s, %s, %v", wire, &stdout, &stderr, err)
			}
			if wire {
				if _, ok := addressLine(stderr.String()); !ok {
					t.Fatalf("missing Wire address: %q", stderr.String())
				}
			} else if stderr.Len() != 0 {
				t.Fatalf("stderr for a default run = %q", stderr.String())
			}
		}
	})

	t.Run("exit status", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, binary, "run", filepath.Join(t.TempDir(), "missing.fql"))
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		var exit *exec.ExitError
		if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 1 ||
			stdout.Len() != 0 || !strings.Contains(stderr.String(), "missing.fql") {
			t.Fatalf("missing source = %s, %s, %v", &stdout, &stderr, err)
		}
	})

	t.Run("serve and SIGTERM", func(t *testing.T) {
		signalProcess(t, binary, version, syscall.SIGTERM, []string{"serve", "--wire-addr", "localhost:0"}, 0)
	})
	t.Run("run and SIGINT", func(t *testing.T) {
		signalProcess(t, binary, version, syscall.SIGINT, []string{"run", "--wire", "../../internal/runtime/testdata/wait.fql"}, 1)
	})
}

func signalProcess(t *testing.T, binary, version string, signal syscall.Signal, args []string, exitCode int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	var stdout bytes.Buffer
	stderr := &addressWriter{ready: make(chan string, 1)}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Stdout, cmd.Stderr = &stdout, stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()

	var address string
	select {
	case address = <-stderr.ready:
	case <-ctx.Done():
		t.Fatalf("waiting for Wire listener: %v", ctx.Err())
	}

	remote, err := client.New(ctx, address, client.WithInsecure())
	if err != nil {
		t.Fatal(err)
	}
	gotVersion, versionErr := remote.Version(ctx)
	closeErr := remote.Close()
	if versionErr != nil || closeErr != nil || gotVersion != api.Version(version) {
		t.Fatalf("Wire handshake = %q, %v; close = %v", gotVersion, versionErr, closeErr)
	}

	if err := cmd.Process.Signal(signal); err != nil {
		t.Fatal(err)
	}
	err = cmd.Wait()
	if status := cmd.ProcessState.ExitCode(); status != exitCode || ctx.Err() != nil || stdout.Len() != 0 {
		t.Fatalf("exit = %d, want %d: %v\nstdout %q\nstderr %q", status, exitCode, err, stdout.String(), stderr.String())
	}
	if exitCode != 0 && !strings.Contains(stderr.String(), "context canceled") {
		t.Fatalf("missing local cancellation diagnostic: %q", stderr.String())
	}
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", address)
	if err == nil {
		conn.Close()
		t.Fatal("Wire listener survived the CLI invocation")
	}
}

type addressWriter struct {
	buffer bytes.Buffer
	ready  chan string
	sent   bool
}

func (w *addressWriter) Write(data []byte) (int, error) {
	n, err := w.buffer.Write(data)
	if !w.sent {
		if address, ok := addressLine(w.String()); ok {
			w.sent = true
			w.ready <- address
		}
	}
	return n, err
}

func (w *addressWriter) String() string { return w.buffer.String() }

func addressLine(log string) (string, bool) {
	for strings.Contains(log, "\n") {
		var line string
		line, log, _ = strings.Cut(log, "\n")
		if address, ok := strings.CutPrefix(line, "Wire listening on "); ok {
			return address, true
		}
	}
	return "", false
}
