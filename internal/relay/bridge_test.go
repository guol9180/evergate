package relay

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// 协议分派表必须每类请求恰好命中一项，且 chat 请求不命中任何桥接；
// Responses 保留 R→CC 桥接，Messages / Gemini 只有原生 spec（无 convert）。
func TestBridgeSpecForMatchesExactlyOneProtocol(t *testing.T) {
	cases := []struct {
		protocol, wantErrType string
		wantBridging          bool
	}{
		{"chat", "", false},
		{"", "", false},
		{responsesProtocol, "responses_bridge", true},
		{messagesProtocol, "messages_native_required", false},
		{geminiProtocol, "gemini_native_required", false},
	}
	for _, tc := range cases {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		if tc.protocol != "" {
			c.Set("evergate.protocol", tc.protocol)
		}
		got, bridging := "", false
		if spec := bridgeSpecFor(c); spec != nil {
			bridging = spec.convert != nil
			if bridging {
				got = spec.convertErrType
			} else {
				got = spec.nativeErrType
			}
		}
		if got != tc.wantErrType || bridging != tc.wantBridging {
			t.Fatalf("protocol %q: got %q bridging=%v, want %q bridging=%v", tc.protocol, got, bridging, tc.wantErrType, tc.wantBridging)
		}
	}
}
