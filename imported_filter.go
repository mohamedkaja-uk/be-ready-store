package main

import "strings"

type CatalogItem struct {
ID       string `json:"id"`
Title    string `json:"title"`
Category string `json:"category"`
Origin   string `json:"origin,omitempty"`
PriceGBP int    `json:"price_gbp"`
Imported bool   `json:"imported"`
}

func FilterCatalogItems(items []CatalogItem, importedOnly bool, category string) []CatalogItem {
normCategory := strings.ToLower(strings.TrimSpace(category))
if normCategory == "specifically-imported" || normCategory == "specifically imported" {
importedOnly = true
normCategory = ""
}

filtered := make([]CatalogItem, 0, len(items))
for _, item := range items {
if importedOnly && !item.Imported {
continue
}
if normCategory != "" && strings.ToLower(strings.TrimSpace(item.Category)) != normCategory {
continue
}
filtered = append(filtered, item)
}
return filtered
}
