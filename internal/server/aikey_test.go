package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/abjelosevic88/pocket-homelab-wishlist/internal/config"
)

// fakeAI is a Pocket Core whose Pocket AI has no Anthropic API key for
// apps: background requests get 403 api_key_required, the others an answer.
type fakeAI struct {
	*httptest.Server
	mu    sync.Mutex
	calls []bool // background flag of each inference request
}

const setupURL = "https://ai.test/settings/app-defaults#api-key"

func newFakeAI(t *testing.T) *fakeAI {
	f := &fakeAI{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/links/status":
			io.WriteString(w, `[{"app":"ai","scope":"inference:write","on":true,"state":"on"}]`)
		case "/api/v1/links/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "pcx_ai", "url": f.URL})
		case "/api/v1/inference/models":
			_ = json.NewEncoder(w).Encode(map[string]any{"models": []any{}, "api_key": false, "setup_url": setupURL})
		case "/api/v1/inference":
			var in struct {
				System     string
				Background bool
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			f.mu.Lock()
			f.calls = append(f.calls, in.Background)
			f.mu.Unlock()
			if in.Background {
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "This runs by itself, so it needs an Anthropic API key.", "code": "api_key_required", "setup_url": setupURL})
				return
			}
			answer := `{"offers":[],"summary":"Nothing exact this time."}`
			if strings.Contains(in.System, "plan web searches") {
				answer = `{"product":"Acme X100 Headphones","queries":[{"q":"Acme X100 price","language":"en"}]}`
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"text": answer})
		default:
			io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeAI) seen() []bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]bool(nil), f.calls...)
}

// "Keep hunting" hunts run by themselves, so they ask Pocket AI as
// background work. Without an API key the hunt ends quietly: not failed,
// not counted as run (it stays due), a notice is kept, and the person's
// other due hunts wait. A hunt the person starts runs as before.
func TestAutoHuntNeedsAPIKey(t *testing.T) {
	hw := newHuntWorld(t)
	f := newFakeAI(t)
	a := newApp(t, func(c *config.Config) { c.CoreURL, c.CoreRegistrationKey, c.HuntsPerRun = f.URL, "key", 3 })
	ctx := context.Background()
	uid := a.ids["Alice"]
	a.ok(a.alice, "PUT", "/api/v1/settings", map[string]any{"ai_provider": "pocket", "search_url": hw.search.URL, "home_currency": "EUR"})

	// the person's hunts: not background
	var ids []int64
	for _, q := range []string{"Acme X100 Headphones", "Acme X200 Headphones"} {
		id := num(a.expect(202, a.alice, "POST", "/api/v1/hunt", map[string]any{"query": q, "auto": true}), "id")
		if w := a.waitHunt(id); w["hunt_status"] != "done" || w["hunt_ai"] != "pocket" {
			t.Fatalf("person's hunt = %v / %v / %v", w["hunt_status"], w["hunt_error"], w["hunt_ai"])
		}
		ids = append(ids, id)
	}
	for _, b := range f.seen() {
		if b {
			t.Fatalf("a hunt the person started asked as background: %v", f.seen())
		}
	}
	before := len(f.seen())

	// both are due again: the round asks once, is refused, and stops for Alice
	if _, err := a.st.DB.Exec(`UPDATE wishes SET hunt_at = '2000-01-01T00:00:00Z' WHERE user_id = ?`, uid); err != nil {
		t.Fatal(err)
	}
	a.s.autoHunts(ctx)
	if got := f.seen()[before:]; len(got) != 1 || !got[0] {
		t.Fatalf("automatic round inference calls (background flags) = %v", got)
	}
	for _, id := range ids {
		w := a.ok(a.alice, "GET", fmt.Sprintf("/api/v1/wishes/%d", id), nil)["wish"].(map[string]any)
		if w["hunt_status"] != "done" || w["hunt_error"] != "" || w["hunt_step"] != "" || w["hunt_summary"] != "Nothing exact this time." {
			t.Fatalf("wish %d after the refused round = %v / %q / %q / %q", id, w["hunt_status"], w["hunt_error"], w["hunt_step"], w["hunt_summary"])
		}
	}
	var at string
	_ = a.st.DB.QueryRow(`SELECT hunt_at FROM wishes WHERE id = ?`, ids[0]).Scan(&at)
	if at != "2000-01-01T00:00:00Z" {
		t.Fatalf("the refused hunt moved its schedule: %q", at)
	}
	if n := a.s.aiKeyNotice(ctx, uid); n == nil || n.SetupURL != setupURL {
		t.Fatalf("notice = %+v", n)
	}
	st := a.ok(a.alice, "GET", "/api/v1/ai/status", nil)
	if st["api_key"] != false || st["setup_url"] != setupURL {
		t.Fatalf("ai status = %v", st)
	}
}
