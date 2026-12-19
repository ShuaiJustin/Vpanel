package repository

import (
	"context"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"testing"
)

func TestArchivePreservesLedgerAndOperations(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	pool, _ := db.DB()
	pool.SetMaxOpenConns(1)
	defer pool.Close()
	require.NoError(t, db.AutoMigrate(&User{}, &Node{}, &BalanceTransaction{}, &NodeOperation{}, &GiftCard{}))
	ctx := context.Background()
	u := User{Username: "retire", Enabled: true, PasswordHash: "old", Balance: 700}
	n := Node{Name: "retire", Address: "localhost", Token: "test"}
	require.NoError(t, db.Create(&u).Error)
	require.NoError(t, db.Create(&n).Error)
	require.NoError(t, db.Create(&BalanceTransaction{UserID: u.ID, Amount: 700, Balance: 700, Type: "recharge"}).Error)
	require.NoError(t, db.Create(&GiftCard{RedeemedBy: &u.ID, Code: "test", Value: 700}).Error)
	require.NoError(t, db.Create(&NodeOperation{CommandID: "history", NodeID: n.ID, Status: "failed"}).Error)
	require.NoError(t, NewUserRepository(db).Delete(ctx, u.ID))
	require.NoError(t, NewNodeRepository(db).Delete(ctx, n.ID))
	var old User
	require.ErrorIs(t, db.First(&old, u.ID).Error, gorm.ErrRecordNotFound)
	require.NoError(t, db.Unscoped().First(&old, u.ID).Error)
	require.False(t, old.Enabled)
	require.EqualValues(t, 700, old.Balance)
	require.NotEqual(t, "old", old.PasswordHash)
	require.NoError(t, db.Create(&User{Username: "retire", PasswordHash: "new"}).Error)
	var count int64
	require.NoError(t, db.Model(&Node{}).Count(&count).Error)
	require.Zero(t, count)
	for _, model := range []any{&NodeOperation{}, &GiftCard{}, &BalanceTransaction{}} {
		require.NoError(t, db.Model(model).Count(&count).Error)
		require.EqualValues(t, 1, count)
	}
	require.NoError(t, db.Raw("SELECT count(*) FROM pragma_foreign_key_check").Row().Scan(&count))
	require.Zero(t, count)
}
