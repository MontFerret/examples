// Command ferret-fixtures serves the deterministic website and API used by
// the HTTP, scraping and browser examples.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/MontFerret/examples/internal/fixture"
)

func main() {
	address := flag.String("addr", "127.0.0.1:8080", "loopback host:port to listen on (port 0 picks a free port)")
	flag.Parse()

	if err := run(*address); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(address string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	server, err := fixture.Start(address)
	if err != nil {
		return err
	}

	fmt.Fprintln(os.Stderr, "Fixtures listening on", server.URL())
	<-ctx.Done()

	return server.Close()
}
