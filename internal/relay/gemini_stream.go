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

// streamNativeGeminiResponse 透传 Gemini SSE（data-only 帧、无 [DONE]、EOF 终止）。
func (r *Relay) streamNativeGeminiResponse(c *gin.Context, resp *http.Response, key *store.ChannelKey, cand router.Candidate, firstToken time.Duration, cancel context.CancelFunc, trace *[]store.RetryAttempt, hit *hitRecord, attemptStart time.Time) attemptOutcome {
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
		first, err = readSSEEvent(br)
		preamble += len(first.raw)
		if err == nil && preamble > maxSSEPreambleBytes {
			err = errSSEPreambleTooLarge
		}
		if err != nil || strings.TrimSpace(string(first.data)) != "" {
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
	if cls, isErr := parseGeminiSSEErrorEvent(first); isErr {
		appendTrace(0, string(cls.Kind), "upstream Gemini stream error event")
		switch cls.Kind {
		case retry.KindRateLimited, retry.KindAuth:
			r.reportAttemptFailure(cand, key.ID, cls, "upstream Gemini stream error event")
			return outcomeNextKey
		default:
			r.reportAttemptFailure(cand, key.ID, cls, "upstream Gemini stream error event")
			return outcomeNextChannel
		}
	}

	r.reportAttemptSuccess(cand, key.ID)
	appendTrace(http.StatusOK, "", "")
	r.recordHit(c, hit, cand.Channel, key, cand.UpstreamModel, r.opt.Now().Sub(attemptStart))
	parseGeminiUsage(first.data, hit)

	w := newSSEWriter(c.Writer)
	w.header()
	w.writeFlush(first.raw)
	stopKeepalive := w.startKeepalive()
	defer stopKeepalive()

	for {
		event, rerr := readSSEEvent(br)
		if len(event.raw) > 0 {
			parseGeminiUsage(event.data, hit)
			if cls, isErr := parseGeminiSSEErrorEvent(event); isErr {
				r.opt.Logger.Error("upstream Gemini stream error event",
					"kind", string(cls.Kind),
					"channel", cand.Channel.Name,
				)
			}
			w.writeFlush(event.raw)
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				return outcomeDone
			}
			r.opt.Logger.Error("upstream native Gemini stream interrupted",
				"error", rerr.Error(),
				"channel", cand.Channel.Name,
			)
			w.writeFlush(geminiErrorFrame("upstream stream interrupted: " + rerr.Error()))
			return outcomeDone
		}
	}
}

func parseGeminiSSEErrorEvent(event sseEvent) (retry.Classification, bool) {
	payload := strings.TrimSpace(string(event.data))
	if payload == "" || payload == "[DONE]" {
		return retry.Classification{}, false
	}
	var wire struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(payload), &wire); err != nil {
		return retry.Classification{}, false
	}
	if wire.Error.Code == 0 && wire.Error.Status == "" {
		return retry.Classification{}, false
	}
	status := wire.Error.Code
	if status < 400 || status > 599 {
		status = http.StatusBadGateway
	}
	return classifyStreamError(status, payload), true
}
