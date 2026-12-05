package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestStarterExamples(t *testing.T) {
	runExamples(t, []exampleCase{
		{"basics/hello.fql", nil, `"Hello, world!"`},
		{"basics/parameters.fql", []string{"--param", "name=Ada"}, `{"name":"Ada","greeting":"Hello, Ada!"}`},
		{"data/filter.fql", nil, `[{"item":"Pencil","price":2},{"item":"Notebook","price":8}]`},
		{"data/group.fql", nil, `[{"region":"North","total":15},{"region":"South","total":8}]`},
		{"data/csv/main.fql", nil, `[{"item":"Notebook","quantity":12},{"item":"Pencil","quantity":30}]`},
		{"advanced/host-function.fql", nil, `"Hello, Ferret!"`},
	})
}

// exampleTimeout bounds each example run, including compilation. Larger
// examples compile in about 0.5s, and several times slower under -race on CI.
const exampleTimeout = "15s"

// exampleCase runs a committed example with its documented parameters and
// compares the result with an independently written JSON value.
type exampleCase struct {
	file string
	args []string
	want string
}

func runExamples(t *testing.T, cases []exampleCase) {
	t.Helper()
	const examples = "../../examples"
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			path := filepath.Join(examples, tc.file)
			args := append([]string{"run", path, "--timeout", exampleTimeout}, tc.args...)
			if err := Execute(t.Context(), args, &stdout, &stderr); err != nil {
				t.Fatal(err)
			}

			assertJSON(t, stdout.String(), tc.want)
			if !strings.HasSuffix(stdout.String(), "\n") || stderr.Len() != 0 {
				t.Fatalf("stdout = %q, stderr = %q", stdout.String(), stderr.String())
			}
		})
	}
}

// failingExampleCase runs a committed example with inputs that must fail and
// checks that the error names the cause and that no result is printed.
type failingExampleCase struct {
	file     string
	args     []string
	contains []string
}

func runFailingExamples(t *testing.T, cases []failingExampleCase) {
	t.Helper()
	const examples = "../../examples"
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			var stdout bytes.Buffer
			path := filepath.Join(examples, tc.file)
			args := append([]string{"run", path, "--timeout", exampleTimeout}, tc.args...)
			err := Execute(t.Context(), args, &stdout, io.Discard)
			if err == nil || stdout.Len() != 0 {
				t.Fatalf("error = %v, stdout = %q", err, stdout.String())
			}
			for _, part := range tc.contains {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("expected %q in %v", part, err)
				}
			}
		})
	}
}

func TestRunParameters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "parameters.fql")
	code := `return [@number, @object, @flag, @empty, @replaced, @raw, @nilValue, @quoted]`
	if err := os.WriteFile(path, []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	args := []string{"run", path,
		"--param", "number=12", "--param", ` object ={"nested":[1,2]}`,
		"--param", "flag:true", "--param", "empty=", "--param", "replaced=old",
		"--param", "raw=a=b:c", "--param", "replaced=new", "--param", "nilValue=null",
		"--param", `quoted="123"`,
	}
	var stdout bytes.Buffer
	if err := Execute(t.Context(), args, &stdout, io.Discard); err != nil {
		t.Fatal(err)
	}
	assertJSON(t, stdout.String(), `[12,{"nested":[1,2]},true,"","new","a=b:c",null,"123"]`)
}

func TestRunFailures(t *testing.T) {
	dir := t.TempDir()
	compilePath := filepath.Join(dir, "compile.fql")
	runtimePath := filepath.Join(dir, "runtime.fql")
	for path, text := range map[string]string{
		compilePath: "return [1,,2]\n",
		runtimePath: "return demo::greet(12)\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name     string
		args     []string
		contains []string
	}{
		{"missing argument", []string{"run"}, []string{"accepts 1 arg"}},
		{"missing source", []string{"run", filepath.Join(dir, "absent.fql")}, []string{"absent.fql"}},
		{"directory", []string{"run", dir}, []string{"expected a regular file"}},
		{"invalid parameter", []string{"run", runtimePath, "--param", "broken"}, []string{"expected key=value"}},
		{"empty key", []string{"run", runtimePath, "--param", " =1"}, []string{"nonempty key"}},
		{"negative timeout", []string{"run", runtimePath, "--timeout=-1s"}, []string{"--timeout must be zero or positive"}},
		{"wire address without wire", []string{"run", runtimePath, "--wire-addr", "localhost:0"}, []string{"--wire-addr requires --wire"}},
		{"compile", []string{"run", compilePath}, []string{compilePath, "return [1,,2]", "^"}},
		{"terminal execution", []string{"run", runtimePath}, []string{runtimePath, "invalid argument type", "demo::greet(12)", "^"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout bytes.Buffer
			err := Execute(t.Context(), tc.args, &stdout, io.Discard)
			if err == nil || stdout.Len() != 0 {
				t.Fatalf("failure = %v, stdout = %q", err, stdout.String())
			}
			for _, part := range tc.contains {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("expected %q in %v", part, err)
				}
			}
		})
	}
}

func TestLocalDeadline(t *testing.T) {
	var stdout bytes.Buffer
	args := []string{"run", "../runtime/testdata/wait.fql", "--timeout", "50ms"}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	err := Execute(ctx, args, &stdout, io.Discard)
	if !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil || stdout.Len() != 0 {
		t.Fatalf("run error = %v, parent context error = %v, stdout = %q", err, ctx.Err(), stdout.String())
	}
}

func TestOutputWriterFailure(t *testing.T) {
	failure := errors.New("output unavailable")
	args := []string{"run", "../../examples/basics/hello.fql"}
	for _, want := range []error{failure, io.ErrShortWrite} {
		writer := failingWriter{err: failure}
		if want == io.ErrShortWrite {
			writer.err = nil
		}
		if err := Execute(t.Context(), args, writer, io.Discard); !errors.Is(err, want) {
			t.Errorf("write error = %v, want %v", err, want)
		}
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func assertJSON(t *testing.T, got, want string) {
	t.Helper()
	var actual, expected any
	if err := json.Unmarshal([]byte(got), &actual); err != nil {
		t.Fatalf("invalid result JSON %q: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("JSON = %s, want %s", got, want)
	}
}
