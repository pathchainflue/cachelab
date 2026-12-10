package analyze

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cachelab/cachelab/internal/diff"
	"github.com/cachelab/cachelab/internal/models"
	"github.com/cachelab/cachelab/internal/money"
	"github.com/cachelab/cachelab/internal/prices"
	"github.com/cachelab/cachelab/internal/report"
)

const (
	monthDays  int64 = 30
	monthHours int64 = 30 * 24
)

type pair struct {
	noCache  money.Micros
	implicit money.Micros
}

// monthlyPair is the single money path for no-cache vs implicit.
// hMilli is 0..1000. When h=0, implicit equals no-cache exactly.
func monthlyPair(pr prices.Resolved, stable, vol, n int64, hMilli int) pair {
	if n <= 0 {
		n = 1
	}
	if hMilli < 0 {
		hMilli = 0
	}
	if hMilli > 1000 {
		hMilli = 1000
	}
	total := stable + vol
	no := money.Scale(pr.Input, total, n, 1, 1)
	if hMilli == 0 || stable <= 0 {
		return pair{noCache: no, implicit: no}
	}
	hit := money.Scale(pr.CacheRead, stable, n, int64(hMilli), 1000)
	miss := money.Scale(pr.Input, stable, n, int64(1000-hMilli), 1000)
	volCost := money.Scale(pr.Input, vol, n, 1, 1)
	impl := hit.Add(miss).Add(volCost)
	if impl > no {
		impl = no
	}
	if impl < 0 {
		impl = 0
	}
	return pair{noCache: no, implicit: impl}
}

type hitModel struct {
	Every        string
	Known        bool
	Milli        int
	Assumption   string
	Writes       int64
	LifeHours    int64
	StorageHours int64
}

func writesStorageText(writes, storageHours int64) string {
	return fmt.Sprintf("explicit-записей %d/мес, хранение %d токено-часов", writes, storageHours)
}

// cacheLife: a cache entry lives min(keyLifetime, ttlHours).
// request (and unknown) → one write per request, stored for ttlHours.
func cacheLife(every string, ttlHours, n int64) (life, writes, storageHours int64) {
	if ttlHours <= 0 {
		ttlHours = 1
	}
	if n <= 0 {
		n = 1
	}
	var keyLife int64
	switch every {
	case "request":
		return ttlHours, n, n * ttlHours
	case "hour":
		keyLife = 1
	case "day":
		keyLife = 24
	case "never":
		keyLife = ttlHours
	default:
		return ttlHours, n, n * ttlHours
	}
	life = keyLife
	if ttlHours < life {
		life = ttlHours
	}
	if life < 1 {
		life = 1
	}
	writes = monthHours / life
	if writes < 1 {
		writes = 1
	}
	return life, writes, writes * life
}

func ttlWindows(ttlHours int64) int64 {
	if ttlHours <= 0 {
		ttlHours = 1
	}
	w := monthHours / ttlHours
	if w < 1 {
		w = 1
	}
	return w
}

func ValidateVolatileEvery(s string) error {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto", "request", "hour", "day", "never":
		return nil
	default:
		return fmt.Errorf("допустимо: auto|request|hour|day|never")
	}
}

func resolveHit(d diff.Result, opt Options) hitModel {
	every := strings.ToLower(strings.TrimSpace(opt.VolatileEvery))
	auto := every == "" || every == "auto"
	if auto {
		every = autoEvery(d)
	}
	n := opt.RequestsPerMonth
	if n <= 0 {
		n = 10_000
	}
	m := hitModel{Every: every, Known: true}

	switch every {
	case "request":
		m.Milli = 0
	case "hour":
		per := n / monthHours
		if per < 1 {
			per = 1
		}
		m.Milli = int(1000 * (per - 1) / per)
	case "day":
		per := n / monthDays
		if per < 1 {
			per = 1
		}
		m.Milli = int(1000 * (per - 1) / per)
	case "never":
		m.Milli = 1000
	default:
		m.Known = false
		m.Milli = 0
		every = "request"
	}

	life, writes, storageHours := cacheLife(every, opt.TTLHours, n)
	m.LifeHours = life
	m.Writes = writes
	m.StorageHours = storageHours
	ws := writesStorageText(writes, storageHours)

	switch m.Every {
	case "request":
		m.Assumption = "каждый запрос: новый ключ (--volatile-every=request); h=0; " + ws
	case "hour":
		per := n / monthHours
		if per < 1 {
			per = 1
		}
		m.Assumption = fmt.Sprintf("ключ меняется раз в час: ~%d запросов на ключ, h=%d/1000; %s", per, m.Milli, ws)
	case "day":
		per := n / monthDays
		if per < 1 {
			per = 1
		}
		m.Assumption = fmt.Sprintf("ключ меняется раз в сутки: ~%d запросов на ключ, h=%d/1000; %s", per, m.Milli, ws)
	case "never":
		m.Assumption = "литерал стабилен всё окно (--volatile-every=never); h=1; " + ws
	default:
		m.Assumption = "неизвестно; укажите --volatile-every=request|hour|day|never; " + ws
	}

	if auto && m.Every == "never" && !d.Diverged {
		m.Assumption = "префикс в выборке стабилен: hit rate ≈ 1; " + ws
	}
	if auto && m.Every == "day" {
		m.Assumption = fmt.Sprintf("дата/UUID в префиксе, частота не задана: принято day (h=%d/1000). Укажите --volatile-every, если это не так; %s", m.Milli, ws)
	}
	if auto && m.Every == "request" && d.Diverged {
		m.Assumption = fmt.Sprintf("префикс расходится (%s); частота не задана: принято request, h=0. Укажите --volatile-every, если ключ живёт дольше одного запроса; %s", d.Kind, ws)
	}
	return m
}

