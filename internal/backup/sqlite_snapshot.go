package backup

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/glebarez/go-sqlite"
)

var sqliteSnapshotMu sync.Mutex

// CreateSQLiteSnapshot writes a transactionally consistent SQLite snapshot.
// VACUUM INTO reads through SQLite itself, so committed rows that are still in
// the WAL are included. The completed file is published atomically only after
// SQLite's integrity check succeeds.
func CreateSQLiteSnapshot(ctx context.Context, sourcePath, destinationPath string) error {
	return snapshot(ctx, sourcePath, destinationPath, true)
}

// CreateRecoverySnapshot preserves the original data even when a legacy
// relationship is broken. This file is not advertised as a verified backup.
func CreateRecoverySnapshot(ctx context.Context, sourcePath, destinationPath string) error {
	return snapshot(ctx, sourcePath, destinationPath, false)
}

type ReferenceError struct{ Count int }

func (e *ReferenceError) Error() string {
	if e.Count < 0 {
		return "外键定义或校验异常，无法确认备份关联完整性"
	}
	return fmt.Sprintf("发现 %d 条关联异常，备份未通过校验，原库未修改", e.Count)
}
func snapshot(ctx context.Context, sourcePath, destinationPath string, checkReferences bool) error {
	sqliteSnapshotMu.Lock()
	defer sqliteSnapshotMu.Unlock()

	sourceAbs, err := filepath.Abs(strings.TrimSpace(sourcePath))
	if err != nil {
		return fmt.Errorf("resolve source path: %w", err)
	}
	destinationAbs, err := filepath.Abs(strings.TrimSpace(destinationPath))
	if err != nil {
		return fmt.Errorf("resolve destination path: %w", err)
	}
	if sourceAbs == destinationAbs {
		return fmt.Errorf("source and destination paths must differ")
	}
	if info, statErr := os.Stat(sourceAbs); statErr != nil {
		return fmt.Errorf("stat source database: %w", statErr)
	} else if !info.Mode().IsRegular() {
		return fmt.Errorf("source database is not a regular file")
	}

	backupDir := filepath.Dir(destinationAbs)
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}
	if err := os.Chmod(backupDir, 0o700); err != nil {
		return fmt.Errorf("secure backup directory: %w", err)
	}

	tmp, err := os.CreateTemp(backupDir, ".vpanel-snapshot-*.db")
	if err != nil {
		return fmt.Errorf("create temporary snapshot: %w", err)
	}
	tmpPath := tmp.Name()
	if closeErr := tmp.Close(); closeErr != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temporary snapshot: %w", closeErr)
	}
	// VACUUM INTO requires a destination that does not yet exist.
	if err := os.Remove(tmpPath); err != nil {
		return fmt.Errorf("prepare temporary snapshot: %w", err)
	}
	defer os.Remove(tmpPath)

	sourceDB, err := sql.Open("sqlite", sqliteFileDSN(sourceAbs, false))
	if err != nil {
		return fmt.Errorf("open source database: %w", err)
	}
	sourceDB.SetMaxOpenConns(1)
	defer sourceDB.Close()

	if _, err := sourceDB.ExecContext(ctx, "VACUUM INTO "+quoteSQLiteString(tmpPath)); err != nil {
		return fmt.Errorf("create SQLite snapshot: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return fmt.Errorf("secure snapshot: %w", err)
	}
	if err := verifySQLiteSnapshot(ctx, tmpPath, checkReferences); err != nil {
		return err
	}

	snapshotFile, err := os.Open(tmpPath)
	if err != nil {
		return fmt.Errorf("open snapshot for sync: %w", err)
	}
	if err := snapshotFile.Sync(); err != nil {
		_ = snapshotFile.Close()
		return fmt.Errorf("sync snapshot: %w", err)
	}
	if err := snapshotFile.Close(); err != nil {
		return fmt.Errorf("close snapshot: %w", err)
	}

	if _, err := os.Stat(destinationAbs); err == nil {
		return fmt.Errorf("backup destination already exists")
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat backup destination: %w", err)
	}
	if err := os.Rename(tmpPath, destinationAbs); err != nil {
		return fmt.Errorf("publish snapshot: %w", err)
	}
	if checkReferences {
		if err := os.WriteFile(destinationAbs+".verified", []byte("integrity_check foreign_key_check\n"), 0600); err != nil {
			return fmt.Errorf("write backup receipt: %w", err)
		}
	}
	dir, err := os.Open(backupDir)
	if err != nil {
		return fmt.Errorf("open backup directory for sync: %w", err)
	}
	syncErr := dir.Sync()
	closeErr := dir.Close()
	if syncErr != nil {
		return fmt.Errorf("sync backup directory: %w", syncErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close backup directory: %w", closeErr)
	}
	return nil
}

func verifySQLiteSnapshot(ctx context.Context, path string, checkReferences bool) error {
	db, err := sql.Open("sqlite", sqliteFileDSN(path, true))
	if err != nil {
		return fmt.Errorf("open snapshot for verification: %w", err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()

	var result string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return fmt.Errorf("verify snapshot: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(result), "ok") {
		return fmt.Errorf("snapshot integrity check failed: %s", result)
	}
	if checkReferences {
		var count int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM pragma_foreign_key_check").Scan(&count); err != nil {
			return &ReferenceError{-1}
		}
		if count > 0 {
			return &ReferenceError{count}
		}
	}
	return nil
}

func sqliteFileDSN(path string, readOnly bool) string {
	u := &url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	query := u.Query()
	query.Set("_pragma", "busy_timeout(10000)")
	if readOnly {
		query.Set("mode", "ro")
	}
	u.RawQuery = query.Encode()
	return u.String()
}

func quoteSQLiteString(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func LastVerified(dbPath string) string {
	dir := filepath.Join(filepath.Dir(dbPath), "backups")
	list, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var last time.Time
	for _, entry := range list {
		name := entry.Name()
		if !strings.HasPrefix(name, "vpanel_db_") || !strings.HasSuffix(name, ".db.verified") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || !info.ModTime().After(last) {
			continue
		}
		snap, err := os.Lstat(filepath.Join(dir, strings.TrimSuffix(name, ".verified")))
		if err == nil && snap.Mode().IsRegular() && snap.Size() > 0 && !snap.ModTime().After(info.ModTime()) {
			last = info.ModTime()
		}
	}
	if last.IsZero() {
		return ""
	}
	return last.Format(time.RFC3339)
}
func RetentionDays() int {
	n, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("VPANEL_BACKUP_RETENTION_DAYS")))
	if n > 0 {
		return n
	}
	return 14
}
