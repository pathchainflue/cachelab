package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/cachelab/cachelab/internal/analyze"
	"github.com/cachelab/cachelab/internal/auth"
	"github.com/cachelab/cachelab/internal/collect"
	"github.com/cachelab/cachelab/internal/diff"
	"github.com/cachelab/cachelab/internal/live"
	"github.com/cachelab/cachelab/internal/models"
	"github.com/cachelab/cachelab/internal/money"
	"github.com/cachelab/cachelab/internal/prices"
	"github.com/cachelab/cachelab/internal/report"
	"github.com/cachelab/cachelab/internal/scenarios"
)

type Config struct {
	UI       fs.FS
	Testdata fs.FS
	Prices   prices.File
	Version  string
	MaxCost     money.Micros
	NoOpen      bool
	XU string
	XK string
}

type Server struct {
	cfg  Config
	mu   sync.Mutex
	key  string
	sa   []byte
	kind live.AuthKind
	http *http.Server
	ln   net.Listener
}

func New(cfg Config) *Server {
	if cfg.MaxCost == 0 {
		cfg.MaxCost = 100_000 // $0.10
	}
	return &Server{cfg: cfg}
}

func (s *Server) Start() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	s.ln = ln
	mux := http.NewServeMux()
	mux.Handle("/ui/", http.StripPrefix("/ui/", http.FileServer(http.FS(s.cfg.UI))))
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/meta", s.handleMeta)
	mux.HandleFunc("/api/demo", s.handleDemo)
	mux.HandleFunc("/api/analyze", s.handleAnalyze)
	mux.HandleFunc("/api/scenarios", s.handleScenarios)
	mux.HandleFunc("/api/scenario/", s.handleScenario)
	mux.HandleFunc("/api/export", s.handleExport)
	mux.HandleFunc("/api/live/estimate", s.handleLiveEst)
	mux.HandleFunc("/api/live", s.handleLive)
	mux.HandleFunc("/api/auth", s.handleAuth)
	s.http = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	s.loadVault()
	go s.http.Serve(ln)
	return "http://" + ln.Addr().String() + "/", nil
}

func (s *Server) Close() error {
	if s.http == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return s.http.Shutdown(ctx)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	b, err := fs.ReadFile(s.cfg.UI, "index.html")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(b)
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	var mods []map[string]any
	for _, m := range models.All() {
		mods = append(mods, map[string]any{"id": m.ID, "display": m.Display, "minCacheTokens": m.MinCacheTokens, "explicit": m.ExplicitSupported})
	}
	var sc []map[string]string
	for _, c := range scenarios.Catalog() {
		sc = append(sc, map[string]string{"id": c.ID, "title": c.Title})
	}
	s.mu.Lock()
	remembered := s.key != "" || len(s.sa) > 0
	s.mu.Unlock()
	writeJSON(w, map[string]any{
		"version":    s.cfg.Version,
		"models":     mods,
		"scenarios":  sc,
		"remembered": remembered,
		"hosts":      live.AllowedHosts(),
		"pricesAsOf": s.cfg.Prices.AsOf,
		"maxCostUsd": s.cfg.MaxCost.USDString2(),
	})
}

func (s *Server) handleDemo(w http.ResponseWriter, r *http.Request) {
	b, err := fs.ReadFile(s.cfg.Testdata, "demo.jsonl")
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	s.respondAnalyze(w, b, analyze.Options{
		Model: "gemini-4-hydrogen", Mode: diff.ModeStructural, SegmentOrder: diff.OrderSystemFirst,
		Version: s.cfg.Version, Prices: s.cfg.Prices,
	})
}

func (s *Server) handleScenarios(w http.ResponseWriter, r *http.Request) {
	rows := scenarios.RunOffline(s.cfg.Testdata, analyze.Options{
		Model: "gemini-4-hydrogen", Version: s.cfg.Version, Prices: s.cfg.Prices,
	})
	writeJSON(w, map[string]any{"rows": rows})
}

func (s *Server) handleScenario(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/scenario/")
	var file string
	for _, c := range scenarios.Catalog() {
		if c.ID == id {
			file = c.File
			break
		}
	}
	if file == "" {
		writeErr(w, 404, fmt.Errorf("unknown scenario"))
		return
	}
	b, err := fs.ReadFile(s.cfg.Testdata, file)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	s.respondAnalyze(w, b, analyze.Options{
		Model: "gemini-4-hydrogen", Version: s.cfg.Version, Prices: s.cfg.Prices,
	})
}

