package payments

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ibs-next/backend/internal/models"
)

// InvoiceResult represents the checkout URL & external payment ID returned by NOWPayments or CoinPayments.
type InvoiceResult struct {
	ExternalID string
	PayURL     string
}

var httpClient = &http.Client{Timeout: 15 * time.Second}

// CreateNowPaymentsInvoice creates an automatic crypto payment invoice via NOWPayments REST API v1.
func CreateNowPaymentsInvoice(
	ctx context.Context,
	cfg *models.SibVPNSettings,
	orderID string,
	amountUSD float64,
	description string,
	callbackURL string,
) (*InvoiceResult, error) {
	if strings.TrimSpace(cfg.NowPaymentsAPIKey) == "" {
		return nil, fmt.Errorf("NOWPayments API key is not configured")
	}
	base := "https://api.nowpayments.io"
	if cfg.NowPaymentsSandbox {
		base = "https://api-sandbox.nowpayments.io"
	}

	payload := map[string]any{
		"price_amount":      round2(amountUSD),
		"price_currency":    "usd",
		"order_id":          orderID,
		"order_description": description,
	}
	if strings.TrimSpace(callbackURL) != "" {
		payload["ipn_callback_url"] = callbackURL
	}

	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/invoice", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-api-key", strings.TrimSpace(cfg.NowPaymentsAPIKey))
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("NOWPayments request failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("NOWPayments error (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var out struct {
		ID         any    `json:"id"`
		InvoiceURL string `json:"invoice_url"`
		Message    string `json:"message"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("NOWPayments response parse error: %w", err)
	}
	if out.InvoiceURL == "" {
		return nil, fmt.Errorf("NOWPayments did not return invoice_url: %s", out.Message)
	}
	return &InvoiceResult{
		ExternalID: fmt.Sprintf("%v", out.ID),
		PayURL:     out.InvoiceURL,
	}, nil
}

// VerifyNowPaymentsSignature validates NOWPayments x-nowpayments-sig (HMAC-SHA512 over recursively sorted JSON).
func VerifyNowPaymentsSignature(rawBody []byte, ipnSecret, signatureHeader string) bool {
	secret := strings.TrimSpace(ipnSecret)
	sig := strings.ToLower(strings.TrimSpace(signatureHeader))
	if secret == "" || sig == "" {
		return false
	}
	var obj map[string]any
	if err := json.Unmarshal(rawBody, &obj); err != nil {
		return false
	}
	canonical := marshalSortedJSON(obj)
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write(canonical)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(sig))
}

// CreateCoinPaymentsTransaction creates an automatic crypto transaction via CoinPayments API v1.
func CreateCoinPaymentsTransaction(
	ctx context.Context,
	cfg *models.SibVPNSettings,
	orderID string,
	amountUSD float64,
	buyerEmail string,
	itemName string,
	ipnURL string,
) (*InvoiceResult, error) {
	pubKey := strings.TrimSpace(cfg.CoinPaymentsPublicKey)
	privKey := strings.TrimSpace(cfg.CoinPaymentsPrivateKey)
	if pubKey == "" || privKey == "" {
		return nil, fmt.Errorf("CoinPayments public/private keys are not configured")
	}
	currency2 := strings.TrimSpace(cfg.CoinPaymentsCurrency)
	if currency2 == "" {
		currency2 = "USDT.TRC20"
	}
	if strings.TrimSpace(buyerEmail) == "" {
		buyerEmail = "customer@sibvpn.com"
	}

	form := url.Values{}
	form.Set("version", "1")
	form.Set("cmd", "create_transaction")
	form.Set("key", pubKey)
	form.Set("format", "json")
	form.Set("amount", strconv.FormatFloat(round2(amountUSD), 'f', 2, 64))
	form.Set("currency1", "USD")
	form.Set("currency2", currency2)
	form.Set("buyer_email", buyerEmail)
	form.Set("item_name", itemName)
	form.Set("invoice", orderID)
	form.Set("custom", orderID)
	if strings.TrimSpace(ipnURL) != "" {
		form.Set("ipn_url", ipnURL)
	}

	encoded := form.Encode()
	mac := hmac.New(sha512.New, []byte(privKey))
	mac.Write([]byte(encoded))
	hmacSig := hex.EncodeToString(mac.Sum(nil))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://www.coinpayments.net/api.php", strings.NewReader(encoded))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HMAC", hmacSig)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("CoinPayments request failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	var out struct {
		Error  string `json:"error"`
		Result struct {
			TxnID       string `json:"txn_id"`
			CheckoutURL string `json:"checkout_url"`
			StatusURL   string `json:"status_url"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("CoinPayments parse error: %w", err)
	}
	if out.Error != "ok" {
		return nil, fmt.Errorf("CoinPayments error: %s", out.Error)
	}
	payURL := out.Result.CheckoutURL
	if payURL == "" {
		payURL = out.Result.StatusURL
	}
	if payURL == "" {
		return nil, fmt.Errorf("CoinPayments returned empty checkout_url")
	}
	return &InvoiceResult{
		ExternalID: out.Result.TxnID,
		PayURL:     payURL,
	}, nil
}

// VerifyCoinPaymentsIPN validates CoinPayments HMAC header (HMAC-SHA512 over raw POST body with IPN Secret).
func VerifyCoinPaymentsIPN(rawBody []byte, ipnSecret, hmacHeader string) bool {
	secret := strings.TrimSpace(ipnSecret)
	sig := strings.ToLower(strings.TrimSpace(hmacHeader))
	if secret == "" || sig == "" {
		return false
	}
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(sig))
}

func marshalSortedJSON(v any) []byte {
	switch val := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var buf bytes.Buffer
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			kb, _ := json.Marshal(k)
			buf.Write(kb)
			buf.WriteByte(':')
			buf.Write(marshalSortedJSON(val[k]))
		}
		buf.WriteByte('}')
		return buf.Bytes()
	case []any:
		var buf bytes.Buffer
		buf.WriteByte('[')
		for i, item := range val {
			if i > 0 {
				buf.WriteByte(',')
			}
			buf.Write(marshalSortedJSON(item))
		}
		buf.WriteByte(']')
		return buf.Bytes()
	default:
		b, _ := json.Marshal(val)
		return b
	}
}

func round2(v float64) float64 {
	if v < 0.5 {
		return 1.0
	}
	return float64(int(v*100+0.5)) / 100.0
}
