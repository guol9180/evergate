package relay

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"

	"evergate/internal/retry"
	"evergate/internal/router"
	"evergate/internal/store"
)

// streamNativeMessagesResponse 透传上游 Messages SSE：事件原样转发，
// 首个语义事件前可重试；EOF 早于 message_stop 视为流中断。
func (r *Relay) streamNativeMessagesResponse(c *gin.Context, resp *http.Response, key *store.ChannelKey, cand router.Candidate, firstToken time.Duration, cancel context.CancelFunc, trace *[]store.RetryAttempt, hit *hitRecord, attemptStart time.Time) attemptOutcome {
	appendTrace := func(status int, errType, errMsg string) {
		*trace = append(*trace, store.RetryAttempt{
			ChannelID: cand.Channel.ID, ChannelName: cand.Channel.Name, KeyID: key.ID,
			Attempt: len(*trace) + 1, StatusCode: status, ErrorType: errType, ErrorMessage: errMsg,
			ElapsedMS: r.opt.Now().Sub(attemptStart).Milliseconds(),
		})
	}

	br := newSSELineReader(resp.Body)
	var timeout atomic.Bool
	timer := time.AfterFunc(firstToken, func() { timeout.Store(true); cancel() })
	var first sseEvent
	var err error
	preamble := 0
	for {
		event, readErr := readSSEEvent(br)
		preamble += len(event.raw)
		if readErr == nil && preamble > maxSSEPreambleBytes {
			readErr = errSSEPreambleTooLarge
		}
		first.raw = append(first.raw, event.raw...)
		if readErr != nil {
			err = readErr
			break
		}
		if strings.TrimSpace(string(event.data)) != "" && !isMessagesPingEvent(event) {
			first.name, first.data = event.name, event.data
			break
		}
	}
	timer.Stop()
	if err != nil {
		if timeout.Load() {
			err = retry.ErrFirstTokenTimeout
		}
		cls := retry.Classify(retry.Result{Err: err})
		r.reportAttemptFailure(cand, key.ID, cls, err.Error())
		appendTrace(0, string(cls.Kind), err.Error())
		return outcomeNextChannel
	}
	if cls, isErr := parseMessagesSSEErrorEvent(first); isErr {
		appendTrace(0, string(cls.Kind), "upstream Messages stream error event")
		switch cls.Kind {
		case retry.KindRateLimited, retry.KindAuth:
			r.reportAttemptFailure(cand, key.ID, cls, "upstream Messages stream error event")
			return outcomeNextKey
		default:
			r.reportAttemptFailure(cand, key.ID, cls, "upstream Messages stream error event")
			return outcomeNextChannel
		}
	}

	r.reportAttemptSuccess(cand, key.ID)
	appendTrace(http.StatusOK, "", "")
	r.recordHit(c, hit, cand.Channel, key, cand.UpstreamModel, r.opt.Now().Sub(attemptStart))
	parseMessagesEventUsage(first.data, hit)

	w := newSSEWriter(c.Writer)
	w.header()
	w.writeFlush(first.raw)
	stopKeepalive := w.startKeepalive()
	defer stopKeepalive()

	sawStop := isMessagesStopEvent(first)
	for {
		event, rerr := readSSEEvent(br)
		if len(event.raw) > 0 {
			parseMessagesEventUsage(event.data, hit)
			if isMessagesStopEvent(event) {
				sawStop = true
			}
			if cls, isErr := parseMessagesSSEErrorEvent(event); isErr {
				r.opt.Logger.Error("upstream Messages stream error event",
					"kind", string(cls.Kind),
					"channel", cand.Channel.Name,
				)
			}
			w.writeFlush(event.raw)
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				if !sawStop {
					writeMessagesStreamError(w, "upstream stream interrupted: connection closed before message_stop")
				}
				return outcomeDone
			}
			r.opt.Logger.Error("upstream native Messages stream interrupted",
				"error", rerr.Error(),
				"channel", cand.Channel.Name,
			)
			writeMessagesStreamError(w, "upstream stream interrupted: "+rerr.Error())
			return outcomeDone
		}
	}
}

func parseMessagesSSEErrorEvent(event sseEvent) (retry.Classification, bool) {
	payload := strings.TrimSpace(string(event.data))
	if payload == "" || payload == "[DONE]" {
		return retry.Classification{}, false
	}
	var wire struct {
		Type  string `json:"type"`
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(payload), &wire); err != nil {
		return retry.Classification{}, false
	}
	if event.name != "error" && wire.Type != "error" {
		return retry.Classification{}, false
	}
	status := retry.StreamErrorStatus(wire.Error.Type, "")
	return classifyStreamError(status, payload), true
}

func isMessagesPingEvent(event sseEvent) bool {
	if event.name == "ping" {
		return true
	}
	var wire struct {
		Type string `json:"type"`
	}
	return json.Unmarshal(event.data, &wire) == nil && wire.Type == "ping"
}

func isMessagesStopEvent(event sseEvent) bool {
	if event.name == "message_stop" {
		return true
	}
	var wire struct {
		Type string `json:"type"`
	}
	return json.Unmarshal(event.data, &wire) == nil && wire.Type == "message_stop"
}

func parseMessagesEventUsage(data []byte, hit *hitRecord) {
	var event struct {
		Message *struct {
			Usage *usageWire `json:"usage"`
		} `json:"message"`
		Usage *usageWire `json:"usage"`
	}
	if err := json.Unmarshal(data, &event); err != nil {
		return
	}
	if event.Message != nil && event.Message.Usage != nil {
		mergeAnthropicUsage(*event.Message.Usage, hit)
	}
	if event.Usage != nil {
		mergeAnthropicUsage(*event.Usage, hit)
	}
}

// mergeAnthropicUsage 兼容 message_start 的初始 usage 与 message_delta 的累计 usage，
// 后到的正数覆盖先前值，避免 output_tokens 被 0 冲掉。
func mergeAnthropicUsage(usage usageWire, hit *hitRecord) {
	mergeUsage(usage.normalize(), hit)
}

func writeMessagesStreamError(w *sseWriter, message string) {
	payload, _ := json.Marshal(map[string]any{
		"type":  "error",
		"error": map[string]any{"type": "api_error", "message": message},
	})
	w.writeFlush([]byte("event: error\ndata: " + string(payload) + "\n\n"))
}
