package migrator

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"v/internal/database"
)

type record struct {
	ID   int
	Name string
	Data []byte
}
type missing struct{ ID int }

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { pool.Close() })
	return db
}
func TestMigrationSafety(t *testing.T) {
	ctx := context.Background()
	src, tgt := openDB(t), openDB(t)
	if err := src.AutoMigrate(&record{}); err != nil {
		t.Fatal(err)
	}
	rows := []record{{1, "one", []byte{0, 1}}, {2, "two", nil}, {42, "three", nil}}
	if err := src.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := Migrate(ctx, src, src, []any{&record{}}, 2); err == nil {
		t.Fatal("accepted source as target")
	}
	if r, err := Migrate(ctx, src, tgt, []any{&record{}, &missing{}}, 2); err == nil || r != nil {
		t.Fatal("partial success")
	}
	var count int64
	if err := tgt.Model(&record{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatal("rollback failed", count, err)
	}
	dst := openDB(t)
	r, err := Migrate(ctx, src, dst, []any{&record{}}, 2)
	if err != nil || r.TotalRows != 3 {
		t.Fatal(r, err)
	}
	if _, err := Migrate(ctx, src, dst, []any{&record{}}, 1); err == nil {
		t.Fatal("overwrote populated target")
	}
	var copied []record
	if err := dst.Order("id").Find(&copied).Error; err != nil || len(copied) != 3 || copied[2].ID != 42 || string(copied[0].Data) != string(rows[0].Data) {
		t.Fatal(copied, err)
	}
}

func TestMigrationPanelModels(t *testing.T) {
	src, err := database.New(&database.Config{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "source.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	if err := src.AutoMigrate(); err != nil {
		t.Fatal(err)
	}
	models := database.AllModels()
	r, err := Migrate(context.Background(), src.DB(), openDB(t), models, 3)
	if err != nil || r.TableCount != len(models) {
		t.Fatal(r, err)
	}
}

func TestRejectBrokenSourceBeforeCreatingTargetTables(t *testing.T) {
	src, dst := openDB(t), openDB(t)
	if err := src.Exec("CREATE TABLE users(id INTEGER PRIMARY KEY); CREATE TABLE records(id INTEGER PRIMARY KEY REFERENCES users(id)); INSERT INTO records(id) VALUES(8)").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := Migrate(context.Background(), src, dst, []any{&record{}}, 4); err == nil {
		t.Fatal("copied an orphan")
	}
	if dst.Migrator().HasTable(&record{}) {
		t.Fatal("modified target before preflight")
	}
}
