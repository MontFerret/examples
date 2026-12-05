// Package runtime composes the Ferret engine and owns execution lifetimes.
package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime/debug"

	archivemodule "github.com/MontFerret/contrib/modules/archive"
	csvmodule "github.com/MontFerret/contrib/modules/csv"
	postgresmodule "github.com/MontFerret/contrib/modules/db/postgres"
	redismodule "github.com/MontFerret/contrib/modules/db/redis"
	sqlitemodule "github.com/MontFerret/contrib/modules/db/sqlite"
	pdfmodule "github.com/MontFerret/contrib/modules/document/pdf"
	xlsxmodule "github.com/MontFerret/contrib/modules/document/xlsx"
	restmodule "github.com/MontFerret/contrib/modules/net/rest"
	tomlmodule "github.com/MontFerret/contrib/modules/toml"
	articlemodule "github.com/MontFerret/contrib/modules/web/article"
	htmlmodule "github.com/MontFerret/contrib/modules/web/html"
	"github.com/MontFerret/contrib/modules/web/html/drivers"
	"github.com/MontFerret/contrib/modules/web/html/drivers/cdp"
	"github.com/MontFerret/contrib/modules/web/html/drivers/memory"
	robotsmodule "github.com/MontFerret/contrib/modules/web/robots"
	sitemapmodule "github.com/MontFerret/contrib/modules/web/sitemap"
	xmlmodule "github.com/MontFerret/contrib/modules/xml"
	yamlmodule "github.com/MontFerret/contrib/modules/yaml"
	"github.com/MontFerret/ferret/v2"
	ferretnet "github.com/MontFerret/ferret/v2/pkg/net"
	ferrethttp "github.com/MontFerret/ferret/v2/pkg/net/http"
	value "github.com/MontFerret/ferret/v2/pkg/runtime"
)

const coreModule = "github.com/MontFerret/ferret/v2"

// Config holds the host capabilities that both local and Wire sessions share.
// The zero value keeps Ferret's default network policy and registers only the
// in-process HTML driver.
type Config struct {
	// AllowLoopback lets HTTP, REST and the memory HTML driver reach 127.0.0.1
	// and ::1. Private and link-local networks stay denied.
	AllowLoopback bool
	// CDPAddress registers the "cdp" HTML driver for a dedicated browser
	// endpoint. Empty means no browser driver is available.
	CDPAddress string
	// BrowserOrigins restricts the CDP driver to these exact origins through
	// browser-wide request interception. Empty means unrestricted.
	BrowserOrigins []string
	// Postgres registers db::postgres. The module dials whatever destination
	// the FQL program names: neither Ferret's network policy nor this host
	// can restrict it, so it stays absent unless the operator opts in.
	Postgres bool
	// Redis registers db::redis under the same rules as Postgres.
	Redis bool
}

// Host owns the engine and the HTML drivers registered in it. The caller
// closes it after all local and Wire work has settled.
type Host struct {
	Engine  *ferret.Engine
	drivers []drivers.Driver
}

// New constructs the application engine. Extra options let tests observe
// Native lifecycle.
func New(root string, log io.Writer, config Config, options ...ferret.Option) (*Host, error) {
	static := memory.New(
		memory.WithCustomTransport(guardedTransport(config.AllowLoopback)),
		// A failed page fetch fails once, so fixture counters and error
		// examples stay deterministic. Retrying belongs in the FQL program.
		memory.WithMaxRetries(0),
	)
	owned := []drivers.Driver{static}
	html := []htmlmodule.Option{htmlmodule.WithDefaultDriver(static)}

	if config.CDPAddress != "" {
		browserOptions := []cdp.Option{cdp.WithAddress(config.CDPAddress)}
		if len(config.BrowserOrigins) > 0 {
			browserOptions = append(browserOptions, cdp.WithAllowedOrigins(config.BrowserOrigins...))
		}
		browser := cdp.New(browserOptions...)
		owned = append(owned, browser)
		html = append(html, htmlmodule.WithDrivers(browser))
	}

	host := &Host{drivers: owned}
	base := []ferret.Option{
		// Native Ferret supplies the full standard library by default.
		ferret.WithFSRoot(filesystemRoot(root)),
		ferret.WithFSReadOnly(),
		ferret.WithLog(log),
		// io::net::http and net::rest share the engine's network policy.
		// Only loopback is opened on request.
		ferret.WithNetworkOptions(ferretnet.WithHTTPPolicies(
			ferrethttp.WithAllowLocalhost(config.AllowLoopback),
		)),
		// Document modules decode bytes from io::fs::read. The archive, xlsx
		// and pdf modules open paths through the same rooted, read-only
		// filesystem, so they need no extra host access.
		ferret.WithModules(
			csvmodule.New(),
			yamlmodule.New(),
			tomlmodule.New(),
			xmlmodule.New(),
			archivemodule.New(),
			xlsxmodule.New(),
			pdfmodule.New(),
			restmodule.New(),
			htmlmodule.New(html...),
			articlemodule.New(),
			robotsmodule.New(),
			sitemapmodule.New(),
			// SQLite runs in process. The module opens file paths through
			// the OS, outside the rooted read-only filesystem, so the host
			// admits only in-memory databases.
			sqlitemodule.New(sqlitemodule.WithMemoryOnly()),
		),
		ferret.WithFunctionsRegistrar(func(ns value.Namespace) {
			ns.Namespace("demo").Function().A1().Add("greet", greet)
		}),
	}

	// Network-backed databases are explicit capabilities. Connection
	// strings arrive as session parameters and are never logged here.
	var databases []ferret.Module
	if config.Postgres {
		databases = append(databases, postgresmodule.New())
	}
	if config.Redis {
		databases = append(databases, redismodule.New())
	}
	if len(databases) > 0 {
		base = append(base, ferret.WithModules(databases...))
	}

	engine, err := ferret.New(append(base, options...)...)
	if err != nil {
		return nil, errors.Join(err, host.closeDrivers())
	}
	host.Engine = engine

	return host, nil
}

// Close releases the engine first, then the drivers it borrowed. The HTML
// module never closes drivers, so the host that created them does.
func (h *Host) Close() error {
	var err error
	if h.Engine != nil {
		err = h.Engine.Close()
	}

	return errors.Join(err, h.closeDrivers())
}

func (h *Host) closeDrivers() error {
	var err error
	for _, driver := range h.drivers {
		if closeErr := driver.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close %s HTML driver: %w", driver.Name(), closeErr))
		}
	}

	return err
}

func greet(ctx context.Context, arg value.Value) (value.Value, error) {
	if err := ctx.Err(); err != nil {
		return value.None, err
	}

	name, err := value.CastArg[value.String](arg, 0)
	if err != nil {
		return value.None, err
	}

	return value.NewString("Hello, " + name.String() + "!"), nil
}

// CoreVersion reports the dependency linked into this executable.
func CoreVersion() (string, error) {
	info, ok := debug.ReadBuildInfo()
	if ok {
		for _, dependency := range info.Deps {
			if dependency.Path != coreModule {
				continue
			}

			if dependency.Replace != nil {
				dependency = dependency.Replace
			}

			if dependency.Path == coreModule && dependency.Version != "" && dependency.Version != "(devel)" {
				return dependency.Version, nil
			}
		}
	}

	return "", fmt.Errorf("build metadata does not identify a published Ferret Core version")
}

// Ferret trims roots. A final dot preserves any trailing space in a real
// directory name while referring to the same directory.
func filesystemRoot(path string) string {
	return path + string(filepath.Separator) + "."
}
