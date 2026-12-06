package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/abjelosevic88/pocket-homelab-wishlist/internal/pocket"
)

// A shop that turns robots away is handed to Pocket Lookout: Wishlist starts
// a "@price" watch there, reads the price back into the wish, and stops the
// watch when the wish is deleted.
func TestPriceHandedToLookout(t *testing.T) {
	shop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "checking your browser", http.StatusForbidden)
	}))
	t.Cleanup(shop.Close)

	var mu sync.Mutex
	var created []map[string]any
	var deleted []string
	price := "149.00"
	picked := "" // the price picked by hand in Lookout: the watch then holds that part's text
	lookout := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer plk_test" {
			http.Error(w, `{"error":"no"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/v1/watches":
			var in map[string]any
			_ = json.NewDecoder(r.Body).Decode(&in)
			created = append(created, in)
			fmt.Fprint(w, `{"id":41,"status":"new"}`)
		case r.Method == "GET" && r.URL.Path == "/api/v1/watches/41":
			if len(deleted) > 0 {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			fmt.Fprint(w, `{"id":41,"status":"ok","source":"wishlist"}`)
		case r.Method == "GET" && r.URL.Path == "/api/v1/watches/41/snapshot":
			if picked != "" {
				b, _ := json.Marshal(picked)
				fmt.Fprintf(w, `{"snapshot":{"taken_at":"2026-11-01T10:00:00Z","body":%s}}`, b)
				return
			}
			fmt.Fprintf(w, `{"snapshot":{"taken_at":"2026-11-01T10:00:00Z","body":"Price: %s EUR\nAvailability: sold out"}}`, price)
		case r.Method == "POST" && r.URL.Path == "/api/v1/watches/41/check":
			fmt.Fprint(w, `{"outcome":{"ok":true}}`)
		case r.Method == "DELETE" && r.URL.Path == "/api/v1/watches/41":
			deleted = append(deleted, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(lookout.Close)

	a := newApp(t, nil)
	a.ok(a.alice, "PUT", "/api/v1/settings", map[string]any{"lookout_mode": "direct", "lookout_url": lookout.URL, "lookout_token": "plk_test"})
	wi := a.ok(a.alice, "POST", "/api/v1/wishes", map[string]any{"title": "Tent", "url": shop.URL + "/tent", "price_text": "199", "currency": "EUR", "track_price": true})
	wid := num(wi, "id")
	got := a.ok(a.alice, "POST", fmt.Sprintf("/api/v1/wishes/%d/check", wid), nil)
	w := got["wish"].(map[string]any)
	if num(w, "lookout_watch_id") != 41 || num(w, "price") != 14900 || w["availability"] != "out_of_stock" || w["check_error"] != "" {
		t.Fatalf("after hand-off: %v (error %v)", w, got["error"])
	}
	mu.Lock()
	if len(created) != 1 || created[0]["selector"] != "@price" || created[0]["fetch_mode"] != "browser" || created[0]["notify_mode"] != "off" || !strings.Contains(created[0]["url"].(string), "/tent") {
		t.Fatalf("watch created with %v", created)
	}
	price = "129.00"
	mu.Unlock()
	// the next check reads Lookout, it does not start a second watch
	got = a.ok(a.alice, "POST", fmt.Sprintf("/api/v1/wishes/%d/check", wid), nil)
	if num(got["wish"].(map[string]any), "price") != 12900 {
		t.Fatalf("second check: %v", got["wish"])
	}
	mu.Lock()
	if len(created) != 1 {
		t.Fatalf("a second watch was created")
	}
	// the price picked by hand on the page in Lookout (a CSS selector, not "@price")
	picked = "\n 1.099,00\u00a0€ \n"
	mu.Unlock()
	got = a.ok(a.alice, "POST", fmt.Sprintf("/api/v1/wishes/%d/check", wid), nil)
	if w := got["wish"].(map[string]any); num(w, "price") != 109900 || w["check_error"] != "" {
		t.Fatalf("picked price: %v (error %v)", w, got["error"])
	}
	mu.Lock()
	picked = "Add to basket"
	mu.Unlock()
	got = a.ok(a.alice, "POST", fmt.Sprintf("/api/v1/wishes/%d/check", wid), nil)
	if e, _ := got["wish"].(map[string]any)["check_error"].(string); !strings.Contains(e, "Add to basket") {
		t.Fatalf("picked text without a price: %v", got["wish"])
	}
	// Bob's settings have no Lookout: his blocked shop stays a plain error
	bw := a.ok(a.bob, "POST", "/api/v1/wishes", map[string]any{"title": "Lamp", "url": shop.URL + "/lamp", "track_price": true})
	bg := a.ok(a.bob, "POST", fmt.Sprintf("/api/v1/wishes/%d/check", num(bw, "id")), nil)
	if num(bg["wish"].(map[string]any), "lookout_watch_id") != 0 || !strings.Contains(bg["error"].(string), "403") {
		t.Fatalf("Bob's wish went to Alice's Lookout: %v", bg)
	}
	a.expect(204, a.alice, "DELETE", fmt.Sprintf("/api/v1/wishes/%d", wid), nil)
	mu.Lock()
	defer mu.Unlock()
	if len(deleted) != 1 {
		t.Fatalf("watch not deleted with the wish: %v", deleted)
	}
}

func TestParsePriceText(t *testing.T) {
	p, c, av := pocket.ParsePriceText("Price: 1299.50 BAM\nAvailability: in stock")
	if p != "1299.50" || c != "BAM" || av != "in_stock" {
		t.Fatal(p, c, av)
	}
	if p, _, _ := pocket.ParsePriceText("nothing here"); p != "" {
		t.Fatal(p)
	}
}

// A new wish whose page shows no price is checked right away, so a shop that
// turns robots away goes to Lookout at once, not at the next price sweep.
func TestNewWishWithoutPriceGoesToLookout(t *testing.T) {
	shop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "checking your browser", http.StatusServiceUnavailable)
	}))
	t.Cleanup(shop.Close)
	var mu sync.Mutex
	made := 0
	lookout := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/v1/watches":
			made++
			fmt.Fprint(w, `{"id":7,"status":"new"}`)
		case r.Method == "GET" && r.URL.Path == "/api/v1/watches/7":
			fmt.Fprint(w, `{"id":7,"status":"ok"}`)
		case r.Method == "GET" && r.URL.Path == "/api/v1/watches/7/snapshot":
			fmt.Fprint(w, `{"snapshot":{"taken_at":"2026-12-06T10:00:00Z","body":"£333.00"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(lookout.Close)

	a := newApp(t, nil)
	a.ok(a.alice, "PUT", "/api/v1/settings", map[string]any{"lookout_mode": "direct", "lookout_url": lookout.URL, "lookout_token": "plk_test"})
	wi := a.ok(a.alice, "POST", "/api/v1/wishes", map[string]any{"title": "CPU", "url": shop.URL + "/dp/1", "track_price": true})
	a.s.WaitChecks()
	got := a.ok(a.alice, "GET", fmt.Sprintf("/api/v1/wishes/%d", num(wi, "id")), nil)
	w, _ := got["wish"].(map[string]any)
	if w == nil {
		w = got
	}
	if num(w, "lookout_watch_id") != 7 || num(w, "price") != 33300 || w["currency"] != "GBP" {
		t.Fatalf("new wish without a price: %v", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if made != 1 {
		t.Fatalf("%d watches made", made)
	}
}

// When Lookout's check fails (a robot check this time), Wishlist reads the
// shop page itself, and the price stands without an error.
func TestLookoutFailsWishlistReadsItself(t *testing.T) {
	var mu sync.Mutex
	blocked := true
	shop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if blocked {
			http.Error(w, "robot check", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><head><title>KVM</title></head><body><div id="corePrice_feature_div"><span class="a-offscreen">$115.99</span></div></body></html>`)
	}))
	t.Cleanup(shop.Close)
	lookout := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/v1/watches":
			fmt.Fprint(w, `{"id":9,"status":"new"}`)
		case r.Method == "GET" && r.URL.Path == "/api/v1/watches/9":
			fmt.Fprint(w, `{"id":9,"status":"error","last_error":"the shop showed a robot check instead of the page this time"}`)
		case r.Method == "POST" && r.URL.Path == "/api/v1/watches/9/check":
			fmt.Fprint(w, `{"outcome":{"ok":false}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(lookout.Close)

	a := newApp(t, nil)
	a.ok(a.alice, "PUT", "/api/v1/settings", map[string]any{"lookout_mode": "direct", "lookout_url": lookout.URL, "lookout_token": "plk_test"})
	wi := a.ok(a.alice, "POST", "/api/v1/wishes", map[string]any{"title": "KVM", "url": shop.URL + "/dp/9", "track_price": true})
	a.s.WaitChecks()
	mu.Lock()
	blocked = false
	mu.Unlock()
	got := a.ok(a.alice, "POST", fmt.Sprintf("/api/v1/wishes/%d/check", num(wi, "id")), nil)
	w := got["wish"].(map[string]any)
	if num(w, "lookout_watch_id") != 9 || num(w, "price") != 11599 || w["check_error"] != "" {
		t.Fatalf("Lookout failed, own read: %v (error %v)", w, got["error"])
	}
}
