package database

import (
	"context"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"testing"
	"v/internal/database/repository"
)

func TestSeedHelpArticlesOnce(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&repository.Setting{}, &repository.HelpArticle{}))
	require.NoError(t, seedHelpArticles(db))
	repo := repository.NewHelpArticleRepository(db)
	ctx := context.Background()
	counts, err := repo.CategoryCounts(ctx)
	require.NoError(t, err)
	require.Equal(t, map[string]int64{"getting-started": 1, "connection": 1, "subscription": 1, "payment": 1, "clients": 1, "account": 2}, counts)
	require.NoError(t, db.Where("slug = ?", "first-connection").Delete(&repository.HelpArticle{}).Error)
	require.NoError(t, db.Model(&repository.HelpArticle{}).Where("slug = ?", "telegram-notices").Updates(map[string]any{"title": "编辑后的标题", "is_published": false}).Error)
	require.NoError(t, seedHelpArticles(db))
	counts, err = repo.CategoryCounts(ctx)
	require.NoError(t, err)
	require.NotContains(t, counts, "getting-started")
	require.EqualValues(t, 1, counts["account"])
	article, err := repo.GetBySlug(ctx, "telegram-notices")
	require.NoError(t, err)
	require.Equal(t, "编辑后的标题", article.Title)
}
