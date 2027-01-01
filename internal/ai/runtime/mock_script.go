package runtime

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/cloudwego/eino/schema"
)

// SPEC-0041 Q5: the default mock provider is scenario-file driven. These
// embedded YAML scripts are production config assets (distinct from eval
// fixtures in deploy/eval/fixtures/). The scenario ENGINE types live inside
// the runtime boundary; the harness-only scenario package (test/eval scripted
// models) stays separate — production default path vs harness injection path
// are distinct entry points, asserted by the boundary guard (T016).

//go:embed mockdata/*.yaml
var mockdataFS embed.FS

type mockCallSpec struct {
	ID        string `yaml:"id"`
	Type      string `yaml:"type"`
	Name      string `yaml:"name"`
	Arguments string `yaml:"arguments"`
	Index     int    `yaml:"index"`
}

type mockStep struct {
	Content   string         `yaml:"content"`
	ToolCalls []mockCallSpec `yaml:"tool_calls"`
}

type mockUsageSpec struct {
	PromptTokens     int `yaml:"prompt_tokens"`
	CompletionTokens int `yaml:"completion_tokens"`
	TotalTokens      int `yaml:"total_tokens"`
}

type mockScript struct {
	Name          string         `yaml:"name"`
	RequiresTools []string       `yaml:"requires_tools"`
	MatchAny      []string       `yaml:"match_any"`
	MatchAll      []string       `yaml:"match_all"`
	Decision      mockStep       `yaml:"decision"`
	Answer        mockStep       `yaml:"answer"`
	Usage         *mockUsageSpec `yaml:"usage"`
}

type mockScriptFile struct {
	Scenarios []mockScript `yaml:"scenarios"`
}

var (
	mockScriptsOnce sync.Once
	mockScriptsList []mockScript
	mockScriptsErr  error
)

func loadMockScripts() ([]mockScript, error) {
	mockScriptsOnce.Do(func() {
		entries, err := fs.ReadDir(mockdataFS, "mockdata")
		if err != nil {
			mockScriptsErr = fmt.Errorf("read mockdata: %w", err)
			return
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if !e.IsDir() && (strings.HasSuffix(e.Name(), ".yaml") || strings.HasSuffix(e.Name(), ".yml")) {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		var out []mockScript
		for _, n := range names {
			raw, err := mockdataFS.ReadFile("mockdata/" + n)
			if err != nil {
				mockScriptsErr = fmt.Errorf("read mockdata/%s: %w", n, err)
				return
			}
			var f mockScriptFile
			if err := yaml.Unmarshal(raw, &f); err != nil {
				mockScriptsErr = fmt.Errorf("parse mockdata/%s: %w", n, err)
				return
			}
			for _, sc := range f.Scenarios {
				if sc.Name == "" || (sc.Decision.Content == "" && len(sc.Decision.ToolCalls) == 0) {
					mockScriptsErr = fmt.Errorf("mockdata/%s: scenario %q needs a name and a decision step", n, sc.Name)
					return
				}
			}
			out = append(out, f.Scenarios...)
		}
		if len(out) == 0 {
			mockScriptsErr = fmt.Errorf("no mock scenarios embedded")
			return
		}
		mockScriptsList = out
	})
	return mockScriptsList, mockScriptsErr
}

// selectMockScript returns the first scenario whose tool requirements and
// keyword predicates hold for this call, or nil for no match.
func selectMockScript(scripts []mockScript, toolNames map[string]bool, query string) *mockScript {
	for i := range scripts {
		sc := &scripts[i]
		known := true
		for _, t := range sc.RequiresTools {
			if !toolNames[t] {
				known = false
				break
			}
		}
		if !known {
			continue
		}
		if len(sc.MatchAll) > 0 {
			for _, k := range sc.MatchAll {
				if !strings.Contains(query, k) {
					known = false
					break
				}
			}
			if !known {
				continue
			}
		}
		if len(sc.MatchAny) > 0 {
			hit := false
			for _, k := range sc.MatchAny {
				if strings.Contains(query, k) {
					hit = true
					break
				}
			}
			if !hit {
				continue
			}
		}
		return sc
	}
	return nil
}

func toolSet(tools []*schema.ToolInfo) map[string]bool {
	out := make(map[string]bool, len(tools))
	for _, t := range tools {
		if t != nil {
			out[t.Name] = true
		}
	}
	return out
}

func expandQuery(arguments string, query string) string {
	return strings.ReplaceAll(arguments, "{{query}}", query)
}

// expandToolAnswer renders {{tool_answer}} against every trailing tool message
// in arrival order, so a parallel round's answer covers all results with the
// same deterministic formatter the v1 mock used (golden behavior maps 1:1).
func expandToolAnswer(content string, in []*schema.Message) (string, bool) {
	if !strings.Contains(content, "{{tool_answer}}") {
		return content, false
	}
	var answers []string
	for i := len(in) - 1; i >= 0; i-- {
		m := in[i]
		if m == nil || m.Role != schema.Tool {
			break
		}
		answers = append([]string{mockAnswer(m.ToolName, m.Content)}, answers...)
	}
	if len(answers) == 0 {
		return content, false
	}
	return strings.ReplaceAll(content, "{{tool_answer}}", strings.Join(answers, "\n")), true
}

// mockUsageMeta converts the scripted usage into Eino response metadata.
func (u *mockUsageSpec) meta() *schema.ResponseMeta {
	if u == nil {
		return nil
	}
	return &schema.ResponseMeta{Usage: &schema.TokenUsage{
		PromptTokens: u.PromptTokens, CompletionTokens: u.CompletionTokens, TotalTokens: u.TotalTokens,
	}}
}

// splitAnswerLines streams the answer as per-line deltas (deterministic chunk
// granularity for the v2 delta events).
func splitAnswerLines(content string) []string {
	if content == "" {
		return nil
	}
	if !strings.Contains(content, "\n") {
		return []string{content}
	}
	var parts []string
	var b strings.Builder
	for _, r := range content {
		b.WriteRune(r)
		if r == '\n' {
			parts = append(parts, b.String())
			b.Reset()
		}
	}
	if b.Len() > 0 {
		parts = append(parts, b.String())
	}
	return parts
}
