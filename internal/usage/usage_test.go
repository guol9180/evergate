package usage

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"gorm.io/gorm"

	"evergate/internal/store"
)

func setupDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "usage.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestRecomputeDayIdempotentAndReportReconciles(t *testing.T) {
	db := setupDB(t)
	day := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	ch1 := &store.Channel{Name: "channel-a", Type: "openai-compatible", BaseURL: "http://a", Models: []string{"m"}, Enabled: true}
	ch2 := &store.Channel{Name: "channel-b", Type: "openai-compatible", BaseURL: "http://b", Models: []string{"m2"}, Enabled: true}
	if err := db.Create(ch1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(ch2).Error; err != nil {
		t.Fatal(err)
	}
	tok1 := &store.Token{Name: "token-a", KeyHash: "h1", Enabled: true}
	tok2 := &store.Token{Name: "token-b", KeyHash: "h2", Enabled: true}
	if err := db.Create(tok1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(tok2).Error; err != nil {
		t.Fatal(err)
	}
	logs := []store.RequestLog{
		{CreatedAt: day.Add(1 * time.Hour), ChannelID: ch1.ID, Model: "m", TokenID: tok1.ID, StatusCode: 200, PromptTokens: 3, CompletionTokens: 2, TotalTokens: 5},
		{CreatedAt: day.Add(2 * time.Hour), ChannelID: ch1.ID, Model: "m", TokenID: tok1.ID, StatusCode: 200},
		{CreatedAt: day.Add(30 * time.Minute), ChannelID: ch1.ID, Model: "m", TokenID: tok1.ID, StatusCode: 200, PromptTokens: 2},
		{CreatedAt: day.Add(45 * time.Minute), ChannelID: ch1.ID, Model: "m", TokenID: tok1.ID, StatusCode: 200, PromptTokens: 1},
		{CreatedAt: day.Add(3 * time.Hour), ChannelID: ch2.ID, Model: "m2", TokenID: tok2.ID, StatusCode: 200, PromptTokens: 1, CompletionTokens: 1, TotalTokens: 2},
	}
	if err := db.Create(&logs).Error; err != nil {
		t.Fatal(err)
	}
	// 小时聚合：日志落在 00 / 01 / 02 / 03 四个小时，渠道 a 占三个；全量重建两次验证幂等
	for i := 0; i < 2; i++ {
		if err := RecomputeAll(context.Background(), db, slog.Default()); err != nil {
			t.Fatalf("recompute %d: %v", i, err)
		}
	}
	var daily []store.UsageDaily
	if err := db.Order("channel_id asc, date asc").Find(&daily).Error; err != nil {
		t.Fatal(err)
	}
	if len(daily) != 4 {
		t.Fatalf("hourly rows = %d, want 4 (channel-a × 3 hours + channel-b × 1)", len(daily))
	}
	var sum store.UsageDaily
	for _, row := range daily {
		if row.ChannelID == ch1.ID {
			sum.Requests += row.Requests
			sum.Success += row.Success
			sum.TokensIn += row.TokensIn
			sum.NoUsageRequests += row.NoUsageRequests
		}
	}
	if sum.Requests != 4 || sum.Success != 4 || sum.TokensIn != 6 || sum.NoUsageRequests != 1 {
		t.Fatalf("channel-a aggregate = %#v", sum)
	}

	report, err := BuildReport(db, ReportQuery{StartDate: "2026-11-10", EndDate: "2026-11-10"})
	if err != nil {
		t.Fatalf("build report: %v", err)
	}
	if report.Totals.Requests != 5 || report.Totals.Success != 5 || report.Totals.TokensIn != 7 ||
		report.Totals.TokensOut != 3 || report.Totals.NoUsageRequests != 1 {
		t.Fatalf("report totals = %#v", report.Totals)
	}
	// 按小时返回，起点为 UTC 整点；总量与小时数都与日志一致
	if len(report.Hourly) != 4 || report.Hourly[0].Date != "2026-11-10T00:00:00Z" || report.Hourly[3].Date != "2026-11-10T03:00:00Z" {
		t.Fatalf("hourly report = %#v", report.Hourly)
	}
	// 「今天」按用户本地日：东八区的 11-10 覆盖 UTC 11-09 16:00 → 11-10 16:00，包含全部； UTC-8 的 11-10 则一条都没有
	if east, err := BuildReport(db, ReportQuery{StartDate: "2026-11-10", EndDate: "2026-11-10", TZOffset: 480}); err != nil || east.Totals.Requests != 5 {
		t.Fatalf("UTC+8 local day should include every request: %v %#v", err, east.Totals)
	}
	if west, err := BuildReport(db, ReportQuery{StartDate: "2026-11-10", EndDate: "2026-11-10", TZOffset: -480}); err != nil || west.Totals.Requests != 0 {
		t.Fatalf("UTC-8 local day should exclude them: %v %#v", err, west.Totals)
	}
	if len(report.TopChannels) != 2 || report.TopChannels[0].Name != "channel-a" {
		t.Fatalf("top channels = %#v", report.TopChannels)
	}
	if row := report.TopChannels[0]; row.Requests != 4 || row.NoUsageRequests != 1 {
		t.Fatalf("top channel counts = %#v", row)
	}
	if len(report.TopTokens) != 2 || report.TopTokens[0].Name != "token-a" {
		t.Fatalf("top tokens = %#v", report.TopTokens)
	}

	for _, extra := range []struct {
		channelID int64
		tokenID   int64
	}{
		{0, 0},     // 未命中渠道 / 调试台无令牌
		{999, 888}, // 已删除的渠道 / 令牌
	} {
		if err := db.Create(&store.UsageDaily{Date: day, ChannelID: extra.channelID, Model: "m", TokenID: extra.tokenID, Requests: 1, Success: 1}).Error; err != nil {
			t.Fatal(err)
		}
	}
	named, err := BuildReport(db, ReportQuery{StartDate: "2026-11-10", EndDate: "2026-11-10"})
	if err != nil {
		t.Fatal(err)
	}
	channelKinds := map[string]string{}
	for _, row := range named.TopChannels {
		channelKinds[row.NameKind+":"+row.Name] = row.NameKind
	}
	tokenKinds := map[string]string{}
	for _, row := range named.TopTokens {
		tokenKinds[row.NameKind+":"+row.Name] = row.NameKind
	}
	for _, want := range []string{"unattributed:", "deleted:#999"} {
		if _, ok := channelKinds[want]; !ok {
			t.Fatalf("top channels missing %q: %#v", want, named.TopChannels)
		}
	}
	for _, want := range []string{"playground:", "deleted:#888"} {
		if _, ok := tokenKinds[want]; !ok {
			t.Fatalf("top tokens missing %q: %#v", want, named.TopTokens)
		}
	}

	filtered, err := BuildReport(db, ReportQuery{StartDate: "2026-11-10", EndDate: "2026-11-10", ChannelID: ch1.ID, Model: "m", TokenID: tok1.ID})
	if err != nil {
		t.Fatalf("filtered report: %v", err)
	}
	if filtered.Totals.Requests != 4 || filtered.Totals.TokensIn != 6 {
		t.Fatalf("filtered totals = %#v", filtered.Totals)
	}
}

func TestRecomputeAllAndAggregatorStop(t *testing.T) {
	db := setupDB(t)
	day := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	if err := db.Create(&store.RequestLog{CreatedAt: day, Model: "m", StatusCode: 200, PromptTokens: 1}).Error; err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := RecomputeAll(context.Background(), db, logger); err != nil {
		t.Fatalf("recompute all: %v", err)
	}
	var count int64
	db.Model(&store.UsageDaily{}).Count(&count)
	if count != 1 {
		t.Fatalf("usage daily count = %d, want 1", count)
	}
	stop := StartAggregator(db, logger, time.Hour)
	stop()
	stop()
}

func TestBuildReportFiltersModelsAndMultiDay(t *testing.T) {
	db := setupDB(t)
	day1 := time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)
	day2 := day1.AddDate(0, 0, 1)
	ch1 := &store.Channel{Name: "ch-1", Type: "openai-compatible", BaseURL: "http://a", Models: []string{"m1"}, Enabled: true}
	ch2 := &store.Channel{Name: "ch-2", Type: "openai-compatible", BaseURL: "http://b", Models: []string{"m2"}, Enabled: true}
	if err := db.Create(ch1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(ch2).Error; err != nil {
		t.Fatal(err)
	}
	tok1 := &store.Token{Name: "tok-1", KeyHash: "h1", Enabled: true}
	tok2 := &store.Token{Name: "tok-2", KeyHash: "h2", Enabled: true}
	if err := db.Create(tok1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(tok2).Error; err != nil {
		t.Fatal(err)
	}
	logs := []store.RequestLog{
		{CreatedAt: day1.Add(time.Hour), ChannelID: ch1.ID, Model: "m1", TokenID: tok1.ID, StatusCode: 200, PromptTokens: 10, CompletionTokens: 5},
		{CreatedAt: day1.Add(2 * time.Hour), ChannelID: ch2.ID, Model: "m2", TokenID: tok2.ID, StatusCode: 500, PromptTokens: 20},
		{CreatedAt: day2.Add(time.Hour), ChannelID: ch1.ID, Model: "m1", TokenID: tok1.ID, StatusCode: 200, PromptTokens: 30, CompletionTokens: 15},
	}
	if err := db.Create(&logs).Error; err != nil {
		t.Fatal(err)
	}
	if err := RecomputeAll(context.Background(), db, slog.Default()); err != nil {
		t.Fatal(err)
	}

	full, err := BuildReport(db, ReportQuery{StartDate: "2026-11-09", EndDate: "2026-11-10"})
	if err != nil {
		t.Fatal(err)
	}
	// 三个小时点；按日期前缀求和：11-09 输入 30（含失败的 20），11-10 输入 30
	if len(full.Hourly) != 3 {
		t.Fatalf("hourly buckets = %#v", full.Hourly)
	}
	perDay := map[string]int64{}
	for _, point := range full.Hourly {
		perDay[point.Date[:10]] += point.TokensIn
	}
	if perDay["2026-11-09"] != 30 || perDay["2026-11-10"] != 30 {
		t.Fatalf("daily tokens = %#v", perDay)
	}
	if len(full.TopModels) != 2 || full.TopModels[0].Name != "m1" || full.TopModels[0].TokensIn != 40 {
		t.Fatalf("top models = %#v", full.TopModels)
	}

	byChannel, err := BuildReport(db, ReportQuery{StartDate: "2026-11-09", EndDate: "2026-11-10", ChannelID: ch2.ID})
	if err != nil {
		t.Fatal(err)
	}
	if byChannel.Totals.Requests != 1 || byChannel.Totals.Success != 0 || byChannel.Totals.TokensIn != 20 {
		t.Fatalf("channel filter totals = %#v", byChannel.Totals)
	}
	if len(byChannel.TopChannels) != 1 || byChannel.TopChannels[0].Name != "ch-2" {
		t.Fatalf("channel filter rows = %#v", byChannel.TopChannels)
	}

	byModel, err := BuildReport(db, ReportQuery{StartDate: "2026-11-09", EndDate: "2026-11-10", Model: "m1"})
	if err != nil {
		t.Fatal(err)
	}
	if byModel.Totals.Requests != 2 || len(byModel.TopModels) != 1 || byModel.TopModels[0].Name != "m1" {
		t.Fatalf("model filter = %#v %#v", byModel.Totals, byModel.TopModels)
	}

	byToken, err := BuildReport(db, ReportQuery{StartDate: "2026-11-09", EndDate: "2026-11-10", TokenID: tok2.ID})
	if err != nil {
		t.Fatal(err)
	}
	if byToken.Totals.Requests != 1 || len(byToken.TopTokens) != 1 || byToken.TopTokens[0].Name != "tok-2" {
		t.Fatalf("token filter = %#v %#v", byToken.Totals, byToken.TopTokens)
	}
}
