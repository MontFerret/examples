// Package cli implements the ferret-examples command line.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/MontFerret/examples/internal/runtime"
	"github.com/MontFerret/ferret/v2"
	"github.com/spf13/cobra"
)

// Execute runs one CLI invocation. It returns after all owned work settles.
func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	// Native log messages can arrive from local and remote sessions together.
	stderr = &lockedWriter{writer: stderr}

	var versionFlag bool
	root := &cobra.Command{
		Use:           "ferret-examples",
		Short:         "Run FQL examples with an embedded Ferret runtime",
		Args:          cobra.NoArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if versionFlag {
				return printVersion(stdout)
			}

			return cmd.Help()
		},
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.Flags().BoolVar(&versionFlag, "version", false, "Show the linked Ferret Core version")
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.AddCommand(runCommand(stdout, stderr), serveCommand(stderr), &cobra.Command{
		Use:   "version",
		Short: "Show the linked Ferret Core version",
		Args:  cobra.NoArgs,
		RunE:  func(_ *cobra.Command, _ []string) error { return printVersion(stdout) },
	})

	return root.ExecuteContext(ctx)
}

func runCommand(stdout, stderr io.Writer) *cobra.Command {
	var (
		flags   []string
		timeout time.Duration
		wire    bool
		address string
		host    hostFlags
	)

	cmd := &cobra.Command{
		Use:   "run <path>",
		Short: "Run an FQL source file and print its JSON result",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if timeout < 0 {
				return errors.New("--timeout must be zero or positive")
			}
			if cmd.Flags().Changed("wire-addr") && !wire {
				return errors.New("--wire-addr requires --wire")
			}
			if err := host.validate(); err != nil {
				return err
			}

			params, err := parseParams(flags)
			if err != nil {
				return err
			}

			var result []byte
			err = withEngine(stderr, host.config(), func(engine *ferret.Engine) error {
				run := func(ctx context.Context) error {
					if timeout > 0 {
						var cancel context.CancelFunc
						ctx, cancel = context.WithTimeout(ctx, timeout)
						defer cancel()
					}

					var runErr error
					result, runErr = runtime.RunFile(ctx, engine, args[0], params)
					return runErr
				}

				if wire {
					return hostWire(cmd.Context(), engine, stderr, address, run)
				}

				return run(cmd.Context())
			})
			if err != nil {
				return err
			}

			line := append(result, '\n')
			written, err := stdout.Write(line)
			if err != nil {
				return fmt.Errorf("write JSON result: %w", err)
			}
			if written != len(line) {
				return fmt.Errorf("write JSON result: %w", io.ErrShortWrite)
			}

			return nil
		},
	}
	cmd.Flags().StringArrayVar(&flags, "param", nil, "Set a parameter with key=value (repeatable)")
	cmd.Flags().DurationVar(&timeout, "timeout", 0, "Set a local execution timeout (for example 10s)")
	cmd.Flags().BoolVar(&wire, "wire", false, "Expose this runtime to a local Wire client during execution")
	cmd.Flags().StringVar(&address, "wire-addr", runtime.DefaultWireAddress, "Wire loopback listener address")
	host.register(cmd)

	return cmd
}

func serveCommand(stderr io.Writer) *cobra.Command {
	var (
		address string
		host    hostFlags
	)
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Expose the embedded runtime to local Wire clients",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := host.validate(); err != nil {
				return err
			}

			return withEngine(stderr, host.config(), func(engine *ferret.Engine) error {
				return hostWire(cmd.Context(), engine, stderr, address, nil)
			})
		},
	}
	cmd.Flags().StringVar(&address, "wire-addr", runtime.DefaultWireAddress, "Wire loopback listener address")
	host.register(cmd)

	return cmd
}

// withEngine builds one host for the whole command. Local and Wire sessions
// therefore share the same network policy and HTML drivers.
func withEngine(log io.Writer, config runtime.Config, use func(*ferret.Engine) error) (err error) {
	root, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("find the working directory: %w", err)
	}

	host, err := runtime.New(root, log, config)
	if err != nil {
		return fmt.Errorf("create Ferret engine: %w", err)
	}
	defer func() {
		if closeErr := host.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close Ferret engine: %w", closeErr))
		}
	}()

	return use(host.Engine)
}

func hostWire(ctx context.Context, engine *ferret.Engine, stderr io.Writer, address string, run func(context.Context) error) error {
	version, err := runtime.CoreVersion()
	if err != nil {
		return err
	}

	return runtime.WithWire(ctx, engine, version, address, func(effective string) error {
		_, err := fmt.Fprintln(stderr, "Wire listening on", effective)
		return err
	}, run)
}

func printVersion(stdout io.Writer) error {
	version, err := runtime.CoreVersion()
	if err != nil {
		return err
	}

	_, err = fmt.Fprintln(stdout, "Ferret Core", version)
	return err
}

type lockedWriter struct {
	mu     sync.Mutex
	writer io.Writer
}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writer.Write(p)
}
