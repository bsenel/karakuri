package command

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// One large event is printed whole and does not end the stream with an error.
func TestStreamSSEPrintsALongLine(t *testing.T) {
	long := strings.Repeat("x", 100_000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("data: " + long + "\n"))
	}))
	defer srv.Close()

	out, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	old := os.Stdout
	os.Stdout = out
	err = streamSSE(srv.URL, "", "obj-1")
	os.Stdout = old
	if err != nil {
		t.Fatalf("streamSSE: %v", err)
	}
	printed, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(printed), long+"\n") {
		t.Errorf("printed %d bytes, want the whole line of %d", len(printed), len(long))
	}
}
