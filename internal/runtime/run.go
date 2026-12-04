package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

// RunFile compiles and executes a source file in a fresh Native session.
// The returned JSON bytes are detached from the execution and safe to use
// after all three handles have been closed.
func RunFile(ctx context.Context, engine *ferret.Engine, path string, params map[string]any) (data []byte, err error) {
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, stage("resolve source path", err)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, stage("read source", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("read source %s: expected a regular file", path)
	}

	src, err := source.Read(path)
	if err != nil {
		return nil, stage("read source", err)
	}

	plan, err := engine.Compile(ctx, src)
	if err != nil {
		return nil, stage("compile "+path, err)
	}
	defer func() { err = errors.Join(err, stage("close plan", plan.Close())) }()

	session, err := plan.NewSession(ctx,
		ferret.WithSessionFSRoot(filesystemRoot(filepath.Dir(path))),
		ferret.WithSessionParams(params),
		ferret.WithOutputContentType("application/json"),
	)
	if err != nil {
		return nil, stage("create session for "+path, err)
	}
	defer func() { err = errors.Join(err, stage("close session", session.Close())) }()

	output, err := session.Run(ctx)
	if err != nil {
		return nil, stage("start "+path, err)
	}
	defer func() {
		// Collect normally observes the same retained cleanup error as Close.
		if closeErr := output.Close(); closeErr != nil && !errors.Is(err, closeErr) {
			err = errors.Join(err, stage("close output", closeErr))
		}
	}()

	content, err := output.Collect(ctx)
	if err != nil {
		return nil, stage("execute "+path, err)
	}
	if content == nil {
		return nil, fmt.Errorf("execute %s: Ferret returned no JSON content", path)
	}

	return content.Data, nil
}
