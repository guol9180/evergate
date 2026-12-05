package relay

import (
	"io"
	"log/slog"
	"net/http"
	"testing"

	"evergate/internal/store"
)

// T195：Responses 原生优先把非原生候选后移时，轨迹先记 native_preferred 过程标记，再记真正尝试；
// 用户在请求日志里能看懂「为什么没走绑定优先级更高的 Chat 绑定」。

func t195AllLogs(t *testing.T, env *testEnv) []store.RequestLog {
	t.Helper()
	var logs []store.RequestLog
	if err := env.db.Order("id asc").Find(&logs).Error; err != nil {
		t.Fatalf("find logs: %v", err)
	}
	return logs
}

func TestT195_NativePreferredMarkerPrecedesNativeAttempt(t *testing.T) {
	env := newEnv(t)
	logWriter := NewLogWriter(env.db, 64, slog.New(slog.NewTextHandler(io.Discard, nil)))
	env.opt.LogWriter = logWriter
	chatUp := aliasOKUpstream(t)
	responsesUp := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"resp_native","object":"response","model":"up-m","output":[],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`))
	})
	env.addChannel(t, "chat-ch", chatUp.server.URL, 0, []string{"up-m"}, nil, "sk-1")
	env.addResponsesChannel(t, "resp-ch", responsesUp.server.URL, 40, []string{"up-m"}, nil, "sk-2")
	createAlias(t, env, "flash", []store.ModelAliasBinding{
		{ChannelID: 1, UpstreamModel: "up-m", Priority: 1, Weight: 1},
		{ChannelID: 2, UpstreamModel: "up-m", Priority: 2, Weight: 2},
	})
	_, plain := env.addToken(t, "t195", nil)
	gateway := env.authGateway(t)

	if resp, body := postWithHeaders(t, gateway, "/v1/responses", plain, nil, `{"model":"flash","input":"hi"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("responses request: %d %s", resp.StatusCode, body)
	}
	logWriter.Close()
	logs := t195AllLogs(t, env)
	if len(logs) != 1 {
		t.Fatalf("request logs = %d, want 1", len(logs))
	}
	trace := logs[0].RetryTrace
	if len(trace) != 2 {
		t.Fatalf("trace = %+v, want [native_preferred, attempt]", trace)
	}
	if trace[0].ErrorType != traceNativePreferred || trace[0].ChannelName != "chat-ch" || trace[0].StatusCode != 0 || trace[0].ErrorMessage != "" {
		t.Fatalf("marker = %+v", trace[0])
	}
	if trace[1].ErrorType != "" || trace[1].ChannelName != "resp-ch" || trace[1].StatusCode != http.StatusOK || trace[1].Attempt != 2 {
		t.Fatalf("attempt = %+v", trace[1])
	}
	if chatUp.hits.Load() != 0 || responsesUp.hits.Load() != 1 {
		t.Fatalf("hits: chat = %d responses = %d", chatUp.hits.Load(), responsesUp.hits.Load())
	}
	if !isInternalTraceType(traceNativePreferred) {
		t.Fatal("native_preferred must be an internal trace type")
	}
}

func TestT195_NoMarkerWhenNativeFirstDoesNotReorder(t *testing.T) {
	env := newEnv(t)
	chatUp := aliasOKUpstream(t)
	env.addChannel(t, "chat-ch", chatUp.server.URL, 0, []string{"up-m"}, nil, "sk-1")
	createAlias(t, env, "flash", []store.ModelAliasBinding{{ChannelID: 1, UpstreamModel: "up-m", Priority: 1, Weight: 1}})
	_, plain := env.addToken(t, "t195-plain", nil)
	gateway := env.authGateway(t)
	for _, tc := range []struct {
		name, path, body string
	}{
		{"chat_request", "/v1/chat/completions", `{"model":"flash","messages":[{"role":"user","content":"hi"}]}`},
		// 全部候选都是桥接：没有原生渠道可越过，顺序不变
		{"responses_all_bridged", "/v1/responses", `{"model":"flash","input":"hi"}`},
	} {
		logWriter := NewLogWriter(env.db, 64, slog.New(slog.NewTextHandler(io.Discard, nil)))
		env.opt.LogWriter = logWriter
		before := len(t195AllLogs(t, env))
		if resp, body := postWithHeaders(t, gateway, tc.path, plain, nil, tc.body); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", tc.name, resp.StatusCode, body)
		}
		logWriter.Close()
		logs := t195AllLogs(t, env)
		if len(logs) != before+1 {
			t.Fatalf("%s: logs = %d, want %d", tc.name, len(logs), before+1)
		}
		for _, attempt := range logs[len(logs)-1].RetryTrace {
			if attempt.ErrorType == traceNativePreferred {
				t.Fatalf("%s: unexpected native_preferred marker %+v", tc.name, attempt)
			}
		}
	}
}
