package contract

// Event is an internal neutral event shape. Stage 1 keeps the existing external
// SSE/gRPC event fields and semantics unchanged; this type is the runtime-side
// vocabulary only.
type Event struct {
	Type            string
	Delta           string
	Tool            string
	Error           string
	DraftJSON       string
	AttributionJSON string
	TurnID          string
	ActionID        string
	ActionType      string
}
