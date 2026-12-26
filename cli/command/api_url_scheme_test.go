package command

import (
	"io"
	"path/filepath"
	"strings"
	"testing"
)

// An address without a scheme has to be refused as such. It used to come back
// as "unsupported protocol scheme" with "Is the server running?" from a login,
// and as "not logged in" from everything else.
func TestAPIURLWithoutScheme(t *testing.T) {
	t.Setenv("KARAKURI_CREDENTIALS", filepath.Join(t.TempDir(), "credentials.json"))
	t.Cleanup(func() { api = nil })

	run := func(args ...string) error {
		root := NewRoot()
		root.SetArgs(args)
		root.SetIn(strings.NewReader("secret\n"))
		root.SetOut(io.Discard)
		root.SetErr(io.Discard)
		return root.Execute()
	}

	for _, url := range []string{"localhost:1", "127.0.0.1:1", "127.0.0.1/api/v1", "ftp://127.0.0.1:1"} {
		for _, args := range [][]string{
			{"twin", "list"},
			{"audit"},
			{"auth", "login", "--id", "a", "--password-stdin"},
		} {
			err := run(append(args, "--api-url", url)...)
			want := `invalid --api-url "` + url + `": it needs http:// or https:// in front, e.g. http://localhost:8080/api/v1`
			if err == nil || err.Error() != want {
				t.Errorf("%v --api-url %s: error %v, want %q", args, url, err, want)
			}
		}
	}

	// A help-only group prints its help whatever the address is.
	if err := run("twin", "--api-url", "localhost:1"); err != nil {
		t.Errorf("twin: %v", err)
	}
	// version does call a server, but it still prints the CLI's own version,
	// so a bad address does not make it fail.
	if err := run("version", "--api-url", "localhost:1"); err != nil {
		t.Errorf("version: %v", err)
	}
}
