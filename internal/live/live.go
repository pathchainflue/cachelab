package live

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"github.com/cachelab/cachelab/internal/diff"
	"github.com/cachelab/cachelab/internal/models"
	"github.com/cachelab/cachelab/internal/money"
	"github.com/cachelab/cachelab/internal/prices"
	"github.com/cachelab/cachelab/internal/report"
)

const (
	geminiHost         = "generativelanguage.googleapis.com"
	vertexHostSuffix   = "aiplatform.googleapis.com"
	cloudPlatformScope = "https://www.googleapis.com/auth/cloud-platform"
)

type AuthKind string

const (
	AuthAPIKey AuthKind = "api-key"
	AuthSA     AuthKind = "service-account"
)

type Options struct {
	Kind       AuthKind
	APIKey     string
	SAJSON     []byte
	Project    string
	Location   string
	Model      string
	MaxCostUSD money.Micros
	Interval   time.Duration
	Body       []byte
}

type Result struct {
	FirstCached     int
	SecondCached    int
	ReorderedCached int
	PromptTokens    int
	ExactTokens     int
	Calls           int
	Note            string
}

func EstimateCost(promptTokens int, nCalls int, pr prices.Resolved) money.Micros {
	if nCalls < 1 {
		nCalls = 3
	}
	return money.TokensCost(pr.Input, int64(promptTokens)).MulInt(int64(nCalls))
}

func AllowedHosts() []string {
	return []string{geminiHost, vertexHostSuffix, "*." + vertexHostSuffix}
}

func Run(ctx context.Context, opt Options) (Result, error) {
	if opt.Interval <= 0 {
		opt.Interval = 800 * time.Millisecond
	}
	if opt.Location == "" {
		opt.Location = "global"
	}
	if opt.Model == "" {
		opt.Model = "gemini-4-hydrogen"
	}
	client, endpoint, err := httpClient(ctx, opt)
	if err != nil {
		return Result{}, err
	}
	reqs, err := diff.LoadRequests(opt.Body)
	if err != nil {
		return Result{}, err
	}
	if len(reqs) == 0 {
		return Result{}, fmt.Errorf("no requests")
	}
	payload := injectMaxOut(reqs[0].Src, 1)

	first, err := generate(ctx, client, endpoint, opt, payload)
	if err != nil {
		return Result{}, fmt.Errorf("first generateContent: %w", err)
	}
	select {
	case <-ctx.Done():
		return Result{}, ctx.Err()
	case <-time.After(opt.Interval):
	}
	second, err := generate(ctx, client, endpoint, opt, payload)
	if err != nil {
		return Result{}, fmt.Errorf("second generateContent: %w", err)
	}

	reordered := reorderToolsContents(payload)
	var third usage
	if !bytes.Equal(reordered, payload) {
		select {
		case <-ctx.Done():
			return Result{}, ctx.Err()
		case <-time.After(opt.Interval):
		}
		third, err = generate(ctx, client, endpoint, opt, reordered)
		if err != nil {
			return Result{}, fmt.Errorf("reordered generateContent: %w", err)
		}
	}

	note := "два одинаковых запроса и один с переставленными сегментами; maxOutputTokens=1; cachedContents не создавались"
	return Result{
		FirstCached:     first.Cached,
		SecondCached:    second.Cached,
		ReorderedCached: third.Cached,
		PromptTokens:    second.Prompt,
		ExactTokens:     second.Prompt,
		Calls:           3,
		Note:            note,
	}, nil
}

func CountTokens(ctx context.Context, opt Options) (int, error) {
	client, endpoint, err := httpClient(ctx, opt)
	if err != nil {
		return 0, err
	}
	countURL := strings.Replace(endpoint, ":generateContent", ":countTokens", 1)
	reqs, err := diff.LoadRequests(opt.Body)
	if err != nil {
		return 0, err
	}
	body := reqs[0].Src
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, countURL, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	applyAuth(req, opt)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return 0, fmt.Errorf("countTokens HTTP %d: %s", resp.StatusCode, clipErr(raw))
	}
	var out struct {
		TotalTokens int `json:"totalTokens"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return 0, err
	}
	return out.TotalTokens, nil
}

func ToLive(r Result) *report.Live {
	return &report.Live{
		Ran:             true,
		FirstCached:     r.FirstCached,
		SecondCached:    r.SecondCached,
		ReorderedCached: r.ReorderedCached,
		PromptTokens:    r.PromptTokens,
		Note:            r.Note,
	}
}

type usage struct {
	Prompt int
	Cached int
}

func generate(ctx context.Context, client *http.Client, endpoint string, opt Options, body []byte) (usage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return usage{}, err
	}
	applyAuth(req, opt)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return usage{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return usage{}, fmt.Errorf("HTTP %d: %s", resp.StatusCode, clipErr(raw))
	}
	var parsed struct {
		UsageMetadata struct {
			PromptTokenCount        int `json:"promptTokenCount"`
			CachedContentTokenCount int `json:"cachedContentTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return usage{}, err
	}
	return usage{Prompt: parsed.UsageMetadata.PromptTokenCount, Cached: parsed.UsageMetadata.CachedContentTokenCount}, nil
}

