package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func ToJSON(r Report) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func ToMarkdown(r Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# cachelab %s\n\n", r.Tool.Version)
	fmt.Fprintf(&b, "Сгенерировано: %s\n\n", r.GeneratedAt)
	if r.ContainsSnippets {
		b.WriteString("> **В отчёте есть фрагменты промптов.**\n\n")
	}
	fmt.Fprintf(&b, "- модель: `%s`\n- запросов: %d\n- режим: %s / %s\n- токены: %s, коэф. %.1f, погрешность ±%d%%\n\n",
		r.Input.Model, r.Input.Requests, r.Input.Mode, r.Input.SegmentOrder,
		r.Tokens.Source, r.Tokens.Coefficient, r.Tokens.ErrorMarginPct)

	pct := 0
	if r.Prefix.StableRatio > 0 {
		pct = int(r.Prefix.StableRatio*100 + 0.5)
	}
	fmt.Fprintf(&b, "## Итог\n\n**%d%%** input-токенов стабильны (%d из %d).\n\n",
		pct, r.Prefix.StableTokens, r.Prefix.StableTokens+r.Prefix.VolatileTokens)
	fmt.Fprintf(&b, "- diverged: %v\n- kind: `%s`\n- path: `%s`\n- offset: %d\n\n%s\n\n",
		r.Divergence.Diverged, r.Divergence.Kind, r.Divergence.Path, r.Divergence.Offset, r.Divergence.Explanation)

	fmt.Fprintf(&b, "## Порог\n\nминимум %d, проходит: %v\n\n", r.Thresholds.MinimumTokens, r.Thresholds.Passes)
	fmt.Fprintf(&b, "## Explicit\n\n%s\n\nформула: `%s`\n\n", r.ExplicitVerdict.Reason, r.Formula)
	if r.Cost != nil {
		fmt.Fprintf(&b, "## Деньги (USD / мес), прайс %s\n\nисточник: %s\n\n", r.Cost.PricesAsOf, r.Cost.Source)
		for _, s := range r.Cost.Scenarios {
			fmt.Fprintf(&b, "- %s: $%s\n", s.Name, string(s.MonthlyUSD))
		}
		b.WriteString("\nединицы: за 1 млн токенов; суммы из целых центов.\n\n")
	}
	if len(r.Warnings) > 0 {
		b.WriteString("## Предупреждения\n\n")
		for _, w := range r.Warnings {
			fmt.Fprintf(&b, "- %s\n", w)
		}
	}
	return b.String()
}

func Human(r Report) string {
	var b strings.Builder
	pct := int(r.Prefix.StableRatio*100 + 0.5)
	fmt.Fprintf(&b, "cachelab %s  %s\n", r.Tool.Version, r.GeneratedAt)
	fmt.Fprintf(&b, "model=%s  requests=%d  mode=%s  segment-order=%s\n",
		r.Input.Model, r.Input.Requests, r.Input.Mode, r.Input.SegmentOrder)
	fmt.Fprintf(&b, "tokens: %s  coeff=%.1f  ±%d%%\n", r.Tokens.Source, r.Tokens.Coefficient, r.Tokens.ErrorMarginPct)
	basis := r.Prefix.Basis
	if basis == "" {
		basis = "segments"
	}
	fmt.Fprintf(&b, "stable %d / volatile %d  (%d%%)  basis=%s\n", r.Prefix.StableTokens, r.Prefix.VolatileTokens, pct, basis)
	fmt.Fprintf(&b, "diverged=%v  kind=%s  path=%s  offset=%d\n",
		r.Divergence.Diverged, r.Divergence.Kind, r.Divergence.Path, r.Divergence.Offset)
	if r.Divergence.Explanation != "" {
		fmt.Fprintf(&b, "%s\n", r.Divergence.Explanation)
	}
	fmt.Fprintf(&b, "threshold %d  passes=%v\n", r.Thresholds.MinimumTokens, r.Thresholds.Passes)
	be := "n/a"
	if r.ExplicitVerdict.BreakEvenRequests != nil {
		be = fmt.Sprintf("%d", *r.ExplicitVerdict.BreakEvenRequests)
	}
	fmt.Fprintf(&b, "explicit: recommended=%v  break-even N=%s\n  %s\n",
		r.ExplicitVerdict.Recommended, be, r.ExplicitVerdict.Reason)
	if r.Cost != nil {
		fmt.Fprintf(&b, "prices as of %s (%s)\n", r.Cost.PricesAsOf, r.Cost.Source)
		if r.Cost.Assumption != "" {
			fmt.Fprintf(&b, "assumption: %s\n", r.Cost.Assumption)
		}
		if r.Cost.Range != nil {
			fmt.Fprintf(&b, "range implicit worst=$%s best=$%s\n", string(r.Cost.Range.Worst), string(r.Cost.Range.Best))
		}
		for _, s := range r.Cost.Scenarios {
			hr := ""
			if len(s.AssumedHitRate) > 0 && string(s.AssumedHitRate) != "null" {
				hr = fmt.Sprintf("  h=%s", string(s.AssumedHitRate))
			}
			fmt.Fprintf(&b, "  %-10s $%s / mo%s\n", s.Name, string(s.MonthlyUSD), hr)
		}
	}
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "warning: %s\n", w)
	}
	return b.String()
}

func Stamp(now time.Time) string { return now.UTC().Format(time.RFC3339) }