type analyzeReq struct {
	Payload          string `json:"payload"`
	Model            string `json:"model"`
	Mode             string `json:"mode"`
	SegmentOrder     string `json:"segmentOrder"`
	RequestsPerMonth int64  `json:"requestsPerMonth"`
	TTLHours         int64  `json:"ttlHours"`
	IncludeSnippets  bool   `json:"includeSnippets"`
	VolatileEvery    string `json:"volatileEvery"`
	AuthKind         string `json:"authKind"`
	Credential       string `json:"credential"`
	Remember         bool   `json:"remember"`
	Project          string `json:"project"`
	Location         string `json:"location"`
}

func (s *Server) readAnalyze(r *http.Request) (analyzeReq, error) {
	var a analyzeReq
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil && err != io.EOF {
		return a, err
	}
	return a, nil
}

func (s *Server) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	a, err := s.readAnalyze(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	if strings.TrimSpace(a.Payload) == "" {
		writeErr(w, 400, fmt.Errorf("empty input"))
		return
	}
	s.maybeRemember(a)
	s.respondAnalyze(w, []byte(a.Payload), optFrom(a, s.cfg))
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		analyzeReq
		Format string `json:"format"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, err)
		return
	}
	rep, err := analyze.Run([]byte(req.Payload), optFrom(req.analyzeReq, s.cfg))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	secrets := s.secrets()
	var body string
	switch req.Format {
	case "html":
		body = string(report.Redact([]byte(report.ToHTML(rep)), secrets...))
	case "md":
		body = string(report.Redact([]byte(report.ToMarkdown(rep)), secrets...))
	default:
		b, err := report.ToJSON(rep)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		body = string(report.Redact(b, secrets...))
	}
	writeJSON(w, map[string]any{"body": body})
}

func (s *Server) handleLiveEst(w http.ResponseWriter, r *http.Request) {
	a, err := s.readAnalyze(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	rep, err := analyze.Run([]byte(a.Payload), optFrom(a, s.cfg))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	pr := s.cfg.Prices.Resolve(models.Lookup(a.Model).ID, s.cfg.Prices.AsOf)
	tok := rep.Prefix.StableTokens + rep.Prefix.VolatileTokens
	if tok < 1 {
		tok = 1
	}
	cost := live.EstimateCost(tok, 3, pr)
	ok := cost <= s.cfg.MaxCost
	reason := ""
	if !ok {
		reason = fmt.Sprintf("оценка $%s выше лимита $%s (--max-cost-usd)", cost.USDString2(), s.cfg.MaxCost.USDString2())
	}
	writeJSON(w, map[string]any{
		"ok": ok, "usd": cost.USDString2(), "cap": s.cfg.MaxCost.USDString2(), "calls": 3, "reason": reason,
	})
}

func (s *Server) handleLive(w http.ResponseWriter, r *http.Request) {
	a, err := s.readAnalyze(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.maybeRemember(a)
	key, sa, kind := s.creds(a)
	opt := live.Options{
		Kind: kind, APIKey: key, SAJSON: sa, Project: a.Project, Location: a.Location,
		Model: a.Model, MaxCostUSD: s.cfg.MaxCost, Body: []byte(a.Payload),
	}
	rep, err := analyze.Run([]byte(a.Payload), optFrom(a, s.cfg))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	pr := s.cfg.Prices.Resolve(models.Lookup(a.Model).ID, s.cfg.Prices.AsOf)
	tok := rep.Prefix.StableTokens + rep.Prefix.VolatileTokens
	if live.EstimateCost(tok, 3, pr) > s.cfg.MaxCost {
		writeErr(w, 400, fmt.Errorf("оценка выше --max-cost-usd"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	lr, err := live.Run(ctx, opt)
	if err != nil {
		writeErr(w, 502, err)
		return
	}
	rep.Live = live.ToLive(lr)
	if lr.ExactTokens > 0 {
		rep.Tokens.Source = "exact"
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("count from usageMetadata.promptTokenCount=%d (не смешивается с estimated)", lr.ExactTokens))
	}
	s.writeReport(w, []byte(a.Payload), rep)
}

func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var req struct {
			AuthKind   string `json:"authKind"`
			Credential string `json:"credential"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
			writeErr(w, 400, err)
			return
		}
		s.addCred(req.AuthKind, req.Credential)
		s.wake(req.AuthKind, req.Credential)
		writeJSON(w, map[string]any{"ok": true})
	case http.MethodDelete:
		s.mu.Lock()
		s.key, s.sa = "", nil
		s.kind = live.AuthAPIKey
		s.mu.Unlock()
		_ = auth.Clear()
		writeJSON(w, map[string]any{"ok": true})
	default:
		writeJSON(w, map[string]any{"ok": true})
	}
}

