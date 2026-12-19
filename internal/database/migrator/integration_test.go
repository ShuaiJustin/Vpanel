package migrator

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sqlmysql "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/require"
	"v/internal/database"
	"v/internal/database/repository"
)

// Only disposable, empty TLS databases are accepted by this opt-in test.
func TestTLSMigration(t *testing.T) {
	for _, driver := range []string{"mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			dsn := os.Getenv("VPANEL_TEST_" + driver + "_DSN")
			if dsn == "" {
				t.Skip("no disposable destination configured")
			}
			src, err := database.New(&database.Config{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "source.db")})
			require.NoError(t, err)
			defer src.Close()
			require.NoError(t, src.AutoMigrate())
			tx := src.DB()
			u := repository.User{Username: "archive", PasswordHash: "!"}
			require.NoError(t, tx.Create(&u).Error)
			n := repository.Node{Name: "test", Address: "localhost", Token: "tmp"}
			require.NoError(t, tx.Create(&n).Error)
			require.NoError(t, tx.Create(&repository.NodeOperation{CommandID: "cmd", NodeID: n.ID, Status: "failed", CreatedAt: time.Now()}).Error)
			require.NoError(t, tx.Create(&repository.BalanceTransaction{UserID: u.ID, Amount: 555, Balance: 555, Type: "recharge"}).Error)
			require.NoError(t, tx.Delete(&u).Error)
			require.NoError(t, tx.Delete(&n).Error)
			if path := os.Getenv("VPANEL_TEST_CA"); driver == "mysql" && path != "" {
				raw, e := os.ReadFile(path)
				require.NoError(t, e)
				pool := x509.NewCertPool()
				require.True(t, pool.AppendCertsFromPEM(raw))
				require.NoError(t, sqlmysql.RegisterTLSConfig("audit", &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}))
				defer sqlmysql.DeregisterTLSConfig("audit")
				dsn = strings.Replace(dsn, "tls=true", "tls=audit", 1)
			}
			dst, err := database.New(&database.Config{Driver: driver, DSN: dsn})
			require.NoError(t, err)
			defer dst.Close()
			_, err = Migrate(context.Background(), src.DB(), dst.DB(), database.AllModels(), 50)
			require.NoError(t, err)
			var history repository.BalanceTransaction
			require.NoError(t, dst.DB().First(&history).Error)
			require.EqualValues(t, 555, history.Amount)
			var user repository.User
			require.NoError(t, dst.DB().Unscoped().First(&user, u.ID).Error)
			require.True(t, user.DeletedAt.Valid)
			require.False(t, user.Enabled)
			require.NoError(t, dst.AutoMigrate())
		})
	}
}
