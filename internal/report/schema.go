package report

import "encoding/json"

type Report struct {
	SchemaVersion    int        `json:"schemaVersion"`
	GeneratedAt      string     `json:"generatedAt"`
	Tool             Tool       `json:"tool"`
	Input            Input      `json:"input"`
	Tokens           Tokens     `json:"tokens"`
	Prefix           Prefix     `json:"prefix"`
	Divergence       Divergence `json:"divergence"`
	Thresholds       Thresholds `json:"thresholds"`
	Cost             *Cost      `json:"cost,omitempty"`
	ExplicitVerdict  Verdict    `json:"explicitVerdict"`
	Warnings         []string   `json:"warnings"`
	Formula          string     `json:"formula,omitempty"`
	Segments         []Segment  `json:"segments,omitempty"`
	PhysicalOrder    []string   `json:"physicalOrder,omitempty"`
	Live             *Live      `json:"live,omitempty"`
	ContainsSecrets  bool       `json:"-"`
	ContainsSnippets bool       `json:"-"`
}

type Tool struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type Input struct {
	Requests     int    `json:"requests"`
	Model        string `json:"model"`
	Mode         string `json:"mode"`
	SegmentOrder string `json:"segmentOrder"`
}

type Tokens struct {
	Source         string  `json:"source"`
	Coefficient    float64 `json:"coefficient"`
	ErrorMarginPct int     `json:"errorMarginPct"`
}

type Prefix struct {
	StableTokens   int     `json:"stableTokens"`
	VolatileTokens int     `json:"volatileTokens"`
	StableRatio    float64 `json:"stableRatio"`
	Basis          string  `json:"basis,omitempty"` // "bytes" | "segments"
}

type Divergence struct {
	Diverged       bool     `json:"diverged"`
	Kind           string   `json:"kind"`
	SecondaryKinds []string `json:"secondaryKinds,omitempty"`
	Path           string   `json:"path"`
	Offset         int      `json:"offset"`
	OffsetA        int      `json:"offsetA"`
	OffsetB        int      `json:"offsetB"`
	OffsetChars    int      `json:"offsetChars"`
	Explanation    string   `json:"explanation"`
	Snippet        *Snippet `json:"snippet,omitempty"`
}

type Snippet struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

type Thresholds struct {
	MinimumTokens int  `json:"minimumTokens"`
	Passes        bool `json:"passes"`
}

type Cost struct {
	Currency       string         `json:"currency"`
	PricesAsOf     string         `json:"pricesAsOf"`
	Source         string         `json:"source,omitempty"`
	Assumption     string         `json:"assumption,omitempty"`
	Range          *CostRange     `json:"range,omitempty"`
	ExplicitWrites *int64         `json:"explicitWrites,omitempty"`
	Scenarios      []CostScenario `json:"scenarios"`
}

type CostRange struct {
	Worst json.RawMessage `json:"worst"`
	Best  json.RawMessage `json:"best"`
}

type CostScenario struct {
	Name           string          `json:"name"`
	MonthlyUSD     json.RawMessage `json:"monthlyUsd"`
	AssumedHitRate json.RawMessage `json:"assumedHitRate,omitempty"`
}

type Verdict struct {
	Recommended       bool   `json:"recommended"`
	Reason            string `json:"reason"`
	BreakEvenRequests *int64 `json:"breakEvenRequests"`
	Unavailable       bool   `json:"unavailable,omitempty"`
}

type Segment struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Offset int    `json:"offset"`
	Tokens int    `json:"tokens"`
	Stable bool   `json:"stable"`
	Text   string `json:"text,omitempty"`
}

type Live struct {
	Ran             bool   `json:"ran"`
	FirstCached     int    `json:"firstCachedTokenCount"`
	SecondCached    int    `json:"secondCachedTokenCount"`
	ReorderedCached int    `json:"reorderedCachedTokenCount"`
	PromptTokens    int    `json:"promptTokenCount"`
	Note            string `json:"note"`
}

type ScenarioRow struct {
	ID        string `json:"id"`
	Hit       string `json:"hit"` // hit | miss | untested | below_threshold | n/a
	Kind      string `json:"kind"`
	WantKind  string `json:"wantKind,omitempty"`
	Verdict   string `json:"verdict,omitempty"` // PASS | FAIL
	Detail    string `json:"detail"`
	Threshold int    `json:"threshold"`
	Passes    bool   `json:"passes"`
	Model     string `json:"model,omitempty"`
}
