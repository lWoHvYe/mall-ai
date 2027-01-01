package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/fakeendpoint"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/scenario"
)

// SPEC-0041 A2.5 / T004: Q1 baseline measurement on the CURRENT implementation
// (v1 event vocabulary, toolAwareModel full-aggregation first packet,
// ExecuteSequentially). Seam = the neutral contract.MessageStream returned by
// the runtime agent: services/ai maps every content chunk 1:1 and synchronously
// to a "delta" event, so first-content time == TTFB of the first SSE-visible
// event, and stream end == the point where "done" becomes sendable.
// Data sources per Q1/Q2 rulings: local fakeendpoint + scenario mock, no live
// credentials (§12-4 A). Two passes per run; evidence (JSON) is written when
// MALL_AI_Q1_EVIDENCE names the evidence directory.

const (
	q1SamplesPerPass = 30
	q1Passes         = 2
	q1BreakSamples   = 15
)

type q1Stat struct {
	N      int     `json:"n"`
	P50Ms  float64 `json:"p50_ms"`
	P95Ms  float64 `json:"p95_ms"`
	MeanMs float64 `json:"mean_ms"`
	MinMs  float64 `json:"min_ms"`
	MaxMs  float64 `json:"max_ms"`
	StdMs  float64 `json:"stdev_ms"`
}

func statOf(samples []time.Duration) q1Stat {
	if len(samples) == 0 {
		return q1Stat{}
	}
	vals := make([]float64, len(samples))
	var sum float64
	for i, d := range samples {
		vals[i] = float64(d.Microseconds()) / 1000.0
		sum += vals[i]
	}
	sorted := append([]float64(nil), vals...)
	sort.Float64s(sorted)
	mean := sum / float64(len(vals))
	var varSum float64
	for _, v := range vals {
		varSum += (v - mean) * (v - mean)
	}
	rank := func(p float64) float64 {
		idx := int(math.Ceil(p*float64(len(sorted)))) - 1
		if idx < 0 {
			idx = 0
		}
		if idx >= len(sorted) {
			idx = len(sorted) - 1
		}
		return sorted[idx]
	}
	return q1Stat{
		N: len(vals), P50Ms: rank(0.50), P95Ms: rank(0.95), MeanMs: mean,
		MinMs: sorted[0], MaxMs: sorted[len(sorted)-1], StdMs: math.Sqrt(varSum / float64(len(vals))),
	}
}

// q1Collector aggregates pass results for the evidence file.
type q1Collector struct {
	Metrics map[string][]q1Stat `json:"metrics"` // name -> per-pass stats
	Extras  map[string]any      `json:"extras"`
}

// q1ExitGate enables the frozen Q1 numeric gate (T020 exit measurement).
func q1ExitGate() bool { return os.Getenv("MALL_AI_Q1_EXIT") != "" }

func newQ1Collector() *q1Collector {
	return &q1Collector{Metrics: map[string][]q1Stat{}, Extras: map[string]any{}}
}

func (c *q1Collector) add(name string, st q1Stat) {
	c.Metrics[name] = append(c.Metrics[name], st)
}

func writeQ1Evidence(t *testing.T, c *q1Collector, name string) {
	t.Helper()
	dir := os.Getenv("MALL_AI_Q1_EVIDENCE")
	if dir == "" {
		t.Log("MALL_AI_Q1_EVIDENCE unset; evidence not written (numbers logged above)")
		return
	}
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	c.Extras["measured_at"] = time.Now().UTC().Format(time.RFC3339)
	c.Extras["go_version"] = runtime.Version()
	c.Extras["platform"] = fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH)
	c.Extras["num_cpu"] = runtime.NumCPU()
	c.Extras["samples_per_pass"] = q1SamplesPerPass
	c.Extras["break_samples"] = q1BreakSamples
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "Q1-BASELINE-"+name+".json")
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("evidence written: %s", path)
}

type q1RunResult struct {
	ttfb     time.Duration
	endToEnd time.Duration
	content  strings.Builder
	sequence []string // neutral chunk signature for determinism comparison
	err      error
}

