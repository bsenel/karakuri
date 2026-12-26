package command

import (
	"path/filepath"
	"strings"
	"testing"
)

// An empty filtered audit list names the filters that were given, and an empty
// unfiltered one reads as before. The json format gets no line.
func TestAuditEmptyListNamesTheFilters(t *testing.T) {
	const drop = " Drop a filter to see more, or all of them: krk audit\n"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "No audit entries.\n"},
		{[]string{"--limit", "5"}, "No audit entries.\n"},
		{[]string{"--violations-only=false"}, "No audit entries.\n"},
		{[]string{"--violations-only"}, "No audit entries match --violations-only." + drop},
		{[]string{"--bounds-violation=false"}, "No audit entries match --bounds-violation=false." + drop},
		{[]string{"--kind", "stop", "--since", "2026-10-01T00:00:00Z"}, "No audit entries match --kind stop --since 2026-10-01T00:00:00Z." + drop},
		{[]string{"--objective", "o1", "--agent", "a1", "--provider", "p", "--model", "m", "--template", "t"},
			"No audit entries match --objective o1 --agent a1 --provider p --model m --template t." + drop},
	} {
		_, apiURL := startAuditServer(t)
		for _, format := range []string{"pretty", "json"} {
			want := ""
			if format == "pretty" {
				want = tc.want
			}
			stdout, stderr, err := runKrkStreams(t, append([]string{"--api-url", apiURL, "--output", format, "audit"}, tc.args...)...)
			if err != nil {
				t.Fatalf("krk audit %v: %v", tc.args, err)
			}
			if stderr != want {
				t.Errorf("krk --output %s audit %v stderr = %q, want %q", format, tc.args, stderr, want)
			}
			if format == "json" && stdout != "[]\n" {
				t.Errorf("krk --output json audit %v stdout = %q, want %q", tc.args, stdout, "[]\n")
			}
		}
	}
}

// export --out says which file it wrote, before the digest, in the pretty
// format only; a failed write says what to check.
func TestAuditExportSaysWhichFileItWrote(t *testing.T) {
	_, apiURL := startExportServer(t, 200)
	out := filepath.Join(t.TempDir(), "export.json")
	window := []string{"audit", "export", "--from", exportFrom, "--to", exportTo}

	for format, want := range map[string]string{
		"pretty": "audit export written to " + out + "\n" + exportDigest() + "\n",
		"json":   exportDigest() + "\n",
	} {
		args := append([]string{"--api-url", apiURL, "--output", format}, window...)
		stdout, stderr, err := runKrkSplit(append(args, "--out", out)...)
		if err != nil {
			t.Fatalf("krk audit export --out: %v", err)
		}
		if stdout != "" || stderr != want {
			t.Errorf("--output %s: stdout = %q, stderr = %q, want nothing and %q", format, stdout, stderr, want)
		}
	}

	missing := filepath.Join(t.TempDir(), "no-such-dir", "export.json")
	args := append([]string{"--api-url", apiURL}, window...)
	_, stderr, err := runKrkSplit(append(args, "--out", missing)...)
	if err == nil {
		t.Fatal("writing into a missing directory succeeded, want an error")
	}
	for _, want := range []string{missing, "no such file or directory", "Check that the directory of --out exists"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not say %q", err, want)
		}
	}
	if strings.Contains(stderr, "written to") {
		t.Errorf("stderr %q claims a file was written", stderr)
	}
}
