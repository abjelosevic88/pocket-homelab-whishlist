package product

import "testing"

func TestPriceInText(t *testing.T) {
	for _, c := range []struct{ in, price, cur string }{
		{"£333.00", "333.00", "GBP"},
		{"  £333.00\n", "333.00", "GBP"},
		{"1.299,00 €", "1299.00", "EUR"},
		{"1 299,00 €", "1299.00", "EUR"},
		{"Now 149 KM", "149", "BAM"},
		{"USD 12.50", "12.50", "USD"},
		{"$1,299.99", "1299.99", "USD"},
		{"Qty 3 £10.00", "10.00", "GBP"},
		{"-15% £333.00 RRP: £399.99", "333.00", "GBP"},
		{"333.00", "333.00", ""},
		{"333.", "333", ""},
		{"In stock", "", ""},
		{"2 for 10", "", ""},
		{"Size 42 is 59,90 EUR", "59.90", "EUR"},
	} {
		p, cur := PriceInText(c.in)
		if p != c.price || cur != c.cur {
			t.Errorf("PriceInText(%q) = %q %q, want %q %q", c.in, p, cur, c.price, c.cur)
		}
	}
}

// Amazon publishes nothing for link previews: its own page parts are read.
func TestParseShopPage(t *testing.T) {
	page := `<html><head><title>Amazon.com: Comet KVM : Electronics</title></head><body>
<span id="productTitle" class="a-size-large">   Comet PoE Remote KVM   </span>
<div id="corePrice_feature_div"><span class="a-price"><span class="a-offscreen">$115.99</span><span aria-hidden="true">$115.99</span></span></div>
<input type="hidden" id="twister-plus-price-data-price" value="115.99"><input type="hidden" id="twister-plus-price-data-price-unit" value="$">
<div id="availability" class="a-section"><span class="a-size-medium a-color-success"> In Stock </span></div>
<img alt="x" src="https://m.media-amazon.com/images/I/41u._SX425_.jpg" data-old-hires="https://m.media-amazon.com/images/I/41u._SL1500_.jpg" id="landingImage">
</body></html>`
	p := Parse(page, "https://www.amazon.com/dp/B0FDQJ1V7J")
	if p.Title != "Comet PoE Remote KVM" || p.Price != "115.99" || p.Currency != "USD" || p.Availability != "in_stock" || p.Image != "https://m.media-amazon.com/images/I/41u._SL1500_.jpg" {
		t.Fatalf("%+v", p)
	}
	// only the box price (no basket input), pounds
	p = Parse(`<div id="corePrice_feature_div"><span class="a-offscreen">£333.00</span></div>`, "https://www.amazon.co.uk/dp/X")
	if p.Price != "333.00" || p.Currency != "GBP" {
		t.Fatalf("%+v", p)
	}
}
