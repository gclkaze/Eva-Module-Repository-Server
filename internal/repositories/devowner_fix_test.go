package repositories

import (
	"strings"
	"testing"
)

// The dry run of fix-developer-owners only reads; the real run updates the links and the releases.
func TestFixDeveloperOwnersDryRunOnlyReads(t *testing.T) {
	for _, dryRun := range []bool{true, false} {
		db, rec := recordingDB(t)
		// the recording driver answers no rows, so the counts stay 0
		if _, err := NewDeveloperModuleOwnerRepository(db).FixDeveloperOwners(dryRun); err != nil {
			t.Fatal(err)
		}
		updates := 0
		for _, q := range rec.log {
			if strings.HasPrefix(q, "UPDATE ") {
				updates++
			}
		}
		if want := map[bool]int{true: 0, false: 2}[dryRun]; updates != want {
			t.Errorf("dry run %v: %d updates, want %d:\n%s", dryRun, updates, want, strings.Join(rec.log, "\n"))
		}
	}
}
