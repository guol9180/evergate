package usage

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"evergate/internal/store"
)

// 套餐请求（cost_status = subscription）：计入 subscription_requests 与 token 用量，
// 不计入 unknown_cost_requests（它是「按设计不计价」，不是「价格缺失」），也不贡献金额。
func TestSubscriptionRequestsAggregatedSeparately(t *testing.T) {
	db := setupDB(t)
	day := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	ch := &store.Channel{Name: "plan", Type: "openai-compatible", BaseURL: "http://p", Models: []string{"m"}, Enabled: true, BillingMode: store.BillingSubscription}
	if err := db.Create(ch).Error; err != nil {
		t.Fatal(err)
	}
	logs := []store.RequestLog{
		{CreatedAt: day.Add(1 * time.Hour), ChannelID: ch.ID, Model: "m", StatusCode: 200, PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15, CostStatus: CostStatusSubscription},
		{CreatedAt: day.Add(1 * time.Hour), ChannelID: ch.ID, Model: "m", StatusCode: 200, PromptTokens: 20, CompletionTokens: 5, TotalTokens: 25, CostStatus: CostStatusSubscription},
		// 同一小时的按量请求仍正常计价，两种状态互不干扰
		{CreatedAt: day.Add(1 * time.Hour), ChannelID: ch.ID, Model: "m2", StatusCode: 200, PromptTokens: 1, CompletionTokens: 1, TotalTokens: 2, CostMicros: 9, CostStatus: CostStatusPriced},
	}
	if err := db.Create(&logs).Error; err != nil {
		t.Fatal(err)
	}
	if err := RecomputeAll(context.Background(), db, slog.Default()); err != nil {
		t.Fatal(err)
	}

	var rows []store.UsageDaily
	if err := db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	var sum store.UsageDaily
	for _, row := range rows {
		sum.Requests += row.Requests
		sum.SubscriptionRequests += row.SubscriptionRequests
		sum.UnknownCostRequests += row.UnknownCostRequests
		sum.PricedRequests += row.PricedRequests
		sum.CostMicros += row.CostMicros
		sum.TokensIn += row.TokensIn
	}
	if sum.Requests != 3 || sum.SubscriptionRequests != 2 || sum.PricedRequests != 1 || sum.UnknownCostRequests != 0 {
		t.Fatalf("aggregate counts = %#v", sum)
	}
	if sum.CostMicros != 9 || sum.TokensIn != 31 {
		t.Fatalf("cost must exclude subscription, tokens must include it: %#v", sum)
	}

	report, err := BuildReport(db, ReportQuery{StartDate: "2026-11-10", EndDate: "2026-11-10"})
	if err != nil {
		t.Fatal(err)
	}
	if report.Totals.SubscriptionRequests != 2 || report.Totals.UnknownCostRequests != 0 || report.Totals.CostMicros != 9 {
		t.Fatalf("report totals = %#v", report.Totals)
	}
	if len(report.Hourly) != 1 || report.Hourly[0].Subscription != 2 || report.Hourly[0].Unknown != 0 {
		t.Fatalf("hourly = %#v", report.Hourly)
	}
	if len(report.TopChannels) != 1 || report.TopChannels[0].SubscriptionRequests != 2 {
		t.Fatalf("top channels = %#v", report.TopChannels)
	}
	if len(report.SubscriptionRows) != 1 || report.SubscriptionRows[0].Name != "plan" || report.SubscriptionRows[0].SubscriptionRequests != 2 {
		t.Fatalf("subscription rows = %#v", report.SubscriptionRows)
	}
}
