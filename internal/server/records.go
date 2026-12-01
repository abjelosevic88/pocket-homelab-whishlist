package server

import (
	"net/http"
	"strconv"
	"strings"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-wishlist/internal/store"
)

// records is what a reader that only analyses (Pocket Insights) may read
// under pocket:records (docs/records.md in pocket-homelab-core): the
// person's own wishes, cut down to these fields. Never notes, links,
// pictures, who a gift is for, who reserved what, or the hunt's text.
var records = &core.Records{
	Schema: "1",
	Kinds: []core.RecordKind{{
		Kind: "wish",
		Fields: []string{"id", "list_id", "list_name", "list_kind", "title", "store", "tags[]", "price", "currency",
			"target_price", "lowest_price", "priority", "quantity", "status", "created_at", "updated_at",
			"bought_at", "bought_price", "bought_currency", "bought_store", "inventory_item_id", "money_tx_id"},
	}},
}

// recordWish is one wish as Insights may see it (money in minor units).
type recordWish struct {
	ID              int64    `json:"id"`
	ListID          int64    `json:"list_id"`
	ListName        string   `json:"list_name"`
	ListKind        string   `json:"list_kind"` // mine | gifts
	Title           string   `json:"title"`
	Store           string   `json:"store"`
	Tags            []string `json:"tags"`
	Price           int64    `json:"price"`
	Currency        string   `json:"currency"`
	TargetPrice     int64    `json:"target_price"`
	LowestPrice     int64    `json:"lowest_price"`
	Priority        int      `json:"priority"`
	Quantity        int      `json:"quantity"`
	Status          string   `json:"status"` // wanted | bought | archived
	CreatedAt       string   `json:"created_at"`
	UpdatedAt       string   `json:"updated_at"`
	BoughtAt        string   `json:"bought_at"`
	BoughtPrice     int64    `json:"bought_price"`
	BoughtCurrency  string   `json:"bought_currency"`
	BoughtStore     string   `json:"bought_store"`
	InventoryItemID *int64   `json:"inventory_item_id"`
	MoneyTxID       *int64   `json:"money_tx_id"`
}

// recordsRoute is records bound to this server's store: the same wishes as
// the export (every list of the person's, archived lists too).
func (s *Server) recordsRoute() *core.Records {
	rs := *records
	rs.Meta = func(r *http.Request) (map[string]any, error) {
		st, err := s.store.GetSettings(r.Context(), actorID(r.Context()))
		if err != nil {
			return nil, err
		}
		return map[string]any{"app": "pocket-wishlist", "version": Version, "home_currency": st.HomeCurrency}, nil
	}
	rs.Kinds = append([]core.RecordKind(nil), records.Kinds...)
	rs.Kinds[0].List = func(r *http.Request) (map[string]any, error) {
		ctx := r.Context()
		uid := actorID(ctx)
		wishes, err := s.store.ListWishes(ctx, uid, store.WishFilter{Status: "all"})
		if err != nil {
			return nil, err
		}
		arch, err := s.store.ListLists(ctx, uid, true)
		if err != nil {
			return nil, err
		}
		for _, l := range arch {
			ws, err := s.store.ListWishes(ctx, uid, store.WishFilter{Status: "all", ListID: l.ID})
			if err != nil {
				return nil, err
			}
			wishes = append(wishes, ws...)
		}
		out := make(map[string]any, len(wishes))
		for _, w := range wishes {
			tags := []string{}
			for _, t := range strings.Split(w.Tags, ",") {
				if t = strings.TrimSpace(t); t != "" {
					tags = append(tags, t)
				}
			}
			out[strconv.FormatInt(w.ID, 10)] = recordWish{ID: w.ID, ListID: w.ListID, ListName: w.ListName, ListKind: w.ListKind, Title: w.Title,
				Store: w.Store, Tags: tags, Price: w.Price, Currency: w.Currency, TargetPrice: w.TargetPrice, LowestPrice: w.LowestPrice,
				Priority: w.Priority, Quantity: w.Quantity, Status: w.Status, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt,
				BoughtAt: w.BoughtAt, BoughtPrice: w.BoughtPrice, BoughtCurrency: w.BoughtCurrency, BoughtStore: w.BoughtStore,
				InventoryItemID: w.InventoryItemID, MoneyTxID: w.MoneyTxID}
		}
		return out, nil
	}
	return &rs
}
