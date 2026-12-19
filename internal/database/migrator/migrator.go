// Package migrator copies a consistent snapshot of managed tables into a new
// database. Schema creation can outlive a failed run (MySQL DDL commits),
// but all data is copied and checked in one transaction before manual cutover.
package migrator

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

// TableResult is the per-table outcome of a migration.
type TableResult struct {
	Table   string `json:"table"`
	Rows    int64  `json:"rows"`
	Skipped bool   `json:"skipped"`
	Error   string `json:"error,omitempty"`
}

// Report summarizes a migration run.
type Report struct {
	Tables     []TableResult `json:"tables"`
	TotalRows  int64         `json:"total_rows"`
	TableCount int           `json:"table_count"`
	Excluded   []string      `json:"excluded_tables,omitempty"`
}

// Foreign keys may be disabled on SQLite, including for old imported data.
// Check inside the same snapshot used by the copy and again before commit.
func checkReferences(db *gorm.DB, side string) error {
	if db.Dialector.Name() != "sqlite" {
		return nil
	}
	var count int64
	if err := db.Raw("SELECT count(*) FROM pragma_foreign_key_check").Row().Scan(&count); err != nil {
		return fmt.Errorf("%s外键检查失败，请检查表结构", side)
	}
	if count > 0 {
		return fmt.Errorf("%s有 %d 条关联异常，请先修复后再迁移", side, count)
	}
	return nil
}

// CheckTarget must run before any schema changes. This also rejects alternate
// connection strings or aliases pointing at the running database.
func CheckTarget(ctx context.Context, tgt *gorm.DB) error {
	tables, err := tgt.WithContext(ctx).Migrator().GetTables()
	if err != nil {
		return fmt.Errorf("无法检查目标库的表，请核对权限")
	}
	for _, name := range tables {
		if tgt.Dialector.Name() == "sqlite" && strings.HasPrefix(name, "sqlite_") {
			continue
		}
		return fmt.Errorf("目标库已有表，请选择新的空库，原数据未覆盖")
	}
	return nil
}

func Migrate(ctx context.Context, src, tgt *gorm.DB, models []any, batchSize int) (*Report, error) {
	if src == nil || tgt == nil || len(models) == 0 {
		return nil, fmt.Errorf("缺少源库、目标库或迁移表")
	}
	if batchSize <= 0 {
		batchSize = 500
	}
	if err := CheckTarget(ctx, tgt); err != nil {
		return nil, err
	}
	// Never log INSERT statements containing account data or credentials.
	tgt = tgt.Session(&gorm.Session{Context: ctx, Logger: logger.Discard})

	report := &Report{}
	opts := &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead}
	if src.Dialector.Name() == "sqlite" {
		opts = &sql.TxOptions{}
	}
	err := src.WithContext(ctx).Transaction(func(snapshot *gorm.DB) error {
		if err := checkReferences(snapshot, "源库"); err != nil {
			return err
		}
		// Invalidate old sessions at cutover. Never silently omit another table.
		managed := make(map[string]bool)
		for _, model := range models {
			stmt := &gorm.Statement{DB: snapshot}
			if err := stmt.Parse(model); err != nil {
				return fmt.Errorf("无法读取源库表结构")
			}
			managed[stmt.Schema.Table] = true
		}
		tables, err := snapshot.Migrator().GetTables()
		if err != nil {
			return fmt.Errorf("无法核对源库表清单")
		}
		for _, t := range tables {
			if managed[t] || snapshot.Dialector.Name() == "sqlite" && strings.HasPrefix(t, "sqlite_") {
				continue
			}
			if t == "auth_sessions" {
				report.Excluded = append(report.Excluded, t)
				continue
			}
			return fmt.Errorf("源库有未纳入迁移的表 %q，请先核对", t)
		}
		if err := tgt.AutoMigrate(models...); err != nil {
			return fmt.Errorf("目标库建表失败，请检查数据库兼容性和建表权限")
		}
		return tgt.Transaction(func(tx *gorm.DB) error {
			seen := map[string]bool{}
			for _, model := range models {
				stmt := &gorm.Statement{DB: tx}
				if err := stmt.Parse(model); err != nil {
					return fmt.Errorf("无法读取表结构")
				}
				table := stmt.Schema.Table
				if seen[table] {
					continue
				}
				seen[table] = true
				count, err := copyTable(snapshot, tx, table, batchSize, stmt.Schema)
				if err != nil {
					return fmt.Errorf("%s 复制失败，%w", table, err)
				}
				pk := stmt.Schema.PrioritizedPrimaryField
				if count > 0 && tx.Dialector.Name() == "postgres" && pk != nil && pk.AutoIncrement {
					query := fmt.Sprintf("SELECT setval(pg_get_serial_sequence(?, ?), MAX(%s), true) FROM %s", quoteIdent(tx, pk.DBName), quoteIdent(tx, table))
					if err := tx.Exec(query, table, pk.DBName).Error; err != nil {
						return fmt.Errorf("%s 自增序列同步失败", table)
					}
				}
				report.Tables = append(report.Tables, TableResult{Table: table, Rows: count, Skipped: count == 0})
				report.TableCount++
				report.TotalRows += count
			}
			return checkReferences(tx, "目标库")
		})
	}, opts)
	if err != nil {
		return nil, err
	}
	return report, nil
}

