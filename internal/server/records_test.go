package server

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
)

// The pocket:records contract (docs/records.md in pocket-homelab-core): Bob's
// wishes, cut down to the listed fields; never Alice's, never a note, a
// link, a picture or who a gift is for; the scope reaches this route and
// nothing else. POCKET_RECORDS_FIXTURE=<file> writes the answer (test data
// only) for Pocket Insights' fixture.
func TestRecordsContract(t *testing.T) {
	a := moveLinks(t)
	const secret = "SECRET-NOTE-kept-in-the-app"
	al := a.ok(a.alice, "POST", "/api/v1/lists", map[string]any{"name": "Alice's list"})
	a.ok(a.alice, "POST", "/api/v1/wishes", map[string]any{"list_id": num(al, "id"), "title": "Alice's boots", "price": 12000, "no_lookup": true})
	mine := a.ok(a.bob, "POST", "/api/v1/lists", map[string]any{"name": "Workshop"})
	gifts := a.ok(a.bob, "POST", "/api/v1/lists", map[string]any{"name": "Gift ideas", "kind": "gifts", "recipient": "Grandma Secretname"})
	printer := a.ok(a.bob, "POST", "/api/v1/wishes", map[string]any{"list_id": num(mine, "id"), "title": "3D printer", "store": "Prusa", "price": 79900,
		"currency": "EUR", "target_price": 69900, "priority": 3, "quantity": 1, "tags": "making, tools", "notes": secret,
		"url": "https://shop.example.com/p?token=abc", "no_lookup": true})
	scarf := a.ok(a.bob, "POST", "/api/v1/wishes", map[string]any{"list_id": num(gifts, "id"), "title": "Wool scarf", "price": 4550, "currency": "BAM", "no_lookup": true})
	if _, err := a.st.DB.Exec(`UPDATE wishes SET status = 'bought', bought_at = '2026-11-28', bought_price = 4200, bought_currency = 'BAM',
		bought_store = 'Market', inventory_item_id = 41, money_tx_id = 9001, lowest_price = 4200 WHERE id = ?`, num(scarf, "id")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.st.DB.Exec(`UPDATE wishes SET lowest_price = 74900 WHERE id = ?`, num(printer, "id")); err != nil {
		t.Fatal(err)
	}

	code, body := a.raw("pcx_bob_records", "GET", core.RecordsPath, "", nil)
	if code != 200 {
		t.Fatalf("records → %d %s", code, body)
	}
	var out struct {
		Format   string `json:"format"`
		Filtered bool   `json:"filtered"`
		Meta     struct {
			App           string `json:"app"`
			SchemaVersion string `json:"schema_version"`
		} `json:"meta"`
		Changes []struct {
			Kind   string         `json:"kind"`
			ID     string         `json:"id"`
			Record map[string]any `json:"record"`
		} `json:"changes"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	if out.Format != "pocket-records/1" || out.Meta.SchemaVersion != "1" || !out.Filtered || out.Meta.App != "pocket-wishlist" || len(out.Changes) != 2 {
		t.Fatalf("answer: %s", body)
	}
	seen := map[string]bool{}
	for _, c := range out.Changes {
		for _, p := range core.RecordPaths(c.Record) {
			seen[c.Kind+"."+p] = true
		}
	}
	for _, k := range records.Kinds {
		for _, f := range k.Fields {
			if !seen[k.Kind+"."+f] {
				t.Errorf("%s.%s is listed but in no record", k.Kind, f)
			}
		}
	}
	if s := out.Changes[1].Record; s["status"] != "bought" || s["bought_price"] != 4200.0 || s["money_tx_id"] != 9001.0 || s["list_kind"] != "gifts" {
		t.Fatalf("scarf: %v", s)
	}
	for _, bad := range []string{secret, "token=abc", "Secretname", "Alice", "notes", "url", "recipient", "image"} {
		if strings.Contains(string(body), bad) {
			t.Errorf("the answer carries %q", bad)
		}
	}

	// the scope reaches this route and nothing else; move:export does not reach it
	for _, c := range []struct {
		tok, method, path string
		want              int
	}{
		{"pcx_bob_records", "GET", "/api/v1/export.json", 403},
		{"pcx_bob_records", "GET", core.PortablePath, 403},
		{"pcx_bob_records", "GET", "/api/v1/wishes", 403},
		{"pcx_bob_export", "GET", core.RecordsPath, 403},
		{"pcx_bob_read", "GET", core.RecordsPath, 403},
	} {
		if code, b := a.raw(c.tok, c.method, c.path, "", nil); code != c.want {
			t.Errorf("%s %s %s → %d, want %d (%s)", c.tok, c.method, c.path, code, c.want, b)
		}
	}

	if p := os.Getenv("POCKET_RECORDS_FIXTURE"); p != "" {
		var pretty any
		_ = json.Unmarshal(body, &pretty)
		b, _ := json.MarshalIndent(pretty, "", " ")
		if err := os.WriteFile(p, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
