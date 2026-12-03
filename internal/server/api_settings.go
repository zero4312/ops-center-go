package server

import (
	"fmt"
	"regexp"
)

var timeRE = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

type syncCronBody struct {
	Times        []string `json:"times"`
	WeekdaysOnly bool     `json:"weekdays_only"`
}

func (s *Server) getSyncCron(c *Context) {
	cfg := s.loadSyncConfig()
	c.JSON(200, map[string]any{
		"times": cfg.Times, "weekdays_only": cfg.WeekdaysOnly,
		"next_runs": s.previewNextRuns(cfg.Times, cfg.WeekdaysOnly),
	})
}

func (s *Server) putSyncCron(c *Context) {
	var body syncCronBody
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	times := []string{}
	for _, raw := range body.Times {
		t := fmt.Sprintf("%s", raw)
		if !timeRE.MatchString(t) {
			fail(c, 400, "时间点格式非法："+t+"，应为 HH:MM（24 小时制，如 09:00）")
			return
		}
		times = append(times, t)
	}
	if len(times) == 0 {
		fail(c, 400, "请至少配置一个时间点")
		return
	}
	if len(times) > 20 {
		fail(c, 400, "时间点过多（最多 20 个）")
		return
	}
	value := marshalJSON(map[string]any{"times": times, "weekdays_only": body.WeekdaysOnly})
	_, err := s.db.Exec("INSERT INTO system_settings(`key`,value,updated_at,updated_by) VALUES('sync_cron',?,?,?) ON DUPLICATE KEY UPDATE value=VALUES(value),updated_at=VALUES(updated_at),updated_by=VALUES(updated_by)",
		value, dbNow(), currentUser(c).Username)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	s.rebuildJobs()
	c.JSON(200, map[string]any{
		"times": times, "weekdays_only": body.WeekdaysOnly,
		"next_runs": s.previewNextRuns(times, body.WeekdaysOnly), "rescheduled": true,
	})
}