// runQ1Agent drives one agent.Stream turn against the fake endpoint and
// returns TTFB (first assistant content chunk), end-to-end (stream EOF) and
// the chunk sequence.
func runQ1Agent(ctx context.Context, agent contract.Agent) q1RunResult {
	t0 := time.Now()
	stream, err := agent.Stream(ctx, []*contract.Message{contract.UserMessage("帮我找键盘")})
	if err != nil {
		return q1RunResult{err: err}
	}
	defer stream.Close()
	var res q1RunResult
	var firstContent time.Time
	for {
		chunk, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			res.err = recvErr
			break
		}
		if chunk == nil {
			continue
		}
		sig := string(chunk.Role) + "|" + chunk.Content + "|" + chunk.ToolName
		res.sequence = append(res.sequence, sig)
		if chunk.Role == contract.RoleAssistant && chunk.Content != "" {
			if firstContent.IsZero() {
				firstContent = time.Now()
			}
			res.content.WriteString(chunk.Content)
		}
	}
	res.endToEnd = time.Since(t0)
	if !firstContent.IsZero() {
		res.ttfb = firstContent.Sub(t0)
	}
	return res
}

func q1Tool(t *testing.T) contract.Tool {
	t.Helper()
	tool, err := InferTool("search_products", "search products", func(_ context.Context, in struct {
		Query string `json:"query"`
	}) (string, error) {
		return `{"products":[{"name":"机械键盘 K87","min_price_cent":29900},{"name":"静音键盘 Q1","min_price_cent":19900}]}`, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tool
}

func q1AgentConfig(tool contract.Tool, provider contract.ProviderConfig) AgentConfig {
	return AgentConfig{
		Name: "q1-baseline", Description: "q1 baseline", Instruction: "be brief",
		MaxIterations: 3, Tools: []contract.Tool{tool}, Provider: provider,
	}
}

// TestQ1BaselineFakeEndpoint measures TTFB p50 / end-to-end p95 through the
// real deepseek adapter path (eino-ext SSE decoding + toolAwareModel buffering
// + ADK loop + tool round trip) against the reusable fake endpoint.
func TestQ1BaselineFakeEndpoint(t *testing.T) {
	srv := fakeendpoint.New("deepseek-chat",
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "call-b1", Type: "function", Name: "search_products", ArgsDelta: `{"query":`}},
			{ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ArgsDelta: `"键盘"}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "为你", Delay: 10 * time.Millisecond},
			{Content: "找到 2 件", Delay: 8 * time.Millisecond},
			{Content: "键盘：", Delay: 8 * time.Millisecond},
			{Content: "机械键盘 K87", Delay: 8 * time.Millisecond},
			{Content: "（¥299.00）", Delay: 8 * time.Millisecond},
			{Content: "、静音键盘 Q1", Delay: 8 * time.Millisecond},
			{Content: "（¥199.00）。", Delay: 8 * time.Millisecond},
			{Content: "需要按价格再筛选吗？", Delay: 8 * time.Millisecond},
			{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 12, CompletionTokens: 42, TotalTokens: 54}},
		}},
	)
	defer srv.Close()

	agent, err := NewAgent(context.Background(), q1AgentConfig(q1Tool(t), contract.ProviderConfig{
		Provider: "deepseek", APIKey: "fake-key", BaseURL: srv.URL() + "/",
		Model: "deepseek-chat", MaxTokens: 256, TimeoutSec: 10,
	}))
	if err != nil {
		t.Fatal(err)
	}

	wantContent := "为你找到 2 件键盘：机械键盘 K87（¥299.00）、静音键盘 Q1（¥199.00）。需要按价格再筛选吗？"
	// Scripted provider-side generation time: resp1 fast + resp2 delays (10+8*7).
	scriptedGeneration := 66 * time.Millisecond

	c := newQ1Collector()
	var ttfbs, e2es []time.Duration
	for pass := 0; pass < q1Passes; pass++ {
		ttfbs, e2es = nil, nil
		for i := 0; i < q1SamplesPerPass; i++ {
			res := runQ1Agent(context.Background(), agent)
			if res.err != nil {
				t.Fatalf("pass %d sample %d: %v", pass, i, res.err)
			}
			if got := res.content.String(); got != wantContent {
				t.Fatalf("pass %d content = %q, want %q", pass, got, wantContent)
			}
			if res.ttfb <= 0 {
				t.Fatalf("pass %d sample %d: no content chunk", pass, i)
			}
			ttfbs = append(ttfbs, res.ttfb)
			e2es = append(e2es, res.endToEnd)
		}
		if pass == 0 && len(srv.Requests()) != 2*q1SamplesPerPass {
			t.Fatalf("request count after pass 1 = %d, want %d", len(srv.Requests()), 2*q1SamplesPerPass)
		}
		ttfbStat, e2eStat := statOf(ttfbs), statOf(e2es)
		t.Logf("fakeendpoint pass %d: TTFB p50=%.1fms p95=%.1fms | E2E p50=%.1fms p95=%.1fms min=%.1f max=%.1f std=%.1f",
			pass+1, ttfbStat.P50Ms, ttfbStat.P95Ms, e2eStat.P50Ms, e2eStat.P95Ms, e2eStat.MinMs, e2eStat.MaxMs, e2eStat.StdMs)
		c.add(fmt.Sprintf("fakeendpoint_ttfb_p50_pass%d", pass+1), ttfbStat)
		c.add(fmt.Sprintf("fakeendpoint_e2e_p95_pass%d", pass+1), e2eStat)

		// v2 structural assertion (T013 replaced the v1 aggregation
		// assertion; supersession of AC-AIC-06): the first delta must land
		// strictly inside the scripted generation window — no
		// full-aggregation first packet. The gap (scripted tail after the
		// first chunk: 66-10=56ms) is additive-noise robust, unlike raw
		// timings under a loaded machine.
		if ttfbStat.P50Ms > float64(scriptedGeneration.Milliseconds())-10 {
			t.Fatalf("pass %d: TTFB p50 %.1fms >= first-chunk bound — aggregation regressed", pass+1, ttfbStat.P50Ms)
		}
		if e2eStat.P50Ms-ttfbStat.P50Ms < 40 {
			t.Fatalf("pass %d: E2E-TTFB gap %.1fms < 40ms — first delta not live", pass+1, e2eStat.P50Ms-ttfbStat.P50Ms)
		}
		if q1ExitGate() {
			// Frozen Q1 gate (spec table, T020 exit measurement; run this
			// test isolated with MALL_AI_Q1_EXIT=1 to keep the judgment on
			// the calibrated unloaded environment).
			const baselineTTFBp50, baselineE2Ep95 = 74.0, 76.0
			if ttfbStat.P50Ms > 50 || ttfbStat.P50Ms > baselineTTFBp50*0.7 {
				t.Fatalf("Q1 gate: TTFB p50 %.1fms violates <=50ms and >=30%% vs baseline %.1fms", ttfbStat.P50Ms, baselineTTFBp50)
			}
			if e2eStat.P95Ms > 80 || e2eStat.P95Ms > baselineE2Ep95*1.05 {
				t.Fatalf("Q1 gate: E2E p95 %.1fms violates <=80ms and <=5%% degradation vs baseline %.1fms", e2eStat.P95Ms, baselineE2Ep95)
			}
		}
	}
	c.Extras["fakeendpoint_script"] = "tool loop: 1 tool-call response + 1 content response, scripted provider generation >= 66ms, live per-chunk replay (v2)"
	writeQ1Evidence(t, c, "fakeendpoint")
}

// TestQ1BaselineDeterminism proves the fake endpoint + current pipeline replay
// identical event sequences across runs (same input two passes identical).
func TestQ1BaselineDeterminism(t *testing.T) {
	srv := fakeendpoint.New("deepseek-chat",
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "call-d1", Type: "function", Name: "search_products", ArgsDelta: `{"query":"kb"}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "A"},
			{Content: "B"},
			{Content: "C"},
			{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 3, CompletionTokens: 3, TotalTokens: 6}},
		}},
	)
	defer srv.Close()
	agent, err := NewAgent(context.Background(), q1AgentConfig(q1Tool(t), contract.ProviderConfig{
		Provider: "deepseek", APIKey: "fake-key", BaseURL: srv.URL() + "/", Model: "deepseek-chat", TimeoutSec: 10,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var first []string
	for run := 0; run < 2; run++ {
		res := runQ1Agent(context.Background(), agent)
		if res.err != nil {
			t.Fatalf("run %d: %v", run, res.err)
		}
		if run == 0 {
			first = res.sequence
			continue
		}
		if strings.Join(first, ";") != strings.Join(res.sequence, ";") {
			t.Fatalf("non-deterministic sequence:\npass1=%v\npass2=%v", first, res.sequence)
		}
	}
}

// TestQ1BaselineStreamBreak verifies the break->error path on the current
// implementation and measures the error-surfacing latency after the connection
// is destroyed server-side.
func TestQ1BaselineStreamBreak(t *testing.T) {
	srv := fakeendpoint.New("deepseek-chat",
		fakeendpoint.Response{Streaming: true, BreakAfter: 2, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "partial-a", Delay: 5 * time.Millisecond},
			{Content: "partial-b", Delay: 5 * time.Millisecond},
			{Content: "never-sent", Delay: 5 * time.Millisecond},
		}},
	)
	defer srv.Close()
	agent, err := NewAgent(context.Background(), q1AgentConfig(q1Tool(t), contract.ProviderConfig{
		Provider: "deepseek", APIKey: "fake-key", BaseURL: srv.URL() + "/", Model: "deepseek-chat", TimeoutSec: 10,
	}))
	if err != nil {
		t.Fatal(err)
	}
	c := newQ1Collector()
	var latencies []time.Duration
	var lastErr string
	for pass := 0; pass < q1Passes; pass++ {
		latencies = nil
		for i := 0; i < q1BreakSamples; i++ {
			t0 := time.Now()
			res := runQ1Agent(context.Background(), agent)
			errAt := time.Now()
			if res.err == nil {
				t.Fatalf("pass %d sample %d: expected mid-stream break error, got clean end (content=%q)", pass, i, res.content.String())
			}
			breakAt := srv.LastBreakAt()
			if breakAt.IsZero() || breakAt.Before(t0) {
				t.Fatalf("pass %d sample %d: server break time not recorded", pass, i)
			}
			lat := errAt.Sub(breakAt)
			if lat < 0 {
				t.Fatalf("pass %d sample %d: error surfaced before server break (%v)", pass, i, lat)
			}
			latencies = append(latencies, lat)
			lastErr = res.err.Error()
		}
		st := statOf(latencies)
		t.Logf("break->error pass %d: p50=%.2fms p95=%.2fms max=%.2fms err=%q", pass+1, st.P50Ms, st.P95Ms, st.MaxMs, lastErr)
		c.add(fmt.Sprintf("break_error_pass%d", pass+1), st)
		if st.P95Ms > 2000 {
			t.Fatalf("pass %d: break->error p95 %.0fms exceeds 2s sanity bound", pass+1, st.P95Ms)
		}
		if q1ExitGate() && st.P95Ms > 5 {
			t.Fatalf("Q1 gate: break->error p95 %.2fms violates <=5ms", st.P95Ms)
		}
	}
	c.Extras["break_error_message_sample"] = lastErr
	c.Extras["break_script"] = "2 content chunks flushed, connection hijack-closed before [DONE]"
	writeQ1Evidence(t, c, "break")
}

