package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

// AC-72/O18 (T5b): the refund-review gauges are registered with the fixed
// names the alert/report layer consumes.
func TestRefundReviewAndAC27AMetricsRegistered(t *testing.T) {
	want := map[string]bool{
		"mall_refund_review_backlog":                        false,
		"mall_refund_review_oldest_seconds":                 false,
		"mall_order_ac27a_consumed_without_valid_pre_total": false,
		"mall_order_ac27a_late_shipment_reopened_total":     false,
	}
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range families {
		if _, ok := want[family.GetName()]; ok {
			want[family.GetName()] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Fatalf("gauge %s is not registered", name)
		}
	}
}

// TestAgentCounterDefinitions (SPEC-0047 MN-3): names, label sets, and the
// single init-site registration for the agent routing counters.
func TestAgentCounterDefinitions(t *testing.T) {
	reg := prometheus.NewRegistry()
	if err := reg.Register(AgentMisroute); err != nil {
		t.Fatalf("AgentMisroute not registrable: %v", err)
	}
	if err := reg.Register(AgentPreroute); err != nil {
		t.Fatalf("AgentPreroute not registrable: %v", err)
	}
	AgentMisroute.Reset()
	AgentMisroute.WithLabelValues("product", "order_aftersales").Inc()
	AgentPreroute.Reset()
	AgentPreroute.WithLabelValues("hit").Inc()
	AgentPreroute.WithLabelValues("lowconf").Inc()
	AgentPreroute.WithLabelValues("rescued").Inc()
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range mfs {
		switch mf.GetName() {
		case "mall_ai_agent_misroute_total":
			if len(mf.GetMetric()[0].GetLabel()) != 2 {
				t.Fatalf("misroute label set drifted: %v", mf.GetMetric()[0].GetLabel())
			}
		case "mall_ai_agent_preroute_total":
			if len(mf.GetMetric()[0].GetLabel()) != 1 {
				t.Fatalf("preroute label set must be exactly {outcome}: %v", mf.GetMetric()[0].GetLabel())
			}
			if mf.GetMetric()[0].GetLabel()[0].GetName() != "outcome" {
				t.Fatalf("preroute label name: %v", mf.GetMetric()[0].GetLabel())
			}
		}
	}
}

func TestRAGRecycledDefinition(t *testing.T) {
	reg := prometheus.NewRegistry()
	if err := reg.Register(RAGRecycled); err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{"deleted", "skipped", "failed"} {
		RAGRecycled.WithLabelValues(r).Inc()
	}
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range mfs {
		if mf.GetName() != "mall_ai_rag_recycled_total" {
			continue
		}
		if len(mf.GetMetric()) != 3 {
			t.Fatalf("series = %d, want 3", len(mf.GetMetric()))
		}
		for _, m := range mf.GetMetric() {
			if len(m.GetLabel()) != 1 || m.GetLabel()[0].GetName() != "result" {
				t.Fatalf("label set drifted: %v", m.GetLabel())
			}
		}
	}
}