func copyTable(src, tgt *gorm.DB, table string, batchSize int, model *schema.Schema) (int64, error) {
	var total, actual int64
	if err := src.Table(table).Count(&total).Error; err != nil {
		return 0, fmt.Errorf("无法读取源表行数")
	}
	if total > 0 {
		rows, err := src.Table(table).Rows()
		if err != nil {
			return 0, fmt.Errorf("无法读取源表")
		}
		defer rows.Close()
		cols, err := rows.Columns()
		if err != nil || len(cols) == 0 {
			return 0, fmt.Errorf("无法读取源表字段")
		}
		batchSize = min(batchSize, max(1, 30000/len(cols)))
		batch := make([]map[string]any, 0, batchSize)
		flush := func() error {
			if len(batch) == 0 {
				return nil
			}
			if err := tgt.Table(table).Create(&batch).Error; err != nil {
				return fmt.Errorf("目标表写入失败，请核对字段类型和约束")
			}
			batch = batch[:0]
			return nil
		}
		values := make([]any, len(cols))
		dest := make([]any, len(cols))
		for i := range values {
			dest[i] = &values[i]
		}
		for rows.Next() {
			if err := rows.Scan(dest...); err != nil {
				return 0, fmt.Errorf("源表记录读取失败")
			}
			row := make(map[string]any, len(cols))
			for i, key := range cols {
				value := values[i]
				if data, ok := value.([]byte); ok {
					value = append([]byte{}, data...)
				}
				if field := model.FieldsByDBName[key]; field != nil && src.Dialector.Name() != tgt.Dialector.Name() {
					if field.DataType == schema.Bool {
						switch v := value.(type) {
						case int64:
							value = v != 0
						case []byte:
							value = string(v) == "1" || string(v) == "true"
						}
					}
					if v, ok := value.(time.Time); ok && tgt.Dialector.Name() == "mysql" && v.IsZero() {
						value = nil
					}
				}
				row[key] = value
			}
			batch = append(batch, row)
			if len(batch) == batchSize {
				if err := flush(); err != nil {
					return 0, err
				}
			}
		}
		if err := rows.Err(); err != nil {
			return 0, fmt.Errorf("源表读取中断")
		}
		if err := flush(); err != nil {
			return 0, err
		}
	}
	if err := tgt.Table(table).Count(&actual).Error; err != nil || actual != total {
		return 0, fmt.Errorf("目标表行数校验未通过")
	}
	return actual, nil
}

// quoteIdent returns a backend-appropriate quoted identifier. SQLite and
// PostgreSQL accept double quotes; MySQL prefers backticks.
func quoteIdent(db *gorm.DB, name string) string {
	if db.Dialector.Name() == "mysql" {
		return "`" + strings.ReplaceAll(name, "`", "``") + "`"
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