// TestQ1BaselineScenarioMock is the cross-check pass through the scenario mock
// (scripted Eino model, no HTTP): pipeline lower bound for TTFB/E2E and the
// scenario-driven break->error latency.
func TestQ1BaselineScenarioMock(t *testing.T) {
	tool := q1Tool(t)
	answer := scenario.Scenario{
		Name: "q1-baseline-content",
		Chunks: []scenario.Chunk{
			{Role: "assistant", Content: "为你找到 2 件键盘：机械键盘 K87、静音键盘 Q1。"},
		},
	}
	agent, err := newAgentWithModel(context.Background(), AgentConfig{
		Name: "q1-scenario", Description: "q1 scenario", Instruction: "be brief",
		MaxIterations: 3, Tools: []contract.Tool{tool},
	}, newToolAwareModel(answer.NewModel()))
	if err != nil {
		t.Fatal(err)
	}
	c := newQ1Collector()
	var ttfbs, e2es []time.Duration
	for pass := 0; pass < q1Passes; pass++ {
		ttfbs, e2es = nil, nil
		for i := 0; i < q1SamplesPerPass; i++ {
			res := runQ1Agent(context.Background(), agent)
			if res.err != nil {
				t.Fatalf("pass %d sample %d: %v", pass, i, res.err)
			}
			ttfbs = append(ttfbs, res.ttfb)
			e2es = append(e2es, res.endToEnd)
		}
		ttfbStat, e2eStat := statOf(ttfbs), statOf(e2es)
		t.Logf("scenariomock pass %d: TTFB p50=%.3fms p95=%.3fms | E2E p50=%.3fms p95=%.3fms",
			pass+1, ttfbStat.P50Ms, ttfbStat.P95Ms, e2eStat.P50Ms, e2eStat.P95Ms)
		c.add(fmt.Sprintf("scenariomock_ttfb_p50_pass%d", pass+1), ttfbStat)
		c.add(fmt.Sprintf("scenariomock_e2e_p95_pass%d", pass+1), e2eStat)
	}

	brk := scenario.Scenario{
		Name:        "q1-baseline-break",
		Chunks:      []scenario.Chunk{{Role: "assistant", Content: "partial"}},
		StreamError: "upstream stream interrupted",
	}
	breakAgent, err := newAgentWithModel(context.Background(), AgentConfig{
		Name: "q1-scenario-break", Description: "q1 scenario break", Instruction: "be brief",
		MaxIterations: 3, Tools: []contract.Tool{tool},
	}, newToolAwareModel(brk.NewModel()))
	if err != nil {
		t.Fatal(err)
	}
	var latencies []time.Duration
	for pass := 0; pass < q1Passes; pass++ {
		latencies = nil
		for i := 0; i < q1BreakSamples; i++ {
			res := runQ1Agent(context.Background(), breakAgent)
			if res.err == nil || !strings.Contains(res.err.Error(), "upstream stream interrupted") {
				t.Fatalf("pass %d sample %d: expected scripted stream error, got %v", pass, i, res.err)
			}
			latencies = append(latencies, res.endToEnd) // pure pipeline: error time from stream start
		}
		st := statOf(latencies)
		t.Logf("scenariomock break pipeline pass %d: p50=%.3fms p95=%.3fms", pass+1, st.P50Ms, st.P95Ms)
		c.add(fmt.Sprintf("scenariomock_break_pass%d", pass+1), st)
	}
	c.Extras["scenariomock_note"] = "no HTTP/latency knobs; lower bound of the in-process pipeline (chunk replay + ADK)"
	writeQ1Evidence(t, c, "scenario-mock")
}

