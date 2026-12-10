package report

import (
	"fmt"
	"html"
	"strings"
)

func ToHTML(r Report) string {
	pct := int(r.Prefix.StableRatio*100 + 0.5)
	warn := ""
	if r.ContainsSnippets {
		warn = `<p class="banner">В отчёте есть фрагменты промптов.</p>`
	}
	var segs strings.Builder
	totalTok := 0
	for _, s := range r.Segments {
		totalTok += s.Tokens
	}
	if totalTok == 0 {
		totalTok = 1
	}
	for _, s := range r.Segments {
		w := 100 * s.Tokens / totalTok
		if w < 2 {
			w = 2
		}
		cls := "dead"
		if s.Stable {
			cls = "ok"
		}
		fmt.Fprintf(&segs, `<span class="seg %s" style="flex:%d" title="%s · %d ток.">%s</span>`,
			cls, s.Tokens, html.EscapeString(s.Name), s.Tokens, html.EscapeString(s.Name))
		_ = w
	}
	var cost strings.Builder
	if r.Cost != nil {
		fmt.Fprintf(&cost, `<p class="muted">прайс %s · %s · за 1 млн токенов</p><ul>`, html.EscapeString(r.Cost.PricesAsOf), html.EscapeString(r.Cost.Source))
		for _, s := range r.Cost.Scenarios {
			fmt.Fprintf(&cost, `<li>%s: $%s</li>`, html.EscapeString(s.Name), html.EscapeString(string(s.MonthlyUSD)))
		}
		cost.WriteString(`</ul>`)
	} else {
		cost.WriteString(`<p>цены не заданы, укажите --prices</p>`)
	}
	var warns strings.Builder
	for _, w := range r.Warnings {
		fmt.Fprintf(&warns, `<li>%s</li>`, html.EscapeString(w))
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="ru"><head><meta charset="utf-8"><title>cachelab report</title>
<style>
:root{--ink:#121416;--paper:#1c2228;--amber:#ffb020;--ok:#3d9b7a;--dead:#c44b3c;--mute:#8b939c;--fg:#e8ecef}
html,body{background:var(--ink);color:var(--fg);font:14px/1.45 ui-sans-serif,system-ui;margin:0}
main{max-width:960px;margin:0 auto;padding:24px}
h1{font:600 20px ui-monospace,Consolas,monospace;margin:0 0 8px}
.hero{font:700 64px/1 ui-monospace,Consolas,monospace;color:var(--amber)}
.bar{display:flex;height:36px;gap:2px;margin:16px 0 24px;background:#0b0d0f}
.seg{display:flex;align-items:center;justify-content:center;font:11px ui-monospace,Consolas,monospace;overflow:hidden;white-space:nowrap}
.ok{background:var(--ok);color:#04140e}
.dead{background:var(--dead);color:#2a0906}
.banner{border:1px solid var(--amber);padding:8px 12px;color:var(--amber)}
.muted{color:var(--mute)}
code{font-family:ui-monospace,Consolas,monospace}
</style></head><body><main>
%s
<h1>cachelab %s</h1>
<p class="muted">%s · %s · %s / %s</p>
<div class="hero">%d%%</div>
<p>input-токенов стабильны · %d стабильных / %d сгоревших</p>
<div class="bar">%s</div>
<p><code>%s</code> @ <code>%s</code> offset %d</p>
<p>%s</p>
<p>порог %d · проходит: %v · токены %s ±%d%%</p>
<h2>explicit</h2>
<p>%s</p>
<p class="muted">%s</p>
<h2>деньги / месяц</h2>
%s
<h2>предупреждения</h2>
<ul>%s</ul>
</main></body></html>`,
		warn, html.EscapeString(r.Tool.Version), html.EscapeString(r.GeneratedAt),
		html.EscapeString(r.Input.Model), html.EscapeString(r.Input.Mode), html.EscapeString(r.Input.SegmentOrder),
		pct, r.Prefix.StableTokens, r.Prefix.VolatileTokens, segs.String(),
		html.EscapeString(r.Divergence.Kind), html.EscapeString(r.Divergence.Path), r.Divergence.Offset,
		html.EscapeString(r.Divergence.Explanation),
		r.Thresholds.MinimumTokens, r.Thresholds.Passes, html.EscapeString(r.Tokens.Source), r.Tokens.ErrorMarginPct,
		html.EscapeString(r.ExplicitVerdict.Reason), html.EscapeString(r.Formula),
		cost.String(), warns.String())
}
