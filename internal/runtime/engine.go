// Package runtime composes the Ferret engine and owns execution lifetimes.
package runtime

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"runtime/debug"

	archivemodule "github.com/MontFerret/contrib/modules/archive"
	csvmodule "github.com/MontFerret/contrib/modules/csv"
	pdfmodule "github.com/MontFerret/contrib/modules/document/pdf"
	xlsxmodule "github.com/MontFerret/contrib/modules/document/xlsx"
	tomlmodule "github.com/MontFerret/contrib/modules/toml"
	xmlmodule "github.com/MontFerret/contrib/modules/xml"
	yamlmodule "github.com/MontFerret/contrib/modules/yaml"
	"github.com/MontFerret/ferret/v2"
	value "github.com/MontFerret/ferret/v2/pkg/runtime"
)

const coreModule = "github.com/MontFerret/ferret/v2"

// New constructs the application engine. The caller closes it after all local
// and Wire work has settled. Extra options let tests observe Native lifecycle.
func New(root string, log io.Writer, options ...ferret.Option) (*ferret.Engine, error) {
	config := []ferret.Option{
		// Native Ferret supplies the full standard library by default.
		ferret.WithFSRoot(filesystemRoot(root)),
		ferret.WithFSReadOnly(),
		ferret.WithLog(log),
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
		),
		ferret.WithFunctionsRegistrar(func(ns value.Namespace) {
			ns.Namespace("demo").Function().A1().Add("greet", greet)
		}),
	}

	return ferret.New(append(config, options...)...)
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
