package handlers

import (
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"net/http/httptest"
	"strings"
	"testing"
	"v/internal/database/repository"
	"v/internal/portal/help"
)

func TestHelpFeedbackCountsOnlyPositiveVotes(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&repository.HelpArticle{}))
	require.NoError(t, db.Create(&repository.HelpArticle{Slug: "guide", IsPublished: true}).Error)
	h := &PortalHelpHandler{helpService: help.NewService(repository.NewHelpArticleRepository(db))}
	r := gin.New()
	r.POST("/:slug", h.MarkHelpful)
	for i, body := range []string{`{"helpful":false}`, `{"helpful":true}`} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/guide", strings.NewReader(body)))
		require.Equal(t, 200, w.Code)
		var a repository.HelpArticle
		require.NoError(t, db.First(&a).Error)
		require.EqualValues(t, i, a.HelpfulCount)
		require.Zero(t, a.ViewCount)
	}
}
