package server

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestIndexPayloadNotPrefilled(t *testing.T) {
	b, err := os.ReadFile("../../ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	if strings.Contains(html, "systemInstruction") || strings.Contains(html, "Policy A.") {
		t.Fatal("index embeds demo payload")
	}
	if !strings.Contains(html, "id=\"payload\"") {
		t.Fatal("missing payload field")
	}
	if !strings.Contains(html, "volatile-every") || !strings.Contains(html, "ttl-hours") {
		t.Fatal("missing volatile-every / ttl-hours")
	}
	if !strings.Contains(html, "btn-clear") || !strings.Contains(html, "btn-second") {
		t.Fatal("missing clear / second-request controls")
	}
}

func TestIndexStructure(t *testing.T) {
	htmlB, err := os.ReadFile("../../ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	cssB, err := os.ReadFile("../../ui/app.css")
	if err != nil {
		t.Fatal(err)
	}
	tokB, err := os.ReadFile("../../ui/tokens.css")
	if err != nil {
		t.Fatal(err)
	}
	all := string(htmlB) + string(cssB) + string(tokB)
	if strings.Contains(all, "--amber") {
		t.Fatal("amber token still present")
	}
	if strings.Contains(strings.ToLower(all), "#e6a23c") {
		t.Fatal("amber hex still present")
	}
	html := string(htmlB)
	if !strings.Contains(html, "tokens.css") {
		t.Fatal("index does not load tokens.css")
	}
	if !strings.Contains(html, `id="tape"`) || !strings.Contains(html, `aria-label="сегменты кэша"`) {
		t.Fatal("tape missing aria-label")
	}
	ctrl := regexp.MustCompile(`<(input|textarea|select)\b[^>]*>`)
	idRe := regexp.MustCompile(`\bid="([^"]+)"`)
	for _, m := range ctrl.FindAllString(html, -1) {
		if strings.Contains(m, `type="hidden"`) {
			continue
		}
		idm := idRe.FindStringSubmatch(m)
		if idm == nil {
			t.Fatalf("control without id: %s", m)
		}
		id := idm[1]
		if !strings.Contains(html, `for="`+id+`"`) {
			t.Fatalf("no label for=%s", id)
		}
	}
	if strings.Count(html, "ключ API / service account JSON") > 0 {
		t.Fatal("duplicate generic auth label")
	}
	if !strings.Contains(html, `type="password"`) {
		t.Fatal("API key is not password")
	}
	if !strings.Contains(html, "include-snippets") {
		t.Fatal("missing snippets checkbox")
	}
	if !strings.Contains(html, "btn-show-key") {
		t.Fatal("missing show-key button")
	}
	if !strings.Contains(html, "btn-paste") || !strings.Contains(html, "btn-paste-key") {
		t.Fatal("missing paste buttons")
	}
	if !strings.Contains(html, "btn-file") || !strings.Contains(html, "file-sa") {
		t.Fatal("missing file pickers")
	}
	if !strings.Contains(html, `id="theme"`) || !strings.Contains(html, `id="lang"`) {
		t.Fatal("missing theme/lang controls")
	}
	if !strings.Contains(html, `id="theme-list"`) || !strings.Contains(html, `id="lang-list"`) {
		t.Fatal("missing custom theme/lang menus")
	}
	if !strings.Contains(html, `data-theme`) {
		t.Fatal("index missing theme bootstrap")
	}
	idxPayload := strings.Index(html, `id="payload"`)
	idxAuth := strings.Index(html, `id="auth-kind"`)
	idxAnalyze := strings.Index(html, `id="btn-analyze"`)
	idxModel := strings.Index(html, `id="model"`)
	if idxPayload < 0 || idxAuth < 0 || idxPayload > idxAuth {
		t.Fatal("payload must precede auth-kind")
	}
	if idxAnalyze < 0 || idxModel < 0 || idxAnalyze > idxModel {
		t.Fatal("btn-analyze must precede #model")
	}
	if !strings.Contains(html, `id="advanced"`) {
		t.Fatal("missing #advanced")
	}
	if strings.Contains(html, `id="advanced" open`) || strings.Contains(html, `<details class="disclosure" id="advanced" open`) {
		t.Fatal("#advanced must start closed")
	}
	if !strings.Contains(html, `id="live-key"`) {
		t.Fatal("missing #live-key")
	}
	if strings.Contains(html, `id="live-key" open`) {
		t.Fatal("#live-key must start closed")
	}
	if !strings.Contains(html, `id="remember"`) {
		t.Fatal("missing remember checkbox")
	}
	if !strings.Contains(html, `id="btn-forget"`) || !strings.Contains(html, `class="link"`) {
		t.Fatal("forget is not a link-styled button")
	}
	if !strings.Contains(html, `id="kpi-save-card"`) {
		t.Fatal("missing kpi-save-card")
	}
	css := string(cssB)
	if !strings.Contains(css, `.kpi.ok-tone`) || !strings.Contains(css, `var(--ok-weak)`) {
		t.Fatal("missing .kpi.ok-tone --ok-weak")
	}
	if !strings.Contains(css, `.kpi.muted`) || !strings.Contains(css, `var(--bg-subtle)`) {
		t.Fatal("missing .kpi.muted --bg-subtle")
	}
	if !strings.Contains(css, `#btn-second`) || !strings.Contains(css, `white-space:nowrap`) {
		t.Fatal("second-request button must not wrap")
	}
	if !strings.Contains(css, `width:16px;height:16px`) {
		t.Fatal("legend swatch is not 16x16")
	}
	if !strings.Contains(css, `text-overflow:ellipsis`) {
		t.Fatal("tape segments missing ellipsis")
	}
	if !strings.Contains(css, `button.link`) || !strings.Contains(css, `max-height:20px`) {
		t.Fatal("forget link must stay at most 20px tall")
	}
}

func TestUINoEmDash(t *testing.T) {
	files := []string{"index.html", "app.js", "app.css", "tokens.css", "i18n.js"}
	for _, name := range files {
		b, err := os.ReadFile("../../ui/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "\u2014") {
			t.Errorf("%s contains em dash", name)
		}
	}
}

func TestI18nTenLanguages(t *testing.T) {
	b, err := os.ReadFile("../../ui/i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, id := range []string{"en", "zh", "es", "ar", "pt", "id", "ja", "ru", "de", "fr"} {
		if !strings.Contains(s, "id:'"+id+"'") && !strings.Contains(s, "id: '"+id+"'") {
			t.Errorf("missing language %s", id)
		}
	}
}
