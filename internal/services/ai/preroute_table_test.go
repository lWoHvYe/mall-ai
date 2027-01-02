package ai

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"gopkg.in/yaml.v3"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/fakeendpoint"
)

// SPEC-0047 T007 red group A (table side). API surface pinned here:
// classify(surface, text) (runtime.Domain, confidence, basis), domainLexicon,
// knowledgeBlocklist — implementation lands in preroute.go (T009).

type routeCase struct {
	ID      string   `yaml:"id"`
	Tier    string   `yaml:"tier"`
	Surface string   `yaml:"surface"`
	Expect  string   `yaml:"expect"`
	Alt     []string `yaml:"alt"`
	Prompt  string   `yaml:"prompt"`
}

func loadRouteCases(t *testing.T) []routeCase {
	t.Helper()
	raw, err := os.ReadFile("../../../deploy/eval/domain-route-cases.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []routeCase `yaml:"cases"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Cases
}

func TestPrerouteJudgementSet(t *testing.T) {
	cases := loadRouteCases(t)
	held, ok := 0, 0
	gateN, gateOK := 0, 0
	for _, c := range cases {
		dom, conf, basis := classify(c.Surface, c.Prompt)
		var pass bool
		switch c.Expect {
		case "entry-knowledge":
			pass = dom == "" // knowledge must never lock
		case "lowconf-allowed":
			pass = dom == "" || (conf == "hit" && containsStr(c.Alt, string(dom)))
		default: // a domain enum
			pass = conf == "hit" && dom == runtime.Domain(c.Expect)
		}
		switch c.Tier {
		case "heldout-rewrite", "heldout-mixed", "blind":
			held++
			if pass {
				ok++
			} else {
				t.Logf("MISS %s: expect=%s got=(%s,%s,%s)", c.ID, c.Expect, dom, conf, basis)
			}
		case "gate":
			gateN++
			if pass {
				gateOK++
			} else {
				t.Logf("gate-tier note (measurement-only): %s expect=%s got=(%s,%s)", c.ID, c.Expect, dom, conf)
			}
		}
	}
	if held < 42 {
		t.Fatalf("heldout+blind cases = %d, want >= 42 (SC-002 + MJ-2 blind tier)", held)
	}
	// SC-002 acceptance: >= 90% over heldout tiers only.
	if float64(ok)/float64(held) < 0.90 {
		t.Fatalf("heldout first-hop accuracy = %d/%d (< 90%%)", ok, held)
	}
	t.Logf("judgement set: heldout %d/%d, gate(ref) %d/%d", ok, held, gateOK, gateN)
}

// n-gram guard (R-8/MN-8): no domain lexicon rule may verbatim-copy >= 8
// consecutive chars from any eval/gate prompt; knowledge patterns excluded
// (short anchors like 平台规则 legitimately appear). Enforced over ALL tiers
// to keep the audit honest.
func TestPrerouteLexiconCrossCheck(t *testing.T) {
	cases := loadRouteCases(t)
	// 1) every bucketed domain has >=1 lexicon rule, rules are surface-legal
	for surface, table := range map[string]map[string]runtime.Domain{
		"customer": domainByToolCustomer,
		"admin":    domainByToolAdmin,
	} {
		seen := map[runtime.Domain]bool{}
		for _, d := range table {
			seen[d] = true
		}
		for d := range seen {
			if len(domainLexicon[d]) == 0 {
				t.Fatalf("surface %s: bucketed domain %s has no lexicon rules", surface, d)
			}
			for _, r := range domainLexicon[d] {
				if r.re == nil {
					t.Fatalf("domain %s rule %s: nil pattern", d, r.id)
				}
			}
		}
	}
	// 2) knowledge anchor terms must not double as domain rules
	for _, kb := range knowledgeBlocklist {
		kbTerms := literalRuns(kb.src)
		for d, rules := range domainLexicon {
			for _, r := range rules {
				for _, lit := range literalRuns(r.src) {
					for _, kt := range kbTerms {
						if len([]rune(kt)) >= 2 && lit == kt {
							t.Fatalf("knowledge anchor %q leaked verbatim into domain %s rule %q (R-3c term-level, MN-4)", kt, d, r.id)
						}
					}
				}
			}
		}
	}
	// 3) review-flow vocabulary never routed (Q4 unchanged)
	for _, d := range []runtime.Domain{runtime.DomainProduct, runtime.DomainOrder, runtime.DomainMarketing, runtime.DomainOps} {
		for _, r := range domainLexicon[d] {
			if strings.Contains(r.src, "request_admin_review") || strings.Contains(r.src, "审核") {
				t.Fatalf("review vocabulary in domain %s rule %s (Q4)", d, r.id)
			}
		}
	}
	// 4) n-gram copy guard against gate prompts
	for _, c := range cases {
		for d, rules := range domainLexicon {
			for _, r := range rules {
				for _, lit := range literalRuns(r.src) {
					if len([]rune(lit)) >= 8 && strings.Contains(c.Prompt, lit) {
						t.Fatalf("lexicon rule %s/%s copies literal %q from prompt %s (R-8 fit-guard)", d, r.id, lit, c.ID)
					}
				}
			}
		}
	}
	// 4b) MN-5: domainLegalForSurface must mirror the bucket tables exactly
	// (single source; bucket evolution without lexicon/surface update turns red)
	for _, dom := range domainByToolCustomer {
		if !domainLegalForSurface("customer", dom) {
			t.Fatalf("bucketed customer domain %s rejected by domainLegalForSurface", dom)
		}
	}
	for _, dom := range domainByToolAdmin {
		if !domainLegalForSurface("admin", dom) {
			t.Fatalf("bucketed admin domain %s rejected by domainLegalForSurface", dom)
		}
	}
	if domainLegalForSurface("customer", runtime.DomainOps) || domainLegalForSurface("customer", runtime.DomainMarketing) ||
		domainLegalForSurface("admin", runtime.DomainProduct) || domainLegalForSurface("admin", runtime.DomainOrder) {
		t.Fatal("domainLegalForSurface admits a cross-surface domain")
	}
	// 5) surface legality probes: no cross-surface hit
	if d, conf, _ := classify("customer", "生成一个活动草案并试算满减力度"); conf == "hit" && d != "" {
		if d == runtime.DomainMarketing || d == runtime.DomainOps {
			t.Fatalf("customer classify hit admin domain %s", d)
		}
	}
	if d, conf, _ := classify("admin", "我的订单到哪了退款进度呢"); conf == "hit" && d == runtime.DomainOrder {
		t.Fatalf("admin classify hit customer-only domain %s", d)
	}
}

func TestPreroutePanicFailOpen(t *testing.T) {
	// classifier is total: weird inputs must degrade to no-lock (lowconf)
	for _, probe := range []string{"", strings.Repeat("哈", 2000), "𝟵𝟬𝟬乱码\U0001F600", "%!(badunicode)"} {
		d, conf, _ := classify("customer", probe)
		if d != "" || conf != "lowconf" {
			t.Fatalf("probe %.10q must fail-open to lowconf, got (%s,%s)", probe, d, conf)
		}
	}
	// surface legality of every hit across the whole set
	for _, c := range loadRouteCases(t) {
		d, conf, _ := classify(c.Surface, c.Prompt)
		if conf != "hit" {
			continue
		}
		if c.Surface == "customer" && (d == runtime.DomainMarketing || d == runtime.DomainOps) {
			t.Fatalf("hit on admin-only domain %s for customer (%s)", d, c.ID)
		}
		if c.Surface == "admin" && (d == runtime.DomainProduct || d == runtime.DomainOrder) {
			t.Fatalf("hit on customer-only domain %s for admin (%s)", d, c.ID)
		}
	}
}

func containsStr(v []string, s string) bool {
	for _, x := range v {
		if x == s {
			return true
		}
	}
	return false
}

func containsSubstrings(hay, needle string) bool {
	return strings.Contains(hay, needle)
}

// literalRuns extracts contiguous CJK/word literal runs from a regex source
// (metacharacters/escapes break runs) for the n-gram fit guard.
func literalRuns(src string) []string {
	var out []string
	cur := make([]rune, 0, len(src))
	flush := func() {
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = cur[:0]
		}
	}
	for _, r := range src {
		if unicode.Is(unicode.Han, r) || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			cur = append(cur, r)
		} else {
			flush()
		}
	}
	flush()
	return out
}

