package admin

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"evergate/internal/usage"
)

func (a *API) getUsageReport(c *gin.Context) {
	if a.opt.DB == nil {
		fail(c, http.StatusServiceUnavailable, "usage_not_ready", "用量统计未配置")
		return
	}
	// 用户时区（分钟，东八区 480）：「今天」与日期区间都按用户本地日计算，与概览页口径一致
	tzOffset, err := parseQueryInt64(c, "tz_offset")
	if err != nil || tzOffset < -14*60 || tzOffset > 14*60 {
		fail(c, http.StatusBadRequest, "invalid_param", "tz_offset 必须是 -840 到 840 之间的分钟数")
		return
	}
	loc := time.FixedZone("local", int(tzOffset)*60)
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	start, err := parseDateParam(c.Query("start"), today.AddDate(0, 0, -6), loc)
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid_start_date", "start 必须是 YYYY-MM-DD")
		return
	}
	end, err := parseDateParam(c.Query("end"), today, loc)
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid_end_date", "end 必须是 YYYY-MM-DD")
		return
	}
	if end.Before(start) {
		fail(c, http.StatusBadRequest, "end_before_start", "结束日期不能早于开始日期")
		return
	}
	if end.After(today) {
		fail(c, http.StatusBadRequest, "end_in_future", "结束日期不能晚于今天")
		return
	}
	retention := 14
	if a.opt.Settings != nil {
		retention = a.opt.Settings.Snapshot().LogRetentionDays
	}
	earliest := today.AddDate(0, 0, -(retention - 1))
	if start.Before(earliest) {
		fail(c, http.StatusBadRequest, "range_too_long", "查询范围超过请求日志保留窗口")
		return
	}
	channelID, err := parseQueryInt64(c, "channel_id")
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", err.Error())
		return
	}
	tokenID, err := parseQueryInt64(c, "token_id")
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", err.Error())
		return
	}
	report, err := usage.BuildReport(a.opt.DB, usage.ReportQuery{
		StartDate: start.Format("2006-01-02"), EndDate: end.Format("2006-01-02"), TZOffset: int(tzOffset),
		ChannelID: channelID,
		Model:     strings.TrimSpace(c.Query("model")),
		TokenID:   tokenID,
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "stats_query_failed", "统计查询失败")
		return
	}
	ok(c, report)
}

// parseDateParam 解析用户本地日（YYYY-MM-DD）；缺省用 fallback 所在时区的日期。
func parseDateParam(value string, fallback time.Time, loc *time.Location) (time.Time, error) {
	if value == "" {
		fallback = fallback.In(loc)
		return time.Date(fallback.Year(), fallback.Month(), fallback.Day(), 0, 0, 0, 0, loc), nil
	}
	return time.ParseInLocation("2006-01-02", value, loc)
}
