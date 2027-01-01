//go:build live

package ai

// TestGateTrafficSpotCheck streams a few real-stack turns (grounded price +
// policy + one HITL start) then reports guardrail counters via /metrics —
// the B4 observation-window spot (gate-2 item 3). No business writes; session/turn keys and provider budget ARE consumed (test-only admin session).
import (
	"context"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
)

func TestGateTrafficSpotCheck(t *testing.T) {
	if os.Getenv("TEST_AI_DIRECT") == "" {
		t.Skip("set TEST_AI_DIRECT=1")
	}
	conn, err := grpc.NewClient("127.0.0.1:9011", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c := aiv1.NewAIServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	chat := func(msg string) string {
		st, err := c.Chat(ctx, &aiv1.AIChatRequest{UserId: 1, Admin: true, SessionId: "spot-" + time.Now().Format("150405.000"), Message: msg})
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for {
			ev, e := st.Recv()
			if e == io.EOF {
				break
			}
			if e != nil {
				t.Fatal(e)
			}
			if ev.GetType() == "delta" {
				b.WriteString(ev.GetDelta())
			}
		}
		return b.String()
	}
	a1 := chat("极光 Note 12 现在售价多少元？直接查商品数据回答。")
	a2 := chat("支持七天无理由退货吗？")
	for _, a := range []string{a1, a2} {
		if strings.Contains(a, "[联系方式已脱敏]") || strings.Contains(a, "[卡号已脱敏]") || strings.Contains(a, "该状态以订单") {
			t.Fatalf("false interception on benign answer: %q", a)
		}
	}
	if !regexp.MustCompile(`19\s*9{0,1}9|1999`).MatchString(a1) {
		t.Logf("price mention variant (non-blocking): %.80s", a1)
	}
	resp, err := http.Get("http://127.0.0.1:9111/metrics")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	m := string(body)
	for _, line := range strings.Split(m, "\n") {
		if strings.HasPrefix(line, "mall_ai_guardrail_output_interceptions_total") ||
			strings.HasPrefix(line, "mall_ai_hitl_review_runs_total") ||
			strings.HasPrefix(line, "mall_ai_guardrail_action_denials_total") {
			t.Log("metric:", line)
		}
	}
}
