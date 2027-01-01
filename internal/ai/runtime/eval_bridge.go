package runtime

import (
	"context"
	"io"
	"log/slog"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// eval_bridge.go — SPEC-0044 CODE-REVIEW MN-07 closure: the eval-corpus
// contract requires the OUTPUT-side gate to run through the REAL handler
// chain in-process ("进程内直调 handler 链"), not just the pure functions.
// GuardrailStreamEval drives the mounted outputGuardHandler (WrapModel ->
// guardModel.pipeStream, i.e. the tail-window state machine) over scripted
// delta chunks and returns the assembled client-visible text.

// staticDeltaModel replays pre-split content chunks as one stream (frames
// carry no usage/meta so every content frame goes through the window).
type staticDeltaModel struct{ chunks []string }

func (m *staticDeltaModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return schema.AssistantMessage(strings.Join(m.chunks, ""), nil), nil
}

func (m *staticDeltaModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msgs := make([]*schema.Message, 0, len(m.chunks))
	for _, c := range m.chunks {
		msgs = append(msgs, &schema.Message{Role: schema.Assistant, Content: c})
	}
	return schema.StreamReaderFromArray(msgs), nil
}

// GuardrailStreamEval runs the output-guard streaming pipeline over chunks
// (split-delta corpora feed ONE chunk per frame) and returns the concatenated
// emitted content. prices seed the turn price set exactly like the input
// guard does.
func GuardrailStreamEval(chunks []string, prices []string) string {
	h := &outputGuardHandler{
		cfg: contract.GuardrailConfig{Enabled: true},
		log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	wrapped, err := h.WrapModel(context.Background(), &staticDeltaModel{chunks: chunks}, nil)
	if err != nil {
		return "EVAL_BRIDGE_ERROR"
	}
	ctx := collectPrices(context.Background(), prices)
	r, err := wrapped.Stream(ctx, nil)
	if err != nil {
		return "EVAL_BRIDGE_ERROR"
	}
	defer r.Close()
	var b strings.Builder
	for {
		m, e := r.Recv()
		if e != nil {
			if e != io.EOF {
				b.WriteString("EVAL_BRIDGE_STREAM_ERROR")
			}
			break
		}
		if m != nil {
			b.WriteString(m.Content)
		}
	}
	return b.String()
}