func autoEvery(d diff.Result) string {
	if !d.Diverged {
		return "never"
	}
	if d.Kind == diff.KindVolatileLiteral && d.LiteralLooksScheduled() {
		return "day"
	}
	return "request"
}

func hitJSON(known bool, milli int) json.RawMessage {
	if !known {
		return json.RawMessage("null")
	}
	if milli < 0 {
		milli = 0
	}
	if milli > 1000 {
		milli = 1000
	}
	return json.RawMessage(fmt.Sprintf("%d.%03d", milli/1000, milli%1000))
}

func computeCost(d diff.Result, info models.Info, pr prices.Resolved, opt Options) *report.Cost {
	stable := int64(d.StablePrefixTokens)
	vol := int64(max(0, d.TotalTokens-d.StablePrefixTokens))
	n := opt.RequestsPerMonth
	h := resolveHit(d, opt)
	passes := d.StablePrefixTokens >= info.MinCacheTokens

	c := &report.Cost{
		Currency:   "USD",
		PricesAsOf: pr.AsOf,
		Source:     pr.Source,
		Assumption: h.Assumption,
	}

	if d.Kind == diff.KindInsufficientData {
		p := monthlyPair(pr, stable, vol, n, 0)
		c.Assumption = "один запрос: денежные сценарии кэша не считаются, только no-cache как справка"
		c.Scenarios = []report.CostScenario{
			{Name: "no-cache", MonthlyUSD: jsonNumber(p.noCache.JSONNumber2())},
		}
		return c
	}

	effMilli := h.Milli
	if !passes || !h.Known {
		effMilli = 0
	}

	headline := monthlyPair(pr, stable, vol, n, effMilli)
	worst := monthlyPair(pr, stable, vol, n, 0)
	bestMilli := 1000
	if !passes {
		bestMilli = 0
	}
	best := monthlyPair(pr, stable, vol, n, bestMilli)

	c.Range = &report.CostRange{
		Worst: jsonNumber(worst.implicit.JSONNumber2()),
		Best:  jsonNumber(best.implicit.JSONNumber2()),
	}

	implUSD := jsonNumber(headline.implicit.JSONNumber2())
	var implHit json.RawMessage
	if h.Known && passes {
		implHit = hitJSON(true, h.Milli)
	} else if !h.Known {
		implUSD = json.RawMessage("null")
		implHit = hitJSON(false, 0)
	} else {
		implHit = hitJSON(true, 0)
	}

	c.Scenarios = []report.CostScenario{
		{Name: "no-cache", MonthlyUSD: jsonNumber(headline.noCache.JSONNumber2())},
		{Name: "implicit", MonthlyUSD: implUSD, AssumedHitRate: implHit},
	}

	writes := h.Writes
	life := h.LifeHours
	if d.Diverged && (h.Every == "request" || !h.Known) {
		writes = n
	}
	c.ExplicitWrites = &writes

	if info.ExplicitSupported {
		if !pr.StorageVerified {
			c.Assumption += "; нет подтверждённой цены хранения, explicit-стоимость не считается: укажите --prices"
		} else {
			exp := explicitMonthly(pr, stable, vol, n, effMilli, writes, life)
			c.Scenarios = append(c.Scenarios, report.CostScenario{
				Name:       "explicit",
				MonthlyUSD: jsonNumber(exp.JSONNumber2()),
			})
		}
	}
	return c
}