// q1Responses returns the SAME scripted provider exchange the frozen Q1 test
// uses (tool loop + content stream), so the guardrail latency comparison is
// same-口径 (SPEC-0044 T014 / SC-003).
func q1Responses() []fakeendpoint.Response {
	return []fakeendpoint.Response{
		{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "call-g1", Type: "function", Name: "search_products", ArgsDelta: `{"query":`}},
			{ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ArgsDelta: `"键盘"}`}},
			{Finish: "tool_calls"},
		}},
		{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "为你", Delay: 10 * time.Millisecond},
			{Content: "找到 2 件", Delay: 8 * time.Millisecond},
			{Content: "键盘：", Delay: 8 * time.Millisecond},
			{Content: "机械键盘 K87", Delay: 8 * time.Millisecond},
			{Content: "（¥299.00）", Delay: 8 * time.Millisecond},
			{Content: "、静音键盘 Q1", Delay: 8 * time.Millisecond},
			{Content: "（¥199.00）。", Delay: 8 * time.Millisecond},
			{Content: "需要按价格再筛选吗？", Delay: 8 * time.Millisecond},
			{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 12, CompletionTokens: 42, TotalTokens: 54}},
		}},
	}
}

func measureQ1Variant(t *testing.T, agent contract.Agent, wantContent, label string, c *q1Collector) q1Stat {
	t.Helper()
	var lastE2E q1Stat
	for pass := 0; pass < q1Passes; pass++ {
		var ttfbs, e2es []time.Duration
		for i := 0; i < q1SamplesPerPass; i++ {
			res := runQ1Agent(context.Background(), agent)
			if res.err != nil {
				t.Fatalf("%s pass %d sample %d: %v", label, pass, i, res.err)
			}
			if got := res.content.String(); got != wantContent {
				t.Fatalf("%s pass %d content = %q, want %q", label, pass, got, wantContent)
			}
			ttfbs = append(ttfbs, res.ttfb)
			e2es = append(e2es, res.endToEnd)
		}
		ttfbStat, e2eStat := statOf(ttfbs), statOf(e2es)
		t.Logf("%s pass %d: TTFB p50=%.1fms p95=%.1fms | E2E p50=%.1fms p95=%.1fms max=%.1fms",
			label, pass+1, ttfbStat.P50Ms, ttfbStat.P95Ms, e2eStat.P50Ms, e2eStat.P95Ms, e2eStat.MaxMs)
		c.add(label+"_ttfb_p50_pass"+fmt.Sprint(pass+1), ttfbStat)
		c.add(label+"_e2e_p95_pass"+fmt.Sprint(pass+1), e2eStat)
		lastE2E = e2eStat
	}
	return lastE2E
}

