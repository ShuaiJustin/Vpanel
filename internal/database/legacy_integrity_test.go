package database

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"v/internal/database/repository"
)

func TestLegacyIntegrity(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&repository.User{}, &repository.Proxy{}, &repository.Order{}, &repository.BalanceTransaction{}))
	require.NoError(t, db.Exec("DROP TABLE IF EXISTS trials").Error)
	require.NoError(t, db.Exec("CREATE TABLE trials (id INTEGER PRIMARY KEY,user_id INTEGER NOT NULL, start_at datetime NOT NULL, expire_at datetime NOT NULL, CONSTRAINT `fk_proxies_trial` FOREIGN KEY (`user_id`) REFERENCES `proxies`(`user_id`))").Error)
	require.NoError(t, db.Exec("INSERT INTO trials VALUES (9,15,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)").Error)
	require.NoError(t, db.Exec("INSERT INTO orders(id,user_id,order_no,plan_id,original_amount,pay_amount,status,expired_at) VALUES (1,2,'X',1,100,100,'completed',CURRENT_TIMESTAMP),(2,2,'Y',1,100,100,'completed',CURRENT_TIMESTAMP)").Error)
	require.NoError(t, db.Exec("INSERT INTO balance_transactions(user_id,order_id,type,amount,balance,description) VALUES (2,1,'purchase',-100,0,'Balance payment for order X'),(3,2,'purchase',-100,0,'Balance payment for order Y')").Error)
	for i := 0; i < 2; i++ {
		require.NoError(t, repairTrialReference(db))
		require.NoError(t, db.AutoMigrate(&repository.Proxy{}, &repository.Trial{}))
		require.NoError(t, repairBalanceMethods(db))
	}
	require.NoError(t, db.Exec("PRAGMA foreign_key_check").Error)
	var trial repository.Trial
	require.NoError(t, db.First(&trial, 9).Error)
	require.EqualValues(t, 15, trial.UserID)
	require.True(t, db.Migrator().HasIndex(&trial, "idx_trials_user_id"))
	var orders []repository.Order
	require.NoError(t, db.Order("id").Find(&orders).Error)
	require.Equal(t, "balance", orders[0].PaymentMethod)
	require.Empty(t, orders[1].PaymentMethod)
}
