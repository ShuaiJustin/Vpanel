package notification

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type qualityNotice struct {
	Last time.Time
	Open bool
}

// Keep the rolling cooldown on the outbox volume, separate from delivery jobs.
func (s *Service) NotifyQualityBatch(warnings, recoveries []NodeStatusChangeData, now time.Time) error {
	if !s.isEnabled(NotificationNodeStatusChange) {
		return nil
	}
	s.qualityMu.Lock()
	defer s.qualityMu.Unlock()
	path := filepath.Join(s.outboxDir, ".quality-state")
	if s.quality == nil {
		state := make(map[int64]qualityNotice)
		if s.outboxDir != "" {
			b, err := os.ReadFile(path)
			if err == nil {
				if err = json.Unmarshal(b, &state); err != nil {
					return err
				}
			} else if !os.IsNotExist(err) {
				return err
			}
		}
		s.quality = state
	}
	var lines []string
	updates := map[int64]qualityNotice{}
	for _, d := range warnings {
		prev := s.quality[d.NodeID]
		if now.Sub(prev.Last) < 24*time.Hour {
			continue
		}
		lines = append(lines, fmt.Sprintf("⚠️ %s (#%d) 线路质量异常持续至少 15 分钟，主服务可用。\n%s", d.NodeName, d.NodeID, d.Reason))
		updates[d.NodeID] = qualityNotice{now, true}
	}
	for _, d := range recoveries {
		prev := s.quality[d.NodeID]
		if !prev.Open {
			continue
		}
		lines = append(lines, fmt.Sprintf("✅ %s (#%d) 线路连续三轮正常，已恢复。", d.NodeName, d.NodeID))
		prev.Open = false
		updates[d.NodeID] = prev
	}
	if len(lines) == 0 {
		return nil
	}
	sort.Strings(lines)
	subject := fmt.Sprintf("节点线路状态汇总（%d 个节点）", len(lines))
	if err := s.sendToAdmin(subject, strings.Join(lines, "\n\n")+"\n\n面板探测时间 "+now.Format("2006-01-02 15:04:05")); err != nil {
		return err
	}
	for id, v := range updates {
		s.quality[id] = v
	}
	if s.outboxDir == "" {
		return nil
	}
	b, err := json.Marshal(s.quality)
	if err != nil {
		return err
	}
	if err = os.WriteFile(path+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