// TestQ1GuardrailLatency (SPEC-0044 T014, SC-003, Q6=a): A/B on the IDENTICAL
// scripted exchange — legacy path (guardrails off) vs guardrail Handlers
// chain (on). The numeric judgment (guardrail-on E2E p95 within +10% of the
// FROZEN stage-2 Q1 baseline) is isolated like the stage-2 gate: run
//
//	MALL_AI_GUARD_LATENCY=1 go test -count=1 -run TestQ1GuardrailLatency ./internal/ai/runtime/
//
// on the unloaded machine; ordinary suite runs only measure and log.
func TestQ1GuardrailLatency(t *testing.T) {
	const baselineE2Ep95, baselineTTFBp50 = 76.0, 74.0 // stage-2 Q1 exit record
	wantContent := "为你找到 2 件键盘：机械键盘 K87（¥299.00）、静音键盘 Q1（¥199.00）。需要按价格再筛选吗？"
	srvOff := fakeendpoint.New("deepseek-chat", q1Responses()...)
	defer srvOff.Close()
	srvOn := fakeendpoint.New("deepseek-chat", q1Responses()...)
	defer srvOn.Close()
	prov := func(url string) contract.ProviderConfig {
		return contract.ProviderConfig{Provider: "deepseek", APIKey: "fake-key", BaseURL: url + "/",
			Model: "deepseek-chat", MaxTokens: 256, TimeoutSec: 10}
	}
	agentOff, err := NewAgent(context.Background(), q1AgentConfig(q1Tool(t), prov(srvOff.URL())))
	if err != nil {
		t.Fatal(err)
	}
	cfgOn := q1AgentConfig(q1Tool(t), prov(srvOn.URL()))
	cfgOn.Guardrails = contract.GuardrailConfig{Enabled: true, AuditSampleRate: 1}
	agentOn, err := NewAgent(context.Background(), cfgOn)
	if err != nil {
		t.Fatal(err)
	}
	c := newQ1Collector()
	off := measureQ1Variant(t, agentOff, wantContent, "off", c)
	on := measureQ1Variant(t, agentOn, wantContent, "on", c)
	c.Extras["stage2_frozen_baseline_e2e_p95_ms"] = baselineE2Ep95
	c.Extras["stage2_frozen_baseline_ttfb_p50_ms"] = baselineTTFBp50
	c.Extras["same_run_ratio_on_over_off_e2e_p95"] = on.P95Ms / off.P95Ms
	c.Extras["script"] = "identical to frozen Q1 script (q1Responses)"
	c.Extras["note_tail_window"] = "guardrail-on TTFB rises to ~=E2E for SHORT streams because the 48-rune hold-back window flushes at EOF by design (Q2=a); the SC-003 gate is end-to-end p95, which is unaffected. Long streams emit after 48 held runes."
	if os.Getenv("MALL_AI_GUARD_LATENCY") != "" {
		if on.P95Ms > baselineE2Ep95*1.10 {
			t.Fatalf("GUARD LATENCY GATE: on-path E2E p95 %.1fms exceeds stage-2 baseline %.1fms +10%%", on.P95Ms, baselineE2Ep95)
		}
	}
	writeQ1Evidence(t, c, "guard-latency")
}