var _ = regexp.MustCompile

// TestPrerouteAssemblyParity (T011 red): wire-level evidence that
// Deps.Preroute=true injects the per-turn lock hint into the ENTRY request
// (and the narrow protocol into the locked child request), while
// Preroute=false / knowledge prompts keep the 0046 request shapes untouched
// (B5/B6 anchors).
func TestPrerouteAssemblyParity(t *testing.T) {
	script := func() *fakeendpoint.Server {
		return fakeendpoint.New("deepseek-chat",
			fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
				{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "e1", Type: "function", Name: "product", ArgsDelta: `{"request":"推荐一款手机"}`}},
				{Finish: "tool_calls"},
			}},
			fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
				{Role: "assistant", Content: "推荐机械键盘"},
				{Finish: "stop"},
			}},
			fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
				{Role: "assistant", Content: "已为您推荐。"},
				{Finish: "stop"},
			}},
		)
	}
	run := func(preroute bool, prompt string) []string {
		srv := script()
		defer srv.Close()
		d, prov := splitDepsWith(srv.URL(), false, func(dd *Deps) { dd.Preroute = preroute })
		runner, err := buildADKAgent(context.Background(), prov, d, false)
		if err != nil {
			t.Fatal(err)
		}
		svc, _, stream := splitSvc(t, runner)
		if err := svc.Chat(&aiv1.AIChatRequest{UserId: 9, SessionId: "pr-flow", Message: prompt}, stream); err != nil {
			t.Fatal(err)
		}
		var bodies []string
		for _, r := range srv.Requests() {
			bodies = append(bodies, r.Body)
		}
		return bodies
	}
	on := run(true, "推荐一款手机")
	if len(on) < 2 || !strings.Contains(on[0], "预路由已定域") || !strings.Contains(on[0], "product") {
		t.Fatalf("entry request lacks preroute hint: %.300v", on)
	}
	if !strings.Contains(on[1], "域内查询为空属正常") {
		t.Fatalf("locked child request lacks narrow protocol: req1=%.200s", on[1])
	}
	off := run(false, "推荐一款手机")
	for i, b := range off {
		if strings.Contains(b, "预路由已定域") || strings.Contains(b, "域内查询为空属正常") {
			t.Fatalf("Preroute=false leaked 0047 text at req %d (B6 parity)", i)
		}
		if !strings.Contains(b, "查询结果为空时") && strings.Contains(b, "域协议") {
			t.Fatalf("child lost the 0046 suffix under Preroute=false: %.200s", b)
		}
	}
	kn := run(true, "退货政策是什么")
	for i, b := range kn {
		if strings.Contains(b, "预路由已定域") {
			t.Fatalf("knowledge prompt must not lock (req %d)", i)
		}
	}
}

