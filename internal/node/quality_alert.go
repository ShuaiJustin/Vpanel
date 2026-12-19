package node

import (
	"sort"
	"time"

	"v/internal/database/repository"
	"v/internal/logger"
	"v/internal/notification"
)

func summarizeIPv6(samples []int) (int, int) {
	sort.Ints(samples)
	bad, failed := 0, 0
	for _, ms := range samples {
		if ms < 0 {
			failed++
		}
		if ms < 0 || ms >= 1000 {
			bad++
		}
	}
	if failed == len(samples) {
		return -1, bad
	}
	return samples[failed+(len(samples)-failed)/2], bad
}

type qualityWindow struct {
	since, last time.Time
	clean       int
	data        notification.NodeStatusChangeData
}

// Called under stateMu. Missing samples cannot establish a sustained incident.
func (hc *HealthChecker) observeQuality(n *repository.Node, r *HealthCheckResult) {
	if r.Status != repository.HealthCheckStatusSuccess || n.Status != repository.NodeStatusOnline || r.syncGrace || !r.qualitySampled {
		delete(hc.qualityWarnings, n.ID)
		return
	}
	w := hc.qualityWarnings[n.ID]
	now := r.CheckedAt
	if now.IsZero() {
		now = time.Now()
	}
	if now.Sub(w.last) > 2*hc.config.Load().Interval {
		w = qualityWindow{}
	}
	w.last = now
	w.data = notification.NodeStatusChangeData{NodeID: n.ID, NodeName: n.Name, Reason: r.Message, Timestamp: now}
	if r.degraded {
		w.clean = 0
		if w.since.IsZero() {
			w.since = now
		}
	} else {
		w.since = time.Time{}
		w.clean++
	}
	hc.qualityWarnings[n.ID] = w
}

// Batch after all nodes have reported. Outages follow the immediate transition path.
func (hc *HealthChecker) flushQuality(now time.Time) {
	if hc.notificationSvc == nil {
		return
	}
	hc.stateMu.Lock()
	var warnings, recoveries []notification.NodeStatusChangeData
	for id, w := range hc.qualityWarnings {
		if now.Sub(w.last) > 2*hc.config.Load().Interval {
			delete(hc.qualityWarnings, id)
			continue
		}
		if w.clean >= 3 {
			recoveries = append(recoveries, w.data)
		}
		if !w.since.IsZero() && w.last.Sub(w.since) >= 15*time.Minute {
			warnings = append(warnings, w.data)
		}
	}
	hc.stateMu.Unlock()
	if err := hc.notificationSvc.NotifyQualityBatch(warnings, recoveries, now); err != nil {
		hc.logger.Error("Failed to enqueue network quality digest", logger.Err(err))
	}
}
