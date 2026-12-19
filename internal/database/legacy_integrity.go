package database

import (
	"fmt"

	"gorm.io/gorm"
	"v/internal/database/repository"
)

// Trial.UserID identifies a user. Proxy.UserID is deliberately non-unique.
// Keep the preload association but never generate this reverse constraint.
func repairTrialReference(db *gorm.DB) error {
	model := &repository.Trial{}
	const name = "fk_proxies_trial"
	if !db.Migrator().HasTable(model) || !db.Migrator().HasConstraint(model, name) {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Migrator().DropConstraint(model, name); err != nil {
			return err
		}
		if tx.Migrator().HasConstraint(model, name) {
			return fmt.Errorf("legacy trial constraint still present")
		}
		return tx.AutoMigrate(model)
	})
}

// Only reconcile a single, exact balance debit. No changes to balances or entitlements.
func repairBalanceMethods(db *gorm.DB) error {
	concat := "'Balance payment for order ' || orders.order_no"
	if db.Dialector.Name() == "mysql" {
		concat = "CONCAT('Balance payment for order ',orders.order_no)"
	}
	return db.Exec(`UPDATE orders SET payment_method='balance'
 WHERE status IN ('paid','completed') AND COALESCE(payment_method,'')='' AND pay_amount>0
 AND (SELECT COUNT(*) FROM balance_transactions t WHERE t.order_id=orders.id
 AND t.user_id=orders.user_id AND t.type='purchase' AND t.amount=-orders.pay_amount
 AND t.description=` + concat + ")=1").Error
}
