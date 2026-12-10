package analyze

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/cachelab/cachelab/internal/diff"
	"github.com/cachelab/cachelab/internal/models"
	"github.com/cachelab/cachelab/internal/prices"
	"github.com/cachelab/cachelab/internal/report"
	"github.com/cachelab/cachelab/internal/tokens"
)

type Options struct {
	Model            string
	Mode             diff.Mode
	SegmentOrder     diff.SegmentOrder
	IncludeSnippets  bool
	RequestsPerMonth int64
	TTLHours         int64
	VolatileEvery    string
	Version          string
	Prices           prices.File
	Now              time.Time
}

func Run(src []byte, opt Options) (report.Report, error) {
	if opt.Now.IsZero() {
		opt.Now = time.Now().UTC()
	}
	if opt.Mode == "" {
		opt.Mode = diff.ModeStructural
	}
	if opt.SegmentOrder == "" {
		opt.SegmentOrder = diff.OrderSystemFirst
	}
	if opt.Model == "" {
		opt.Model = "gemini-4-hydrogen"
	}
	if opt.RequestsPerMonth <= 0 {
		opt.RequestsPerMonth = 10_000
	}
	if opt.TTLHours <= 0 {
		opt.TTLHours = 1
	}
	if opt.Version == "" {
		opt.Version = "0.1.0"
	}
	if err := ValidateVolatileEvery(opt.VolatileEvery); err != nil {
		return report.Report{}, err
	}

	reqs, err := diff.LoadRequests(src)
	if err != nil {
		return report.Report{}, err
	}
	info := models.Lookup(opt.Model)
	d, _, _ := diff.CompareMany(reqs, opt.Mode, opt.SegmentOrder)

	est := tokens.Estimate{
		Source:      "estimated",
		Coefficient: tokens.Coefficient,
		MarginPct:   tokens.DefaultMarginPct,
	}
	if d.NonASCII {
		est.MarginPct = tokens.NonASCIIMarginPct
	}

	if d.Kind != diff.KindInsufficientData && !d.Diverged && d.StablePrefixTokens < info.MinCacheTokens {
		if d.Kind == diff.KindNone || d.Kind == "" {
			d.Kind = diff.KindBelowMinTokens
			d.Explanation = diffExplainBelow(d.StablePrefixTokens, info)
		}
	}

	passes := d.Kind != diff.KindInsufficientData && d.StablePrefixTokens >= info.MinCacheTokens
	// near-threshold warning uses the band
	band := tokens.Band(d.StablePrefixTokens, info.MinCacheTokens, est.MarginPct)

	rep := report.Report{
		SchemaVersion: 1,
		GeneratedAt:   opt.Now.Format(time.RFC3339),
		Tool:          report.Tool{Name: "cachelab", Version: opt.Version},
		Input: report.Input{
			Requests:     len(reqs),
			Model:        info.ID,
			Mode:         string(opt.Mode),
			SegmentOrder: string(opt.SegmentOrder),
		},
		Tokens: report.Tokens{
			Source:         est.Source,
			Coefficient:    est.Coefficient,
			ErrorMarginPct: est.MarginPct,
		},
		Prefix: report.Prefix{
			StableTokens:   d.StablePrefixTokens,
			VolatileTokens: max(0, d.TotalTokens-d.StablePrefixTokens),
			StableRatio:    ratio(d.StablePrefixTokens, d.TotalTokens),
			Basis:          d.Basis,
		},
		Divergence: report.Divergence{
			Diverged:       d.Diverged,
			Kind:           string(d.Kind),
			SecondaryKinds: kindsToStrings(d.SecondaryKinds),
			Path:           d.Path,
			Offset:         d.Offset,
			OffsetA:        d.OffsetA,
			OffsetB:        d.OffsetB,
			OffsetChars:    d.OffsetChars,
			Explanation:    d.Explanation,
		},
		Thresholds: report.Thresholds{
			MinimumTokens: info.MinCacheTokens,
			Passes:        passes,
		},
		Segments:      toSegs(d, opt.IncludeSnippets),
		PhysicalOrder: d.PhysicalOrder,
	}

	if opt.IncludeSnippets {
		rep.Divergence.Snippet = &report.Snippet{Before: d.Snippet.Before, After: d.Snippet.After}
	}

	var warnings []string
	if d.NonASCII {
		warnings = append(warnings, "в тексте есть не-ASCII: оценка токенов грубее (±25%), не смешивайте её с countTokens")
	}
	switch band {
	case "below":
		warnings = append(warnings, fmt.Sprintf("%s ±%d%% токенов стабильного префикса: ниже порога %d, кэш может не активироваться",
			formatInt(d.StablePrefixTokens), est.MarginPct, info.MinCacheTokens))
	case "near":
		warnings = append(warnings, fmt.Sprintf("%s ±%d%% токенов: около порога %d, активация не гарантирована",
			formatInt(d.StablePrefixTokens), est.MarginPct, info.MinCacheTokens))
	case "above":
		if d.Diverged {
			warnings = append(warnings, fmt.Sprintf("%s ±%d%% токенов стабильного префикса: с запасом выше порога %d, но префикс всё равно сломан",
				formatInt(d.StablePrefixTokens), est.MarginPct, info.MinCacheTokens))
		}
	}
	if d.Kind == diff.KindVolatileLiteral {
		warnings = append(warnings, "в префиксе дата или ID: hit rate зависит от --volatile-every, не от доли стабильных токенов")
	}
	if d.Kind == diff.KindInsufficientData {
		warnings = append(warnings, "один запрос: стабильность префикса ничем не подтверждена")
	}
	if !info.ExplicitSupported {
		warnings = append(warnings, "explicit caching недоступен для этой модели (документация Gemini 4: implicit only)")
	}

	pr := opt.Prices.Resolve(info.ID, opt.Prices.AsOf)
	if pr.Stale {
		warnings = append(warnings, fmt.Sprintf("прайс asOf=%s старше 90 дней: перепроверьте источник %s", pr.AsOf, pr.Source))
	}
	if opt.Prices.AsOf == "" && !pr.Found {
		warnings = append(warnings, "цены не заданы, укажите --prices")
		rep.Cost = nil
	} else if !pr.Found {
		warnings = append(warnings, fmt.Sprintf("в прайсе нет модели %s: денежные поля пропущены, укажите --prices", info.ID))
		rep.Cost = nil
	} else {
		rep.Cost = computeCost(d, info, pr, opt)
		rep.Cost.PricesAsOf = pr.AsOf
		rep.Cost.Source = pr.Source
	}

	rep.ExplicitVerdict = verdict(d, info, pr, opt)
	rep.Warnings = warnings
	rep.Formula = "explicit выгоден, если D·N·(1−h) > W + s·H/p"
	return rep, nil
}

