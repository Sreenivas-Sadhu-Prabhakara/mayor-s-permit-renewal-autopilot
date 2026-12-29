package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	// The API tests do not need the embedded UI; an empty FS stands in for it.
	return httptest.NewServer(NewServer(store, fstest.MapFS{}))
}

func do(t *testing.T, ts *httptest.Server, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, ts.URL+path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func TestStateStartsEmptyAndNotAllClear(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	code, st := do(t, ts, "GET", "/api/state", nil)
	if code != 200 {
		t.Fatalf("state returned %d", code)
	}
	rd := st["readiness"].(map[string]any)
	if rd["allGatesInHand"].(bool) {
		t.Fatal("an empty register must not report all gates in hand")
	}
}

func TestEstimateEndpointParsesTypedCommasAndStampsDraft(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	// gross typed as a grouped string, as the form sends it.
	code, est := do(t, ts, "POST", "/api/estimate", map[string]any{
		"revenue": []map[string]any{{"label": "Rooms", "class": "contractor", "gross": "1,500,000", "ratePpm": 0}},
		"fees":    []map[string]any{},
	})
	if code != 200 {
		t.Fatalf("estimate returned %d: %v", code, est)
	}
	if est["draft"].(bool) != true {
		t.Fatal("an unconfirmed estimate must be DRAFT")
	}
	// 0.5% of 1,500,000 = 7,500.00, returned as a formatted string.
	if est["businessTax"].(string) != "7,500.00" {
		t.Fatalf("business tax = %v, want 7,500.00", est["businessTax"])
	}
}

func TestEstimateEndpointRefusesAMalformedAmount(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	code, out := do(t, ts, "POST", "/api/estimate", map[string]any{
		"revenue": []map[string]any{{"class": "contractor", "gross": "1,5"}},
	})
	if code != 400 {
		t.Fatalf("a malformed amount must be refused with 400, got %d: %v", code, out)
	}
	if !strings.Contains(out["error"].(string), "1,5") {
		t.Fatalf("the error should name what was typed: %v", out["error"])
	}
}

func TestDocumentLifecycleRoundTripsThroughTheAPI(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	code, _ := do(t, ts, "POST", "/api/preset?all=1", nil)
	if code != 200 {
		t.Fatalf("adding presets returned %d", code)
	}
	code, st := do(t, ts, "PUT", "/api/document", map[string]any{
		"kind": "mayors-permit", "number": "BP-2027-9", "status": "obtained", "expiresOn": "2027-12-31",
	})
	if code != 200 {
		t.Fatalf("put document returned %d", code)
	}
	board := st["board"].([]any)
	found := false
	for _, row := range board {
		d := row.(map[string]any)["document"].(map[string]any)
		if d["kind"] == "mayors-permit" && d["number"] == "BP-2027-9" {
			found = true
		}
	}
	if !found {
		t.Fatal("the saved document should appear on the board")
	}
}

func TestSettingsRejectAnImpossibleRate(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	code, _ := do(t, ts, "PUT", "/api/settings", map[string]any{
		"deadlineMonth": 1, "deadlineDay": 20,
		"tiers": map[string]any{"noticeDays": 60, "warnDays": 30, "urgentDays": 7},
		"late":  map[string]any{"surchargePpm": 2000000, "interestPpm": 20000, "interestCapMonths": 36},
	})
	if code != 400 {
		t.Fatalf("a surcharge rate above 100%% must be refused, got %d", code)
	}
}
