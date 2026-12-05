package cli

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/MontFerret/examples/internal/runtime"
)

// hostFlags are the engine capabilities shared by run and serve.
type hostFlags struct {
	allowLoopback  bool
	cdp            string
	browserOrigins []string
}

func (f *hostFlags) register(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&f.allowLoopback, "allow-loopback", false, "Let HTTP, REST and static HTML requests reach 127.0.0.1 and ::1")
	cmd.Flags().StringVar(&f.cdp, "cdp", "", "Register the cdp HTML driver for a dedicated browser endpoint (for example http://127.0.0.1:9222)")
	cmd.Flags().StringArrayVar(&f.browserOrigins, "browser-origin", nil, "Restrict the cdp driver to this origin (repeatable)")
}

func (f *hostFlags) config() runtime.Config {
	return runtime.Config{
		AllowLoopback:  f.allowLoopback,
		CDPAddress:     f.cdp,
		BrowserOrigins: f.browserOrigins,
	}
}

func (f *hostFlags) validate() error {
	if len(f.browserOrigins) > 0 && f.cdp == "" {
		return errors.New("--browser-origin requires --cdp")
	}

	return nil
}
