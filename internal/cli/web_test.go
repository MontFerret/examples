package cli

import (
	"strings"
	"testing"

	"github.com/MontFerret/examples/internal/fixture"
)

// startFixtures serves the shared fixture website on an ephemeral loopback
// port for the duration of the test.
func startFixtures(t *testing.T) *fixture.Server {
	t.Helper()
	server, err := fixture.Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})

	return server
}

// webArgs opens loopback for the fixture server and passes its URL as @base.
func webArgs(server *fixture.Server, args ...string) []string {
	return append([]string{"--allow-loopback", "--param", "base=" + server.URL()}, args...)
}

// webCase runs one example against a fresh request log. BASE in want stands
// for the fixture URL. check, when set, inspects the requests the example made.
type webCase struct {
	file  string
	args  []string
	want  string
	check func(t *testing.T, server *fixture.Server)
}

func runWebExamples(t *testing.T, server *fixture.Server, cases []webCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			server.Reset()
			want := strings.ReplaceAll(tc.want, "BASE", server.URL())
			runExamples(t, []exampleCase{{tc.file, webArgs(server, tc.args...), want}})
			if tc.check != nil && !t.Failed() {
				tc.check(t, server)
			}
		})
	}
}

// expectHits fails when path was not requested exactly want times.
func expectHits(t *testing.T, server *fixture.Server, path string, want int) {
	t.Helper()
	if got := server.Hits(path); got != want {
		t.Errorf("%s requested %d times, want %d (paths: %v)", path, got, want, server.Paths())
	}
}
