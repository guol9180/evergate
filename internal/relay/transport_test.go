package relay

import (
	"testing"
	"time"

	"evergate/internal/httpproxy"
)

// 分桶语义由代理注册表负责：relay 只负责把连接超时归并到 5s 档位再向注册表取 Transport。
func TestTransportBucketSharesNearbyTimeouts(t *testing.T) {
	r := New(Options{Proxy: httpproxy.NewRegistry()})
	if a, b := r.transport(3*time.Second), r.transport(5*time.Second); a != b {
		t.Fatal("3s and 5s should share the 5s bucket")
	}
	if a, c := r.transport(5*time.Second), r.transport(6*time.Second); a == c {
		t.Fatal("6s should land in the 10s bucket")
	}
	if z, a := r.transport(0), r.transport(transportBucket); z != a {
		t.Fatal("zero timeout should fall back to the first bucket")
	}
}

// 未注入注册表时也按桶复用直连 Transport，保证独立部署能复用 TCP/TLS 连接。
func TestTransportWithoutRegistryFallsBackToDirect(t *testing.T) {
	r := New(Options{})
	a, b := r.transport(3*time.Second), r.transport(7*time.Second)
	if a == nil || b == nil {
		t.Fatal("direct fallback must return a transport")
	}
	if a == b {
		t.Fatal("different buckets must not share a transport")
	}
	if again := r.transport(4 * time.Second); again != a {
		t.Fatal("same bucket must reuse the direct transport")
	}
}
