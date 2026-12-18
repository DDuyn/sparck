package tests

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dduyn/sparck/internal/web"
)

// request sends a request to a server mounted at addr, with host as the Host
// header and the given header pairs.
func request(t *testing.T, addr, method, host string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	h, err := web.New(openBasic(t), addr)
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	req := httptest.NewRequest(method, "/", nil)
	req.Host = host
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestProtectionAllowsPlainGet(t *testing.T) {
	rec := request(t, "127.0.0.1:8080", "GET", "127.0.0.1:8080")
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestProtectionAcceptsLoopbackAliasesOnTheSamePort(t *testing.T) {
	for _, host := range []string{"localhost:8080", "127.0.0.1:8080", "[::1]:8080"} {
		if rec := request(t, "127.0.0.1:8080", "GET", host); rec.Code != http.StatusOK {
			t.Errorf("Host %q: status = %d, want 200", host, rec.Code)
		}
	}
}

func TestProtectionRejectsForeignHost(t *testing.T) {
	for _, host := range []string{"evil.example.com", "evil.example.com:8080", "localhost:9999", "127.0.0.1"} {
		if rec := request(t, "127.0.0.1:8080", "GET", host); rec.Code != http.StatusForbidden {
			t.Errorf("Host %q: status = %d, want 403", host, rec.Code)
		}
	}
}

func TestProtectionHostMatchingConfiguredAddrPasses(t *testing.T) {
	if rec := request(t, "sparck.lan:8080", "GET", "sparck.lan:8080"); rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestProtectionRejectsMutationWithForeignOrMissingOrigin(t *testing.T) {
	const addr = "127.0.0.1:8080"
	cases := map[string][]string{
		"no origin":                  nil,
		"foreign origin":             {"Origin", "https://evil.example.com"},
		"null origin":                {"Origin", "null"},
		"foreign referer":            {"Referer", "https://evil.example.com/form"},
		"same host name, other port": {"Origin", "http://127.0.0.1:9999"},
	}
	for name, headers := range cases {
		for _, method := range []string{"POST", "PUT", "DELETE"} {
			if rec := request(t, addr, method, addr, headers...); rec.Code != http.StatusForbidden {
				t.Errorf("%s %s: status = %d, want 403", method, name, rec.Code)
			}
		}
	}
}

func TestProtectionRejectsMutationWithForeignHostEvenWithMatchingOrigin(t *testing.T) {
	rec := request(t, "127.0.0.1:8080", "POST", "evil.example.com", "Origin", "http://evil.example.com")
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestProtectionLetsMutationWithOwnOriginOrRefererThrough(t *testing.T) {
	const addr = "127.0.0.1:8080"
	for _, headers := range [][]string{
		{"Origin", "http://127.0.0.1:8080"},
		{"Origin", "http://localhost:8080"},
		{"Referer", "http://127.0.0.1:8080/settings"},
	} {
		if rec := request(t, addr, "POST", addr, headers...); rec.Code == http.StatusForbidden {
			t.Errorf("%v: rejected, want it to pass", headers)
		}
	}
}
