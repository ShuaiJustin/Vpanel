package handlers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"v/internal/database/repository"
	"v/internal/logger"
)

type proxySyncStatusNodeRepo struct {
	repository.NodeRepository
	nodeID   int64
	status   string
	syncedAt *time.Time
	calls    int
}

func (r *proxySyncStatusNodeRepo) UpdateSyncStatus(_ context.Context, id int64, status string, syncedAt *time.Time) error {
	r.nodeID = id
	r.status = status
	r.syncedAt = syncedAt
	r.calls++
	return nil
}

func TestProxyHandler_QueueNodeConfigSyncMarksNodePending(t *testing.T) {
	nodeID := int64(3)
	nodeRepo := &proxySyncStatusNodeRepo{}
	recoveryTracker := NewNodeRecoveryTracker(logger.NewNopLogger())
	handler := NewProxyHandler(nil, nil, logger.NewNopLogger()).
		WithNodeRepository(nodeRepo).
		WithRecoveryTracker(recoveryTracker)

	handler.queueNodeConfigSync(context.Background(), &nodeID, "proxy_update", "proxy updated")

	require.Equal(t, 1, nodeRepo.calls)
	assert.Equal(t, nodeID, nodeRepo.nodeID)
	assert.Equal(t, repository.NodeSyncStatusPending, nodeRepo.status)
	assert.Nil(t, nodeRepo.syncedAt)

	commands := recoveryTracker.GetPendingCommands(nodeID)
	require.Len(t, commands, 1)
	assert.Equal(t, commandTypeConfigSync, commands[0].Type)
}

func TestProxyHandler_GenerateRealityKeypair(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewProxyHandler(nil, nil, logger.NewNopLogger())
	router := gin.New()
	router.POST("/proxies/reality-keypair", handler.GenerateRealityKeypair)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/proxies/reality-keypair", nil))
	require.Equal(t, http.StatusOK, rec.Code)

	var resp struct {
		PrivateKey string `json:"private_key"`
		PublicKey  string `json:"public_key"`
		ShortID    string `json:"short_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	privBytes, err := base64.RawURLEncoding.DecodeString(resp.PrivateKey)
	require.NoError(t, err)
	assert.Len(t, privBytes, 32)
	pubBytes, err := base64.RawURLEncoding.DecodeString(resp.PublicKey)
	require.NoError(t, err)
	assert.Len(t, pubBytes, 32)
	assert.Len(t, resp.ShortID, 16)
}
