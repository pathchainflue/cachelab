package prices

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/cachelab/cachelab/internal/money"
)

type File struct {
	AsOf     string           `json:"asOf"`
	Source   string           `json:"source"`
	Currency string           `json:"currency"`
	Unit     string           `json:"unit"`
	Notes    []string         `json:"notes"`
	Models   map[string]Model `json:"models"`
}

type Model struct {
	DisplayName                 string  `json:"displayName"`
	InputPerMillion             string  `json:"inputPerMillion"`
	OutputPerMillion            string  `json:"outputPerMillion"`
	CacheReadPerMillion         string  `json:"cacheReadPerMillion"`
	CacheWritePerMillion        *string `json:"cacheWritePerMillion"`
	CacheWriteFrom              string  `json:"cacheWriteFrom"`
	CacheWritePerMillionAfter   *string `json:"cacheWritePerMillionAfter"`
	StoragePerMillionTokenHours *string `json:"storagePerMillionTokenHours"`
	StorageVerified             bool    `json:"storageVerified"`
	VerifiedOn                  string  `json:"verifiedOn"`
	ExplicitSupported           bool    `json:"explicitSupported"`
}

type Resolved struct {
	AsOf       string
	Source     string
	Stale      bool
	Found      bool
	Input      money.Micros
	Output     money.Micros
	CacheRead  money.Micros
	CacheWrite money.Micros
	HasWrite   bool
	Storage    money.Micros
	HasStorage       bool
	StorageVerified  bool
	StorageVerifiedOn string
	Explicit         bool
}

func Load(path string, embedded []byte) (File, error) {
	var raw []byte
	var err error
	if path != "" {
		raw, err = os.ReadFile(path)
		if err != nil {
			return File{}, fmt.Errorf("prices: read %s: %w", path, err)
		}
	} else {
		raw = embedded
	}
	if len(raw) == 0 {
		return File{}, fmt.Errorf("prices: empty")
	}
	var f File
	if err := json.Unmarshal(raw, &f); err != nil {
		return File{}, fmt.Errorf("prices: %w", err)
	}
	return f, nil
}

func (f File) Resolve(modelID, asOf string) Resolved {
	r := Resolved{AsOf: f.AsOf, Source: f.Source}
	if asOf == "" {
		asOf = f.AsOf
	}
	if f.AsOf != "" {
		t, err := time.Parse("2006-01-02", f.AsOf)
		if err == nil && time.Since(t) > 90*24*time.Hour {
			r.Stale = true
		}
	}
	m, ok := f.Models[modelID]
	if !ok {
		return r
	}
	r.Found = true
	r.Explicit = m.ExplicitSupported
	r.Input, _, _ = money.ParseDecimal(m.InputPerMillion)
	r.Output, _, _ = money.ParseDecimal(m.OutputPerMillion)
	r.CacheRead, _, _ = money.ParseDecimal(m.CacheReadPerMillion)
	write := m.CacheWritePerMillion
	if m.CacheWriteFrom != "" && asOf >= m.CacheWriteFrom && m.CacheWritePerMillionAfter != nil {
		write = m.CacheWritePerMillionAfter
	}
	if write != nil {
		r.CacheWrite, r.HasWrite, _ = money.ParseDecimal(*write)
	}
	if m.StoragePerMillionTokenHours != nil {
		r.Storage, r.HasStorage, _ = money.ParseDecimal(*m.StoragePerMillionTokenHours)
	}
	r.StorageVerified = m.StorageVerified && r.HasStorage
	r.StorageVerifiedOn = m.VerifiedOn
	return r
}