func explicitMonthly(pr prices.Resolved, stable, vol, n int64, hMilli int, writes, lifeHours int64) money.Micros {
	if writes <= 0 {
		writes = n
	}
	if lifeHours <= 0 {
		lifeHours = 1
	}
	p := monthlyPair(pr, stable, vol, n, hMilli)
	writePrice := pr.CacheWrite
	if !pr.HasWrite {
		writePrice = pr.Input
	}
	writeCost := money.Scale(writePrice, stable, writes, 1, 1)
	storage := money.Micros(0)
	if pr.HasStorage && pr.StorageVerified {
		storage = money.Scale(pr.Storage, stable, writes*lifeHours, 1, 1)
	}
	return p.implicit.Add(writeCost).Add(storage)
}

func verdict(d diff.Result, info models.Info, pr prices.Resolved, opt Options) report.Verdict {
	v := report.Verdict{Recommended: false}
	if !info.ExplicitSupported {
		v.Reason = "explicit недоступен для этой модели: Gemini 4 family, только implicit (95% на попадании, без хранения)"
		v.Unavailable = true
		return v
	}
	if d.Kind == diff.KindInsufficientData {
		v.Reason = "один запрос: стабильность префикса не подтверждена, вердикт по explicit не выносится"
		return v
	}
	if d.Diverged {
		v.Reason = fmt.Sprintf("сначала почините префикс (%s). Explicit не спасёт: каждый уникальный ключ требует своей записи.", d.Kind)
		return v
	}
	if d.StablePrefixTokens < info.MinCacheTokens {
		v.Reason = "префикс короче порога активации: explicit не включится"
		return v
	}
	if !pr.StorageVerified && info.ExplicitSupported {
		v.Reason = "нет подтверждённой цены хранения, укажите --prices; вердикт не считаем"
		return v
	}
	h := resolveHit(d, opt)
	if !h.Known {
		v.Reason = "неизвестно; укажите --volatile-every"
		return v
	}
	if h.Milli == 0 {
		v.Reason = "при hit rate 0 explicit не окупается ни при каком объёме: каждый запрос требует своей записи"
		return v
	}

	stable := int64(d.StablePrefixTokens)
	vol := int64(max(0, d.TotalTokens-d.StablePrefixTokens))
	n := opt.RequestsPerMonth
	effMilli := h.Milli
	if d.StablePrefixTokens < info.MinCacheTokens {
		effMilli = 0
	}
	impl := monthlyPair(pr, stable, vol, n, effMilli).implicit
	writes := h.Writes
	exp := explicitMonthly(pr, stable, vol, n, effMilli, writes, h.LifeHours)

	ttl := opt.TTLHours
	if ttl <= 0 {
		ttl = 1
	}
	win := ttlWindows(ttl)
	loadPerWin := n / win
	nStar := breakEvenN(info, pr, h.Milli, ttl)
	if nStar != nil {
		v.BreakEvenRequests = nStar
	}

	units := breakEvenText(nStar, ttl, loadPerWin)
	if pr.StorageVerified && exp < impl {
		v.Recommended = true
		v.Reason = fmt.Sprintf("explicit дешевле implicit при тех же h и числе записей ($%s vs $%s). %s", exp.USDString2(), impl.USDString2(), units)
		return v
	}
	if h.Milli >= 950 {
		v.Reason = "implicit и так попадает; explicit не даёт большей скидки, но добавляет запись и хранение. " + units
		return v
	}
	v.Reason = "explicit не дешевле implicit при тех же допущениях. " + units
	return v
}

func breakEvenText(nStar *int64, ttlHours, loadPerWin int64) string {
	if nStar == nil {
		return fmt.Sprintf("нагрузка %d обращений за окно TTL (%d ч)", loadPerWin, ttlHours)
	}
	s := fmt.Sprintf("окупается с %d обращений за окно TTL (%d ч); у вас %d обращений за окно", *nStar, ttlHours, loadPerWin)
	if loadPerWin < *nStar {
		s += "; невозможно при вашей нагрузке"
	}
	return s
}

func breakEvenN(info models.Info, pr prices.Resolved, hMilli int, ttlHours int64) *int64 {
	if hMilli >= 1000 {
		return nil
	}
	D := int64(info.ReadDiscountMilli)
	W := int64(info.WriteMilli)
	if info.WriteFrom != "" && pr.AsOf < info.WriteFrom {
		W = 1000
	}
	p := pr.Input
	var sTerm int64
	if pr.HasStorage && pr.StorageVerified && p > 0 && ttlHours > 0 {
		sTerm = int64(pr.Storage) * ttlHours * 1000 / int64(p)
	}
	den := D * int64(1000-hMilli) / 1000
	if den <= 0 {
		return nil
	}
	n := (W + sTerm + den - 1) / den
	return &n
}
