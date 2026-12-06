package product

import (
	"regexp"
	"strings"
)

// Some big shops (Amazon) publish no product data for link previews: no
// schema.org, no og:image, no price meta. Their own page parts still say it.
var (
	reShopImage    = regexp.MustCompile(`(?is)<img\s[^>]*id\s*=\s*["'](?:landingImage|imgBlkFront|ebooksImgBlkFront)["'][^>]*>`)
	reShopTitle    = regexp.MustCompile(`(?is)<span[^>]*id\s*=\s*["']productTitle["'][^>]*>(.*?)</span>`)
	reShopPrice    = regexp.MustCompile(`(?is)<input[^>]*id\s*=\s*["']twister-plus-price-data-price["'][^>]*>`)
	reShopUnit     = regexp.MustCompile(`(?is)<input[^>]*id\s*=\s*["']twister-plus-price-data-price-unit["'][^>]*>`)
	reShopBox      = regexp.MustCompile(`(?i)id\s*=\s*["'](?:corePrice_feature_div|corePriceDisplay_desktop_feature_div|corePrice_desktop|apex_desktop)["']`)
	reShopBoxPrice = regexp.MustCompile(`(?is)class\s*=\s*["']a-offscreen["'][^>]*>([^<]{1,40})<`)
	reShopStock    = regexp.MustCompile(`(?is)<div[^>]*id\s*=\s*["']availability["'][^>]*>(.*?)</div>`)
)

func shopTitle(page string) string {
	if m := reShopTitle.FindStringSubmatch(page); m != nil {
		return clean(m[1])
	}
	return ""
}

func shopImage(page string) string {
	if tag := reShopImage.FindString(page); tag != "" {
		a := attrs(tag)
		for _, v := range []string{a["data-old-hires"], a["src"]} {
			if v != "" && !strings.HasPrefix(v, "data:") {
				return v
			}
		}
	}
	return ""
}

func shopPrice(page string) (price, cur string) {
	if tag := reShopPrice.FindString(page); tag != "" {
		if p := NormalizePrice(attrs(tag)["value"]); p != "" && ToMinor(p, 2) > 0 {
			unit := ""
			if t := reShopUnit.FindString(page); t != "" {
				unit = attrs(t)["value"]
			}
			return p, CurrencyFromSymbol(unit)
		}
	}
	// the first price inside the shop's price box
	if loc := reShopBox.FindStringIndex(page); loc != nil {
		box := page[loc[1]:min(len(page), loc[1]+8000)]
		if m := reShopBoxPrice.FindStringSubmatch(box); m != nil {
			return PriceInText(clean(m[1]))
		}
	}
	return "", ""
}

func shopStock(page string) string {
	if m := reShopStock.FindStringSubmatch(page); m != nil {
		return availability(clean(m[1]))
	}
	return ""
}
