package models

import "strings"

type Info struct {
	ID                string
	Display           string
	MinCacheTokens    int
	ReadDiscountMilli int // 950 = 95%
	WriteMilli        int // 1000 = 1.0×, 1250 = 1.25×
	WriteFrom         string
	ExplicitSupported bool
	Family            string
}

var catalog = []Info{
	{ID: "gemini-4-neon", Display: "Gemini 4 Neon", MinCacheTokens: 4096, ReadDiscountMilli: 950, WriteMilli: 1250, WriteFrom: "2027-01-12", ExplicitSupported: false, Family: "4"},
	{ID: "gemini-4-hydrogen", Display: "Gemini 4 Hydrogen", MinCacheTokens: 4096, ReadDiscountMilli: 950, WriteMilli: 1250, WriteFrom: "2027-01-12", ExplicitSupported: false, Family: "4"},
	{ID: "gemini-4-carbon", Display: "Gemini 4 Carbon", MinCacheTokens: 4096, ReadDiscountMilli: 950, WriteMilli: 1000, ExplicitSupported: false, Family: "4"},
	{ID: "gemini-4-argon", Display: "Gemini 4 Argon", MinCacheTokens: 4096, ReadDiscountMilli: 950, WriteMilli: 1000, ExplicitSupported: false, Family: "4"},
	{ID: "gemini-3.8-flash", Display: "Gemini 3.8 Flash", MinCacheTokens: 6144, ReadDiscountMilli: 900, WriteMilli: 1000, ExplicitSupported: true, Family: "3"},
	{ID: "gemini-3.7-flash", Display: "Gemini 3.7 Flash", MinCacheTokens: 6144, ReadDiscountMilli: 900, WriteMilli: 1000, ExplicitSupported: true, Family: "3"},
	{ID: "gemini-3.6-flash", Display: "Gemini 3.6 Flash", MinCacheTokens: 4096, ReadDiscountMilli: 900, WriteMilli: 1000, ExplicitSupported: true, Family: "3"},
	{ID: "gemini-3.5-flash", Display: "Gemini 3.5 Flash", MinCacheTokens: 4096, ReadDiscountMilli: 900, WriteMilli: 1000, ExplicitSupported: true, Family: "3"},
	{ID: "gemini-3.1-pro-preview", Display: "Gemini 3.1 Pro Preview", MinCacheTokens: 6144, ReadDiscountMilli: 900, WriteMilli: 1000, ExplicitSupported: true, Family: "3"},
	{ID: "gemini-3-flash-preview", Display: "Gemini 3.0 Flash Preview", MinCacheTokens: 6144, ReadDiscountMilli: 900, WriteMilli: 1000, ExplicitSupported: true, Family: "3"},
	{ID: "gemini-2.5-pro", Display: "Gemini 2.5 Pro", MinCacheTokens: 2048, ReadDiscountMilli: 900, WriteMilli: 1000, ExplicitSupported: true, Family: "2.5"},
	{ID: "gemini-2.5-flash", Display: "Gemini 2.5 Flash", MinCacheTokens: 2048, ReadDiscountMilli: 900, WriteMilli: 1000, ExplicitSupported: true, Family: "2.5"},
	{ID: "gemini-2.5-flash-lite", Display: "Gemini 2.5 Flash-Lite", MinCacheTokens: 2048, ReadDiscountMilli: 900, WriteMilli: 1000, ExplicitSupported: true, Family: "2.5"},
	{ID: "gemini-2.0-flash", Display: "Gemini 2.0 Flash", MinCacheTokens: 2048, ReadDiscountMilli: 750, WriteMilli: 1000, ExplicitSupported: true, Family: "2"},
}

func Lookup(id string) Info {
	id = Normalize(id)
	for _, m := range catalog {
		if m.ID == id {
			return m
		}
	}
	return infer(id)
}

func Normalize(id string) string {
	id = strings.TrimSpace(id)
	id = strings.TrimPrefix(id, "models/")
	id = strings.ToLower(id)
	return id
}

func infer(id string) Info {
	info := Info{
		ID:                id,
		Display:           id,
		MinCacheTokens:    4096,
		ReadDiscountMilli: 900,
		WriteMilli:        1000,
		ExplicitSupported: true,
		Family:            "unknown",
	}
	switch {
	case strings.Contains(id, "gemini-4"):
		info.Family = "4"
		info.ReadDiscountMilli = 950
		info.ExplicitSupported = false
		info.MinCacheTokens = 4096
		if strings.Contains(id, "hydrogen") || strings.Contains(id, "neon") {
			info.WriteMilli = 1250
			info.WriteFrom = "2027-01-12"
		}
	case strings.Contains(id, "gemini-2.5"):
		info.Family = "2.5"
		info.ReadDiscountMilli = 900
		info.MinCacheTokens = 2048
	case strings.Contains(id, "gemini-2"):
		info.Family = "2"
		info.ReadDiscountMilli = 750
		info.MinCacheTokens = 2048
	case strings.Contains(id, "3.8-flash") || strings.Contains(id, "3.7-flash") ||
		strings.Contains(id, "3.1-pro") || strings.Contains(id, "3-flash-preview") ||
		strings.Contains(id, "3.0-flash"):
		info.Family = "3"
		info.MinCacheTokens = 6144
	case strings.Contains(id, "gemini-3"):
		info.Family = "3"
		info.MinCacheTokens = 4096
	}
	return info
}

func All() []Info { return append([]Info(nil), catalog...) }
