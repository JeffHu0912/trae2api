package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"trae2api/internal/auth"
	"trae2api/internal/pool"
	"trae2api/internal/upstream"
)

// 额度监控查询到的剩余积分应回填到账号池，账号列表才能显示真实积分。
func TestAdminCreditsBackfillsPoolCredits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ide_user_ent_usage"):
			w.Write([]byte(`{"user_entitlement_pack_list":[{"entitlement_base_info":{"quota":{"credits_limit":500}},"usage":{"credits_amount":120}}]}`))
		case strings.HasSuffix(r.URL.Path, "/checkin_credits/status"):
			w.Write([]byte(`{"checked_in":false,"credits":200,"enable":true}`))
		default:
			http.Error(w, "not found: "+r.URL.Path, 404)
		}
	}))
	defer srv.Close()

	p := pool.New("")
	p.Add(&auth.Auth{UID: "u1", AccessToken: "at1", ExpiresAt: 9999999999})
	up := &upstream.Client{HTTP: srv.Client(), AgentHost: srv.URL, UgHost: srv.URL, OAuthHost: srv.URL}
	h := NewHandler(Config{Pool: p, Upstream: up, WorkMode: upstream.WorkModeDisabled})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/api/credits", nil))
	if rec.Code != 200 {
		t.Fatalf("credits status=%d body=%s", rec.Code, rec.Body.String())
	}
	var credits struct {
		Accounts []struct {
			Remain int64  `json:"remain"`
			Error  string `json:"error"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &credits); err != nil {
		t.Fatal(err)
	}
	if len(credits.Accounts) != 1 || credits.Accounts[0].Remain != 380 {
		t.Fatalf("credits response=%s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/api/accounts", nil))
	var accounts struct {
		Accounts []struct {
			Credits int64 `json:"credits"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &accounts); err != nil {
		t.Fatal(err)
	}
	if len(accounts.Accounts) != 1 || accounts.Accounts[0].Credits != 380 {
		t.Fatalf("accounts credits not backfilled: %s", rec.Body.String())
	}
}
