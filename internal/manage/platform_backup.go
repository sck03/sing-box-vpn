package manage

import (
	"context"
	"database/sql"
	"errors"
	"github.com/sck03/sing-box-vpn/internal/accounting"
	"github.com/sck03/sing-box-vpn/internal/adminauth"
	"github.com/sck03/sing-box-vpn/internal/backuparchive"
	"github.com/sck03/sing-box-vpn/internal/controlstore"
	"github.com/sck03/sing-box-vpn/internal/database"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"time"
)

const maxPlatformBackup = backuparchive.MaxArchive

// Binary multipart upload plus a bounded metadata envelope.
const maxPlatformBackupRequest = maxPlatformBackup + (16 << 10)

type platformBackup = backuparchive.Archive

func (s *PlatformService) BackupTo(ctx context.Context, out io.Writer, password []byte) error {
	if len(password) < 12 || len(password) > 1024 {
		return errors.New("backup password must contain 12–1024 bytes")
	}
	stage, err := os.MkdirTemp(s.Root, ".backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	snapshot := filepath.Join(stage, "snapshot.db")
	files := map[string]string{}
	// Publication and snapshot capture share a lock; encryption and download do
	// not hold it. The SQL snapshot and all referenced pairs form one generation.
	err = withStartupLock(ctx, s.Root, func() error {
		return s.captureBackup(ctx, stage, snapshot, files)
	})
	if err != nil {
		return err
	}
	return backuparchive.Write(ctx, out, password, backuparchive.Manifest{Root: s.Root, Created: time.Now().UTC()}, snapshot, files)
}

func (s *PlatformService) captureBackup(ctx context.Context, stage, snapshot string, files map[string]string) error {
	db, err := database.Open(filepath.Join(s.Root, database.Filename))
	if err != nil {
		return err
	}
	defer db.Close()
	// VACUUM INTO obtains a transactionally consistent online snapshot including
	// outstanding quota reservations; it never copies a live WAL file piecemeal.
	if _, err = db.ExecContext(ctx, `VACUUM INTO ?`, snapshot); err != nil {
		return err
	}
	copyDB, err := database.Open(snapshot)
	if err != nil {
		return err
	}
	defer copyDB.Close()
	var desired, applied []byte
	if err = copyDB.QueryRowContext(ctx, `SELECT desired,applied FROM control_state WHERE id=1`).Scan(&desired, &applied); err != nil {
		return err
	}
	for _, raw := range [][]byte{desired, applied} {
		c, e := decodePlatform(raw)
		if e != nil {
			return e
		}
		pending := pendingCertificatePaths(c)
		for _, path := range certificatePaths(c) {
			rel, e := filepath.Rel(s.Root, path)
			if e != nil || !filepath.IsLocal(rel) {
				return errors.New("backup requires certificate files inside the managed root")
			}
			rel = filepath.ToSlash(rel)
			if _, ok := files[rel]; ok {
				continue
			}
			value, e := readLimitedRegularFile(path, 1<<20)
			if errors.Is(e, os.ErrNotExist) && pending[path] {
				continue
			}
			if e != nil {
				return e
			}
			if len(value) > backuparchive.MaxFile || len(files) >= backuparchive.MaxFiles {
				return errors.New("certificate backup budget exceeded")
			}
			staged := filepath.Join(stage, "files", filepath.FromSlash(rel))
			if e = AtomicBytes(staged, value, 0600); e != nil {
				return e
			}
			files[rel] = staged
		}
		if err = validateBackupPairs(c, s.Root, files); err != nil {
			return err
		}
	}
	return nil
}

func inspectBackupDatabase(ctx context.Context, path, source string) (PlatformConfig, Object, error) {
	if err := atomicCopy(path, source); err != nil {
		return PlatformConfig{}, nil, err
	}
	db, err := database.Open(path)
	if err != nil {
		return PlatformConfig{}, nil, err
	}
	defer db.Close()
	var check string
	if err = db.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&check); err != nil || check != "ok" {
		return PlatformConfig{}, nil, errors.New("backup database integrity check failed")
	}
	// Compare to this release's schema before executing any restored SQL writes.
	// Views, triggers, virtual tables and modified constraints are not imported.
	expectedPath := filepath.Join(filepath.Dir(path), "expected-schema.db")
	control, err := controlstore.Open(expectedPath)
	if err != nil {
		return PlatformConfig{}, nil, err
	}
	control.Close()
	auth, err := adminauth.Open(expectedPath)
	if err != nil {
		return PlatformConfig{}, nil, err
	}
	auth.Close()
	accounts, err := accounting.Open(expectedPath)
	if err != nil {
		return PlatformConfig{}, nil, err
	}
	accounts.Close()
	expected, err := database.Open(expectedPath)
	if err != nil {
		return PlatformConfig{}, nil, err
	}
	defer expected.Close()
	readSchema := func(d *sql.DB) ([]string, error) {
		rows, e := d.QueryContext(ctx, `SELECT type||':'||name||':'||COALESCE(sql,'') FROM sqlite_schema ORDER BY type,name`)
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		result := []string{}
		for rows.Next() {
			var value string
			if e = rows.Scan(&value); e != nil {
				return nil, e
			}
			result = append(result, value)
		}
		return result, rows.Err()
	}
	wanted, err := readSchema(expected)
	if err != nil {
		return PlatformConfig{}, nil, err
	}
	actual, err := readSchema(db)
	if err != nil || !reflect.DeepEqual(actual, wanted) {
		return PlatformConfig{}, nil, errors.New("backup database schema does not match this release")
	}
	var raw []byte
	if err = db.QueryRowContext(ctx, `SELECT applied FROM control_state WHERE id=1`).Scan(&raw); err != nil {
		return PlatformConfig{}, nil, err
	}
	c, err := decodePlatform(raw)
	if err != nil {
		return c, nil, err
	}
	summary := Object{}
	for _, table := range []string{"accounts", "credentials", "download_grants", "administrators", "usage_periods"} {
		var count int
		if err = db.QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&count); err != nil {
			return c, nil, err
		}
		summary[table] = count
	}
	return c, summary, nil
}

