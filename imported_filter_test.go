package main_test

import (
"testing"

storefront "be-ready-store"
)

func TestFilterCatalogItems(t *testing.T) {
items := []storefront.CatalogItem{
{ID: "1", Title: "Kyoto Matcha Tin", Category: "pantry", Origin: "Japan", PriceGBP: 24, Imported: true},
{ID: "2", Title: "Highland Oat Biscuits", Category: "pantry", Origin: "Scotland", PriceGBP: 8, Imported: false},
{ID: "3", Title: "Sicilian Pistachio Cream", Category: "specifically-imported", Origin: "Italy", PriceGBP: 16, Imported: true},
}

importedOnly := storefront.FilterCatalogItems(items, true, "")
if len(importedOnly) != 2 {
t.Fatalf("expected 2 imported items, got %d", len(importedOnly))
}

byCategory := storefront.FilterCatalogItems(items, false, "specifically-imported")
if len(byCategory) != 2 {
t.Fatalf("expected 2 specifically-imported items, got %d", len(byCategory))
}

unfiltered := storefront.FilterCatalogItems(items, false, "")
if len(unfiltered) != 3 {
t.Fatalf("expected all 3 items when no filter set, got %d", len(unfiltered))
}
}
