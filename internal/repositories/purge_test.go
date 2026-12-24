package repositories

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// MODREPO-PURGE: the purge's statements, recorded by a driver that runs nothing (no database)

type recorder struct{ log []string }

func (r *recorder) Connect(context.Context) (driver.Conn, error) { return r, nil }
func (r *recorder) Driver() driver.Driver                        { return nil }
func (r *recorder) Prepare(string) (driver.Stmt, error)          { return nil, driver.ErrSkip }
func (r *recorder) Close() error                                 { return nil }
func (r *recorder) Begin() (driver.Tx, error)                    { r.log = append(r.log, "BEGIN"); return r, nil }
func (r *recorder) Commit() error                                { r.log = append(r.log, "COMMIT"); return nil }
func (r *recorder) Rollback() error                              { r.log = append(r.log, "ROLLBACK"); return nil }

func (r *recorder) ExecContext(_ context.Context, q string, _ []driver.NamedValue) (driver.Result, error) {
	r.log = append(r.log, q)
	return driver.RowsAffected(1), nil
}

func (r *recorder) QueryContext(_ context.Context, q string, _ []driver.NamedValue) (driver.Rows, error) {
	r.log = append(r.log, q)
	return noRows{}, nil
}

type noRows struct{}

func (noRows) Columns() []string         { return []string{"id"} }
func (noRows) Close() error              { return nil }
func (noRows) Next([]driver.Value) error { return io.EOF }

func recordingDB(t *testing.T) (*gorm.DB, *recorder) {
	t.Helper()
	rec := &recorder{}
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sql.OpenDB(rec), SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	return db, rec
}

func TestPurgeModuleDeletesItsRowsForReal(t *testing.T) {
	db, rec := recordingDB(t)
	if err := NewModuleRepository(db, nil).Purge(7); err != nil {
		t.Fatal(err)
	}
	const releases = "(SELECT id FROM module_releases WHERE module_id = ?)"
	want := []string{
		"BEGIN",
		"DELETE FROM release_statistics WHERE release_id IN " + releases,
		"DELETE FROM release_keywords WHERE module_release_id IN " + releases,
		"DELETE FROM module_releases WHERE module_id = ?",
		"DELETE FROM module_keywords WHERE module_id = ?",
		"DELETE FROM modules WHERE id = ?",
		"COMMIT",
	}
	if !slices.Equal(rec.log, want) {
		t.Errorf("statements:\n%s\nwant:\n%s", strings.Join(rec.log, "\n"), strings.Join(want, "\n"))
	}
}

func TestPurgeOwnerDeletesTheRowForReal(t *testing.T) {
	db, rec := recordingDB(t)
	if err := NewModuleOwnerRepository(db).Purge(4); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(rec.log, "\n")
	if !strings.Contains(all, "DELETE FROM `module_owners`") || strings.Contains(all, "UPDATE") {
		t.Errorf("owner purge: want a DELETE, no soft delete:\n%s", all)
	}
}

func TestPurgeReadsSeeSoftDeletedRows(t *testing.T) {
	db, rec := recordingDB(t)
	if _, err := NewModuleRepository(db, nil).FindAllByOwner(&models.ModuleOwner{}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewReleaseRepository(db).GetModuleReleasesWithDeleted(7); err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(rec.log, "\n"); len(rec.log) != 2 || strings.Contains(all, "deleted_at") {
		t.Errorf("want two reads with no deleted_at filter:\n%s", all)
	}
}
