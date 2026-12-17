package payments

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ibs-next/backend/internal/models"
)

func TestResolveNowPaymentsBaseURL(t *testing.T) {
	if got := resolveNowPaymentsBaseURL(&models.SibVPNSettings{}); got != "https://api.nowpayments.io" {
		t.Fatalf("default base = %q", got)
	}
	if got := resolveNowPaymentsBaseURL(&models.SibVPNSettings{NowPaymentsSandbox: true}); got != "https://api-sandbox.nowpayments.io" {
		t.Fatalf("sandbox base = %q", got)
	}
	if got := resolveNowPaymentsBaseURL(&models.SibVPNSettings{NowPaymentsBaseURL: "https://np.example.workers.dev/"}); got != "https://np.example.workers.dev" {
		t.Fatalf("custom base = %q", got)
	}
}

func TestBuildHTTPClientProxyValidation(t *testing.T) {
	if _, err := buildHTTPClient(""); err != nil {
		t.Fatalf("empty proxy failed: %v", err)
	}
	if _, err := buildHTTPClient("socks5://user:pass@1.2.3.4:1080"); err != nil {
		t.Fatalf("socks5 proxy failed: %v", err)
	}
	if _, err := buildHTTPClient("http://1.2.3.4:8080"); err != nil {
		t.Fatalf("http proxy failed: %v", err)
	}
	if _, err := buildHTTPClient("ftp://1.2.3.4:21"); err == nil {
		t.Fatalf("expected error for unsupported ftp scheme")
	}
}

func TestCreateNowPaymentsInvoiceViaCustomBaseURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/invoice" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("missing x-api-key")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":          "inv-99",
			"invoice_url": "https://nowpayments.io/payment/?iid=inv-99",
		})
	}))
	defer srv.Close()

	cfg := &models.SibVPNSettings{
		NowPaymentsAPIKey:  "test-key",
		NowPaymentsBaseURL: srv.URL,
	}
	res, err := CreateNowPaymentsInvoice(context.Background(), cfg, "ord-1", 5.0, "Test Plan", "https://ibsx.sibvpn.com/api/v1/sibvpn/webhook/nowpayments")
	if err != nil {
		t.Fatalf("CreateNowPaymentsInvoice failed: %v", err)
	}
	if res.ExternalID != "inv-99" || res.PayURL == "" {
		t.Fatalf("unexpected result: %+v", res)
	}
}
