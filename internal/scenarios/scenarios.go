package scenarios

import (
	"fmt"
	"io/fs"

	"github.com/cachelab/cachelab/internal/analyze"
	"github.com/cachelab/cachelab/internal/models"
	"github.com/cachelab/cachelab/internal/report"
)

type Spec struct {
	ID       string
	File     string
	Title    string
	Expect   string
	WantKind string
}

func Catalog() []Spec {
	return []Spec{
		{ID: "append-only", File: "append-only.jsonl", Title: "стабильный префикс + растущий хвост", Expect: "~95% кэша (базовая линия)", WantKind: "append_only"},
		{ID: "mid-conversation-system", File: "mid-conversation-system.jsonl", Title: "system в середине истории", Expect: "0%, префикс сломан", WantKind: "mid_conversation_system"},
		{ID: "tools-after-contents", File: "tools-after-contents.jsonl", Title: "tools после contents", Expect: "промахи через раз", WantKind: "tools_after_contents"},
		{ID: "volatile-prefix", File: "volatile-prefix.jsonl", Title: "дата или ID в начале", Expect: "0% между сутками", WantKind: "volatile_literal_in_prefix"},
		{ID: "key-reorder", File: "key-reorder.jsonl", Title: "те же поля, другой порядок ключей", Expect: "промах: кэш смотрит на байты", WantKind: "key_reorder"},
		{ID: "below-minimum", File: "below-minimum.jsonl", Title: "префикс короче порога", Expect: "кэш не активируется", WantKind: "below_min_tokens"},
		{ID: "stream-tool-history", File: "stream-tool-history.jsonl", Title: "история tool-call слита иначе", Expect: "0% в стриме", WantKind: "array_reorder"},
	}
}

func Read(fsys fs.FS, file string) ([]byte, error) {
	return fs.ReadFile(fsys, file)
}

func RunOffline(fsys fs.FS, opt analyze.Options) []report.ScenarioRow {
	return runOffline(fsys, opt, false)
}

func RunOfflineAll(fsys fs.FS, opt analyze.Options) []report.ScenarioRow {
	return runOffline(fsys, opt, true)
}

func runOffline(fsys fs.FS, opt analyze.Options, allModels bool) []report.ScenarioRow {
	var rows []report.ScenarioRow
	list := []models.Info{models.Lookup(opt.Model)}
	if allModels {
		list = models.All()
	}
	for _, m := range list {
		mopt := opt
		mopt.Model = m.ID
		for _, s := range Catalog() {
			row := report.ScenarioRow{
				ID: s.ID, Hit: "untested", Kind: s.WantKind, Detail: s.Expect,
				Threshold: m.MinCacheTokens, Model: m.ID,
			}
			b, err := Read(fsys, s.File)
			if err != nil {
				row.Detail = err.Error()
				rows = append(rows, row)
				continue
			}
			rep, err := analyze.Run(b, mopt)
			if err != nil {
				row.Detail = err.Error()
				rows = append(rows, row)
				continue
			}
			row.Kind = rep.Divergence.Kind
			row.WantKind = s.WantKind
			row.Threshold = rep.Thresholds.MinimumTokens
			row.Passes = rep.Thresholds.Passes
			row.Hit = classifyHit(s, rep)
			row.Detail = hitDetail(s, rep)
			row.Verdict = "PASS"
			if row.Kind != s.WantKind {
				row.Verdict = "FAIL"
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func classifyHit(s Spec, rep report.Report) string {
	if !rep.Thresholds.Passes {
		if s.ID == "below-minimum" || !rep.Divergence.Diverged {
			return "below_threshold"
		}
		return "below_threshold"
	}
	if !rep.Divergence.Diverged {
		return "hit"
	}
	return "miss"
}

func hitDetail(s Spec, rep report.Report) string {
	if !rep.Thresholds.Passes {
		return fmt.Sprintf("порог %d не пройден (stable %d ток.)", rep.Thresholds.MinimumTokens, rep.Prefix.StableTokens)
	}
	switch s.ID {
	case "append-only":
		if !rep.Divergence.Diverged {
			return "префикс цел, хвост вырос"
		}
		return fmt.Sprintf("ожидали append-only, получили %s @ %s", rep.Divergence.Kind, rep.Divergence.Path)
	case "below-minimum":
		return "ниже порога активации"
	default:
		if rep.Divergence.Diverged {
			return rep.Divergence.Explanation
		}
		return "расхождения нет"
	}
}
