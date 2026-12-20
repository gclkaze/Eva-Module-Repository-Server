package handlers

import (
	"net/http"
	"os"
	"testing"
)

// S10: the size of a release's dist.tar.gz is recorded when it is built (at suggest) and the public release shows it as size.
func TestAcceptedReleaseShowsDistSize(t *testing.T) {
	e := newIntegrityEnv(t, nil)
	if code := e.suggest(t, "1.0.0"); code != http.StatusOK {
		t.Fatalf("suggest: status %d, want 200", code)
	}
	if code := e.accept(t, "1"); code != http.StatusOK {
		t.Fatalf("accept: status %d, want 200", code)
	}

	dists := e.distFiles()
	if len(dists) != 1 {
		t.Fatalf("%d dist.tar.gz files after accept, want 1", len(dists))
	}
	info, err := os.Stat(dists[0])
	if err != nil {
		t.Fatal(err)
	}

	_, body := get(t, e.router, "/api/releases/1/release/1")
	if got := body["value"].(map[string]any)["size"]; got != float64(info.Size()) {
		t.Errorf("public release size = %v, want %d (the dist.tar.gz bytes)", got, info.Size())
	}
}
