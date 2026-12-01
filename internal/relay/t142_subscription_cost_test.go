package relay

import (
	"context"
	"net/http"
	"testing"

	"evergate/internal/store"
	"evergate/internal/usage"
)

func subscriptionUpstream(t *testing.T) *countingUpstream {
	return newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"x","choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`))
	})
}

// 订阅套餐渠道：即便全局有默认价（按量渠道会算出 7 micros），也不记金额，cost_status 标 subscription。
func TestSubscriptionChannelNeverRecordsCost(t *testing.T) {
	env := newEnv(t)
	up := subscriptionUpstream(t)
	env.addChannel(t, "plan", up.server.URL, 0, []string{"m"}, nil, "sk")
	if err := env.db.Model(&store.Channel{}).Where("name = ?", "plan").Update("billing_mode", store.BillingSubscription).Error; err != nil {
		t.Fatal(err)
	}
	env.InvalidateConfig()
	if err := env.usage.SetDefault(context.Background(), usage.PriceInput{Input: 1_000_000, Output: 2_000_000}); err != nil {
		t.Fatalf("set default: %v", err)
	}

	if resp, body := env.chat(t, `{"model":"m","messages":[{"role":"user","content":"hi"}]}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("request: %d %s", resp.StatusCode, body)
	}
	env.logWriter.Close()
	var log store.RequestLog
	if err := env.db.First(&log).Error; err != nil {
		t.Fatalf("read log: %v", err)
	}
	if log.CostStatus != usage.CostStatusSubscription || log.CostMicros != 0 || log.PriceSource != "" {
		t.Fatalf("subscription request must not carry cost: %#v", log)
	}
	// usage 照常记录（套餐只记用量）
	if log.PromptTokens != 3 || log.CompletionTokens != 2 {
		t.Fatalf("usage must still be recorded: %#v", log)
	}
}

// 按量渠道（默认 / 空值 billing_mode）行为不变：仍按 token × 单价记成本。
func TestPayAsYouGoChannelKeepsTokenPricing(t *testing.T) {
	env := newEnv(t)
	up := subscriptionUpstream(t)
	env.addChannel(t, "metered", up.server.URL, 0, []string{"m"}, nil, "sk")
	if err := env.usage.SetDefault(context.Background(), usage.PriceInput{Input: 1_000_000, Output: 2_000_000}); err != nil {
		t.Fatalf("set default: %v", err)
	}
	if resp, body := env.chat(t, `{"model":"m","messages":[{"role":"user","content":"hi"}]}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("request: %d %s", resp.StatusCode, body)
	}
	env.logWriter.Close()
	var log store.RequestLog
	if err := env.db.First(&log).Error; err != nil {
		t.Fatalf("read log: %v", err)
	}
	if log.CostStatus != usage.CostStatusPriced || log.CostMicros != 7 {
		t.Fatalf("pay-as-you-go must keep token pricing: %#v", log)
	}
}