// restoreDisasterFrom accepts an empty root; restored proxy users remain disabled
// and download/session tokens revoked until usage has been reconciled.

func restoreDisasterFrom(ctx context.Context, root string, source io.Reader, password []byte, admin, newPassword string) error {
	if entries, err := os.ReadDir(root); err == nil && len(entries) > 0 {
		return errors.New("disaster recovery requires an empty destination")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	b, err := backuparchive.ReadFrom(source, password)
	if err != nil {
		return err
	}
	defer b.Close()
	if err = os.MkdirAll(filepath.Dir(root), 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(root), ".disaster-restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	path := filepath.Join(stage, database.Filename)
	c, _, err := inspectBackupDatabase(ctx, path, b.Database)
	if err != nil {
		return err
	}
	if err = relocateBackup(&c, b, root); err != nil {
		return err
	}
	for name, value := range b.Files {
		if err = atomicCopy(filepath.Join(stage, filepath.FromSlash(name)), value); err != nil {
			return err
		}
	}
	db, err := database.Open(path)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `DELETE FROM admin_sessions; DELETE FROM administrators; UPDATE accounts SET disabled=1,revision=revision+1; UPDATE download_grants SET revoked=1; DELETE FROM control_tasks; DELETE FROM task_requests; DELETE FROM runtime_state; UPDATE credential_publications SET published=0,loaded=0;`)
	if err == nil {
		raw, e := encodePlatform(c)
		err = e
		if err == nil {
			_, err = db.ExecContext(ctx, `UPDATE control_state SET desired=?,applied=?,revision=revision+1,applied_revision=revision+1 WHERE id=1`, raw, raw)
		}
	}
	db.Close()
	if err != nil {
		return err
	}
	auth, err := adminauth.Open(path)
	if err != nil {
		return err
	}
	if err = auth.Bootstrap(ctx, admin, newPassword, false); err != nil {
		auth.Close()
		return err
	}
	if err = auth.Close(); err != nil {
		return err
	}
	if err = AtomicJSON(filepath.Join(stage, "panel.json"), PanelOptions{Listen: "127.0.0.1:2096"}); err != nil {
		return err
	}
	if err = AtomicBytes(filepath.Join(stage, ".platform-v5"), []byte("recovered; reconcile disabled entitlements before activation\n"), 0600); err != nil {
		return err
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(filepath.Join(stage, "expected-schema.db"+suffix))
	}
	// Remove only an empty destination. A concurrent writer prevents publication.
	if err = os.Remove(root); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(stage, root)
}