// TestRescuedSingleUsage (review MN-6 / T012): a turn that DOES trip the
// lock-refusal path (model disobeys the injected hint) still aggregates into
// exactly one usage event, keeps usage-before-done, and never escalates to
// an error terminal (Q6 + contracts §1 rescued semantics at wire level).
func TestRescuedSingleUsage(t *testing.T) {
	srv := fakeendpoint.New("deepseek-chat",
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			// prompt classifies to product (推荐/手机 anchors); entry disobeys -> order first
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "v1", Type: "function", Name: "order_aftersales", ArgsDelta: `{"request":"推荐一款手机"}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "v2", Type: "function", Name: "product", ArgsDelta: `{"request":"推荐一款手机"}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "推荐机械键盘"},
			{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 30, CompletionTokens: 12, TotalTokens: 42}},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "已为您推荐。"},
			{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 20, CompletionTokens: 5, TotalTokens: 25}},
		}},
	)
	defer srv.Close()
	d, prov := splitDepsWith(srv.URL(), false, func(dd *Deps) { dd.Preroute = true })
	runner, err := buildADKAgent(context.Background(), prov, d, false)
	if err != nil {
		t.Fatal(err)
	}
	svc, _, stream := splitSvc(t, runner)
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: 12, SessionId: "resc-usage", Message: "推荐一款手机"}, stream); err != nil {
		t.Fatal(err)
	}
	usage, done, errs := 0, 0, 0
	for _, ev := range stream.events {
		switch ev.GetType() {
		case "usage":
			usage++
		case "done":
			done++
		case "error":
			errs++
		}
	}
	if errs != 0 || usage != 1 || done != 1 {
		t.Fatalf("rescued path wire contract: usage=%d done=%d errors=%d", usage, done, errs)
	}
	for _, ev := range stream.events {
		if ev.GetType() != "usage" {
			continue
		}
		var m map[string]int64
		if err := json.Unmarshal([]byte(ev.GetPayloadJson()), &m); err != nil {
			t.Fatal(err)
		}
		if m["prompt_tokens"] < 30 {
			t.Fatalf("refusal rounds escaped usage: %s", ev.GetPayloadJson())
		}
	}
}
