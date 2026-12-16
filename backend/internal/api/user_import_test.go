package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBulkImportUsersTXTAndCSV(t *testing.T) {
	srv, st := setupTestClientServer(t, true)
	h := srv.Handler()
	ctx := context.Background()

	// Login as admin to get Bearer token
	loginBody, _ := json.Marshal(map[string]string{"username": "admin", "password": "admin123"})
	lreq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	lrec := httptest.NewRecorder()
	h.ServeHTTP(lrec, lreq)
	if lrec.Code != http.StatusOK {
		t.Fatalf("admin login failed: %d %s", lrec.Code, lrec.Body.String())
	}
	var lresp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(lrec.Body.Bytes(), &lresp)

	// 1. Test TXT colon-separated dry run
	txtPayload, _ := json.Marshal(UserImportRequest{
		Content:      "# comment line\nuser_a:pass111\nuser_b:pass222\ndemo_vpn:dup\n",
		Delimiter:    "auto",
		ConflictMode: "skip",
		DryRun:       true,
	})
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/users/import", bytes.NewReader(txtPayload))
	req1.Header.Set("Authorization", "Bearer "+lresp.Token)
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200 dry-run, got %d: %s", rec1.Code, rec1.Body.String())
	}
	var rep1 UserImportReport
	_ = json.Unmarshal(rec1.Body.Bytes(), &rep1)
	if rep1.Created != 2 || rep1.Skipped != 1 {
		t.Fatalf("expected dry-run created=2 skipped=1, got created=%d skipped=%d", rep1.Created, rep1.Skipped)
	}

	// 2. Test real CSV import with headers (group, full_name, phone, traffic_gb)
	csvContent := "username,password,group,full_name,phone,traffic_gb\ncsv_u1,secret1,1-Month-Unlimited,Ali Rezaei,09120001111,0\ncsv_u2,secret2,1-Month-50GB,Sara,09120002222,25\n"
	csvPayload, _ := json.Marshal(UserImportRequest{
		Content:      csvContent,
		Delimiter:    "comma",
		ConflictMode: "skip",
		DryRun:       false,
	})
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/users/import", bytes.NewReader(csvPayload))
	req2.Header.Set("Authorization", "Bearer "+lresp.Token)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 csv import, got %d: %s", rec2.Code, rec2.Body.String())
	}
	var rep2 UserImportReport
	_ = json.Unmarshal(rec2.Body.Bytes(), &rep2)
	if rep2.Created != 2 || rep2.SaveID == "" {
		t.Fatalf("expected 2 created users + save_id, got %+v", rep2)
	}

	u2, err := st.GetUserByUsername(ctx, "csv_u2")
	if err != nil {
		t.Fatalf("csv_u2 not found in store: %v", err)
	}
	if u2.FullName != "Sara" || u2.TrafficLimitBytes != 25*1024*1024*1024 {
		t.Fatalf("unexpected csv_u2 fields: name=%q limit=%d", u2.FullName, u2.TrafficLimitBytes)
	}
}