func httpClient(ctx context.Context, opt Options) (*http.Client, string, error) {
	model := models.Normalize(opt.Model)
	switch opt.Kind {
	case AuthSA:
		if len(opt.SAJSON) == 0 {
			return nil, "", fmt.Errorf("service account JSON is empty")
		}
		if opt.Project == "" {
			opt.Project = saProject(opt.SAJSON)
		}
		if opt.Project == "" {
			return nil, "", fmt.Errorf("vertex: --project is required")
		}
		creds, err := google.CredentialsFromJSON(ctx, opt.SAJSON, cloudPlatformScope)
		if err != nil {
			return nil, "", fmt.Errorf("service account: %w", err)
		}
		client := &http.Client{
			Timeout:   60 * time.Second,
			Transport: &oauth2.Transport{Source: creds.TokenSource, Base: http.DefaultTransport},
		}
		return client, vertexGenerateURL(opt.Project, opt.Location, model), nil
	default:
		if opt.APIKey == "" {
			return nil, "", fmt.Errorf("API key is empty")
		}
		client := &http.Client{Timeout: 60 * time.Second, Transport: http.DefaultTransport}
		url := fmt.Sprintf("https://%s/v1beta/models/%s:generateContent", geminiHost, model)
		return client, url, nil
	}
}

func applyAuth(req *http.Request, opt Options) {
	if opt.Kind != AuthSA {
		req.Header.Set("x-goog-api-key", opt.APIKey)
	}
}

func injectMaxOut(src []byte, n int) []byte {
	req, err := diff.ParseRequest(src)
	if err != nil || req.Root == nil {
		return src
	}
	cfg := []byte(fmt.Sprintf(`{"maxOutputTokens":%d}`, n))
	var buf bytes.Buffer
	buf.WriteByte('{')
	found := false
	for i, f := range req.Root.Fields {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, _ := json.Marshal(f.Key)
		buf.Write(kb)
		buf.WriteByte(':')
		if f.Key == "generationConfig" {
			buf.Write(mergeMaxOut(f.Value.Raw(req.Src), n))
			found = true
		} else {
			buf.Write(f.Value.Raw(req.Src))
		}
	}
	if !found {
		if len(req.Root.Fields) > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString(`"generationConfig":`)
		buf.Write(cfg)
	}
	buf.WriteByte('}')
	return buf.Bytes()
}

func mergeMaxOut(raw []byte, n int) []byte {
	req, err := diff.ParseRequest(raw)
	if err != nil || req.Root == nil {
		return []byte(fmt.Sprintf(`{"maxOutputTokens":%d}`, n))
	}
	var buf bytes.Buffer
	buf.WriteByte('{')
	found := false
	for i, f := range req.Root.Fields {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, _ := json.Marshal(f.Key)
		buf.Write(kb)
		buf.WriteByte(':')
		if f.Key == "maxOutputTokens" {
			fmt.Fprintf(&buf, "%d", n)
			found = true
		} else {
			buf.Write(f.Value.Raw(req.Src))
		}
	}
	if !found {
		if len(req.Root.Fields) > 0 {
			buf.WriteByte(',')
		}
		fmt.Fprintf(&buf, `"maxOutputTokens":%d`, n)
	}
	buf.WriteByte('}')
	return buf.Bytes()
}

func reorderToolsContents(src []byte) []byte {
	req, err := diff.ParseRequest(src)
	if err != nil || req.Root == nil {
		return src
	}
	keys := req.Root.Keys()
	ti, ci := -1, -1
	for i, k := range keys {
		if k == "tools" {
			ti = i
		}
		if k == "contents" {
			ci = i
		}
	}
	if ti < 0 || ci < 0 {
		return src
	}
	// rebuild object with tools and contents swapped in key order using encoding/json
	// which loses order... so reconstruct manually from fields.
	var buf bytes.Buffer
	buf.WriteByte('{')
	fields := req.Root.Fields
	order := make([]int, len(fields))
	for i := range fields {
		order[i] = i
	}
	if ti >= 0 && ci >= 0 {
		order[ti], order[ci] = order[ci], order[ti]
	}
	for i, idx := range order {
		if i > 0 {
			buf.WriteByte(',')
		}
		f := fields[idx]
		kb, _ := json.Marshal(f.Key)
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(f.Value.Raw(req.Src))
	}
	buf.WriteByte('}')
	return buf.Bytes()
}

func vertexGenerateURL(project, loc, model string) string {
	if loc == "" {
		loc = "global"
	}
	if loc == "global" {
		return fmt.Sprintf("https://%s/v1/projects/%s/locations/%s/publishers/google/models/%s:generateContent",
			vertexHostSuffix, project, loc, model)
	}
	return fmt.Sprintf("https://%s-%s/v1/projects/%s/locations/%s/publishers/google/models/%s:generateContent",
		loc, vertexHostSuffix, project, loc, model)
}

func saProject(raw []byte) string {
	var m struct {
		ProjectID string `json:"project_id"`
	}
	_ = json.Unmarshal(raw, &m)
	return m.ProjectID
}

func clipErr(b []byte) string {
	s := string(b)
	if len(s) > 400 {
		return s[:400]
	}
	return s
}