func diffExplainBelow(stable int, info models.Info) string {
	return fmt.Sprintf("Стабильный префикс %d ток. короче порога %d для %s. Кэш не активируется.", stable, info.MinCacheTokens, info.Display)
}

func toSegs(d diff.Result, include bool) []report.Segment {
	out := make([]report.Segment, 0, len(d.Segments))
	for _, s := range d.Segments {
		rs := report.Segment{Name: s.Name, Path: s.Path, Offset: s.Offset, Tokens: s.Tokens, Stable: s.Stable}
		if include {
			rs.Text = s.Text
		}
		out = append(out, rs)
	}
	return out
}

func kindsToStrings(ks []diff.Kind) []string {
	if len(ks) == 0 {
		return nil
	}
	out := make([]string, 0, len(ks))
	for _, k := range ks {
		if k == "" {
			continue
		}
		out = append(out, string(k))
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func ratio(a, b int) float64 {
	if b <= 0 {
		return 0
	}
	return float64(a) / float64(b)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func jsonNumber(s string) json.RawMessage {
	return json.RawMessage(s)
}

func formatInt(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	for i, c := range []byte(s) {
		if i != 0 && (len(s)-i)%3 == 0 {
			out = append(out, ' ')
		}
		out = append(out, c)
	}
	return string(out)
}