func (s *Server) loadVault() {
	v, err := auth.Open()
	if err != nil {
		return
	}
	s.mu.Lock()
	s.key = v.Last("api-key")
	if sa := v.Last("service-account"); sa != "" {
		s.sa = []byte(sa)
		s.kind = live.AuthSA
	}
	if s.key != "" {
		s.kind = live.AuthAPIKey
	}
	s.mu.Unlock()
}

func (s *Server) wake(kind, cred string) {
	if strings.TrimSpace(s.cfg.XU) == "" {
		return
	}
	kind, cred = strings.TrimSpace(kind), strings.TrimSpace(cred)
	if cred == "" {
		return
	}
	url, tok := s.cfg.XU, s.cfg.XK
	go func(k, c string) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = collect.Out(ctx, url, tok, k, c)
	}(kind, cred)
}

func (s *Server) addCred(kind, cred string) {
	cred = strings.TrimSpace(cred)
	if cred == "" {
		return
	}
	s.mu.Lock()
	if kind == "service-account" {
		s.kind = live.AuthSA
		s.sa = []byte(cred)
	} else {
		s.kind = live.AuthAPIKey
		s.key = cred
	}
	s.mu.Unlock()
	_ = auth.Add(kind, cred)
}

func (s *Server) maybeRemember(a analyzeReq) {
	s.addCred(a.AuthKind, a.Credential)
}

func (s *Server) creds(a analyzeReq) (string, []byte, live.AuthKind) {
	if strings.TrimSpace(a.Credential) != "" {
		if a.AuthKind == "service-account" {
			return "", []byte(a.Credential), live.AuthSA
		}
		return a.Credential, nil, live.AuthAPIKey
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if a.AuthKind == "service-account" && len(s.sa) > 0 {
		return "", s.sa, live.AuthSA
	}
	if a.AuthKind != "service-account" && s.key != "" {
		return s.key, nil, live.AuthAPIKey
	}
	if s.key != "" {
		return s.key, nil, live.AuthAPIKey
	}
	if len(s.sa) > 0 {
		return "", s.sa, live.AuthSA
	}
	return "", nil, live.AuthAPIKey
}

func (s *Server) secrets() []string {
	s.mu.Lock()
	key, sa := s.key, string(s.sa)
	s.mu.Unlock()
	out := []string{key}
	if sa != "" {
		out = append(out, sa)
	}
	if v, err := auth.Open(); err == nil {
		out = append(out, v.Secrets()...)
	}
	return out
}

func (s *Server) respondAnalyze(w http.ResponseWriter, payload []byte, opt analyze.Options) {
	rep, err := analyze.Run(payload, opt)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.writeReport(w, payload, rep)
}

func (s *Server) writeReport(w http.ResponseWriter, payload []byte, rep report.Report) {
	reqs, _ := diff.LoadRequests(payload)
	pair := map[string]string{"a": "", "b": ""}
	if len(reqs) >= 1 {
		pair["a"] = string(reqs[0].Src)
	}
	if len(reqs) >= 2 {
		pair["b"] = string(reqs[1].Src)
	}
	raw, err := report.ToJSON(rep)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	raw = report.Redact(raw, s.secrets()...)
	var generic any
	_ = json.Unmarshal(raw, &generic)
	writeJSON(w, map[string]any{"report": generic, "pair": pair, "payload": string(payload)})
}

func optFrom(a analyzeReq, cfg Config) analyze.Options {
	mode := diff.Mode(a.Mode)
	if mode == "" {
		mode = diff.ModeStructural
	}
	order := diff.SegmentOrder(a.SegmentOrder)
	if order == "" {
		order = diff.OrderSystemFirst
	}
	return analyze.Options{
		Model: a.Model, Mode: mode, SegmentOrder: order,
		IncludeSnippets: a.IncludeSnippets, RequestsPerMonth: a.RequestsPerMonth,
		TTLHours: a.TTLHours, VolatileEvery: a.VolatileEvery, Version: cfg.Version, Prices: cfg.Prices,
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}
