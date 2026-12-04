package runtime

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/MontFerret/api"
	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/uapi"
	"github.com/MontFerret/wire/server"
)

const (
	DefaultWireAddress = "127.0.0.1:0"
	wireShutdownGrace  = 30 * time.Second
)

// WithWire exposes the supplied engine until run settles, ctx is canceled,
// or serving fails. A nil run hosts the engine without a local execution.
func WithWire(ctx context.Context, engine *ferret.Engine, version, address string, announce func(string) error, run func(context.Context) error) error {
	address, err := loopbackAddress(address)
	if err != nil {
		return err
	}

	// Wrap and the Wire server both borrow the engine.
	hosted := uapi.Wrap(engine, api.Version(version))
	wire, err := server.New(hosted, server.WithRuntimeIdentity(server.RuntimeIdentity{Name: "ferret-examples"}))
	if err != nil {
		return stage("create Wire server", err)
	}

	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", address)
	if err != nil {
		return stage("listen for Wire", err)
	}

	return serveWire(ctx, wire, listener, announce, run)
}

func loopbackAddress(address string) (string, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "", fmt.Errorf("invalid Wire address %q: %w", address, err)
	}

	// Resolve localhost ourselves so system DNS cannot change the bind policy.
	if host == "localhost" {
		address = net.JoinHostPort("127.0.0.1", port)
	}

	endpoint, err := netip.ParseAddrPort(address)
	if err != nil || endpoint.Addr().Zone() != "" || !endpoint.Addr().Unmap().IsLoopback() {
		return "", fmt.Errorf("invalid Wire address %q: use a loopback IP or localhost with a numeric port", address)
	}

	return netip.AddrPortFrom(endpoint.Addr().Unmap(), endpoint.Port()).String(), nil
}

func serveWire(ctx context.Context, wire *server.Server, listener net.Listener, announce func(string) error, run func(context.Context) error) (err error) {
	accepting := &readyListener{Listener: listener, ready: make(chan struct{})}
	localCtx, cancelLocal := context.WithCancel(ctx)

	served := make(chan error, 1)
	go func() { served <- wire.Serve(context.Background(), accepting) }()

	var localDone chan error
	defer func() {
		cancelLocal()
		// The caller's signal or local deadline must never interrupt the final
		// wait for Wire's retained cleanup and release of the borrowed engine.
		shutdown, cancel := context.WithTimeout(context.Background(), wireShutdownGrace)
		shutdownErr := wire.Shutdown(shutdown)
		graceExpired := shutdownErr == context.DeadlineExceeded && shutdown.Err() != nil
		cancel()
		if graceExpired {
			shutdownErr = errors.Join(stage("Wire transport grace expired", shutdownErr), wire.Shutdown(context.Background()))
		}

		err = errors.Join(err, stage("shut down Wire", shutdownErr))
		if localDone != nil {
			err = errors.Join(err, <-localDone)
		}
		if served != nil {
			err = errors.Join(err, stage("serve Wire", <-served))
		}
		err = errors.Join(err, stage("close Wire listener", accepting.Close()))
	}()

	select {
	case <-accepting.ready:
	case serveErr := <-served:
		served = nil
		return earlyWireExit(serveErr)
	case <-ctx.Done():
		if run != nil {
			return ctx.Err()
		}
		return nil
	}

	if err := announce(accepting.Addr().String()); err != nil {
		return stage("report Wire address", err)
	}

	if run != nil {
		localDone = make(chan error, 1)
		go func() { localDone <- run(localCtx) }()
	}

	select {
	case runErr := <-localDone:
		localDone = nil
		return runErr
	case serveErr := <-served:
		served = nil
		return earlyWireExit(serveErr)
	case <-ctx.Done():
		// A local invocation reports its own cancellation and cleanup errors.
		return nil
	}
}

func earlyWireExit(err error) error {
	if err == nil {
		return errors.New("Wire stopped serving before shutdown")
	}

	return stage("serve Wire", err)
}

// readyListener signals when gRPC enters its accept loop and retains the
// listener's close result for the host, even if gRPC closes it first.
type readyListener struct {
	net.Listener
	ready    chan struct{}
	accept   sync.Once
	close    sync.Once
	closeErr error
}

func (l *readyListener) Accept() (net.Conn, error) {
	l.accept.Do(func() { close(l.ready) })
	return l.Listener.Accept()
}

func (l *readyListener) Close() error {
	l.close.Do(func() { l.closeErr = l.Listener.Close() })
	return l.closeErr
}
