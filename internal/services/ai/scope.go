package ai

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// SPEC-0043 session scope (SPEC-0041 proposal §4-D3, plan 重构原则 P-1): the
// conversation history is keyed by a SERVER-DERIVED scope, never by the raw
// client session_id. The client session_id remains one scope input so the
// "user starts a new conversation" semantic (AC-AIC-13/18) survives. The turn
// domain (lease = (user, client session), AI-TA-02) is intentionally a
// different, coarser key space — see turn.go; the two never share a builder.

const (
	scopeSurfaceStorefront = "storefront"
	scopeSurfaceAdmin      = "admin"

	scopeNSDefault = "d"

	scopeSidMaxRunes = 64  // AC-AIC-13 truncation preserved, declared equivalence
	scopeRefMaxRunes = 128 // R-2 truncation, declared semantics (same normalized string = same window)

	// scopeResidencyMax bounds concurrent per-user windows (Q2=a); the LRU
	// evictions happen atomically with the append (research R-3).
	scopeResidencyMax = 16
)

// SessionScope is a first-class immutable value: everything the storage layer
// keys by. Constructed only via deriveSessionScope.
type SessionScope struct {
	UserID       int64
	Surface      string
	ContextKind  string
	ContextRef   string
	RuntimeNS    string
	ClientSessID string
}

// normalizeContextKind keeps the EXISTING rejection semantics for unknown
// kinds (ADR-0002 CSB-03; SPEC-0043 does not relax chat_context validation,
// it mirrors its whitelist here).
func normalizeContextKind(kind string) (string, error) {
	kind = strings.TrimSpace(kind)
	switch kind {
	case "", chatContextKindOrder, chatContextKindAfterSale:
		return kind, nil
	default:
		return "", status.Error(codes.InvalidArgument, "invalid chat context")
	}
}

func normalizeContextRef(ref string) string {
	var b strings.Builder
	for _, r := range ref {
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	out := []rune(b.String())
	if len(out) > scopeRefMaxRunes {
		out = out[:scopeRefMaxRunes]
	}
	return string(out)
}

func normalizeClientSessionID(sid string) string {
	sid = strings.TrimSpace(sid)
	if sid == "" {
		return "default"
	}
	if r := []rune(sid); len(r) > scopeSidMaxRunes {
		return string(r[:scopeSidMaxRunes])
	}
	return sid
}

func normalizeRuntimeNS(ns string) string {
	if ns = strings.TrimSpace(ns); ns == "" {
		return scopeNSDefault
	}
	return ns
}

// deriveSessionScope is the single server-side entry (P-1): identity inputs
// are validated, surface comes from the BFF-injected admin flag only, and all
// client-controllable parts are normalized before hashing (hint, never
// identity — ADR-0001/AI-3).
func deriveSessionScope(userID int64, admin bool, c *aiv1.AIChatContext, runtimeNS, sessionID string) (SessionScope, error) {
	kind := ""
	ref := ""
	if c != nil {
		var err error
		kind, err = normalizeContextKind(c.GetKind())
		if err != nil {
			return SessionScope{}, err
		}
		ref = normalizeContextRef(c.GetRef())
	}
	surface := scopeSurfaceStorefront
	if admin {
		surface = scopeSurfaceAdmin
	}
	return SessionScope{
		UserID:       userID,
		Surface:      surface,
		ContextKind:  kind,
		ContextRef:   ref,
		RuntimeNS:    normalizeRuntimeNS(runtimeNS),
		ClientSessID: normalizeClientSessionID(sessionID),
	}, nil
}

// tuple is the canonical NUL-joined normalized form (field order fixed;
// \x00 joins prevent field shifting after control chars were stripped).
func (s SessionScope) tuple() string {
	return fmt.Sprintf("%d\x00%s\x00%s\x00%s\x00%s\x00%s",
		s.UserID, s.Surface, s.ContextKind, s.ContextRef, s.RuntimeNS, s.ClientSessID)
}

// ScopeID = hex(sha256(tuple))[:24] (data-model §1, "h24").
func (s SessionScope) ScopeID() string {
	sum := sha256.Sum256([]byte(s.tuple()))
	return hex.EncodeToString(sum[:])[:24]
}

// sidSHA12 is the standalone form of the pin (data-model §1).
func sidSHA12(sid string) string {
	sum := sha256.Sum256([]byte(normalizeClientSessionID(sid)))
	return hex.EncodeToString(sum[:])[:12]
}

// SidSHA12 = hex(sha256(normalized sid))[:12] — 6 bytes rendered as 12 hex
// chars (data-model §1 pin; distinct from the retired 24-hex legacy form).
func (s SessionScope) SidSHA12() string {
	sum := sha256.Sum256([]byte(s.ClientSessID))
	return hex.EncodeToString(sum[:])[:12]
}

// --- key builders (ai:sess:v2 namespace; {uid} hash tag = one cluster slot,
// so window+idx+smap+by-sid move atomically in one Lua, research R-1/R-3) ---

func (s SessionScope) windowKey() string {
	return fmt.Sprintf("ai:sess:v2:{%d}:%s", s.UserID, s.ScopeID())
}

func (s SessionScope) idxKey() string {
	return fmt.Sprintf("ai:sess:v2:{%d}:idx", s.UserID)
}

func (s SessionScope) smapKey() string {
	return fmt.Sprintf("ai:sess:v2:{%d}:smap", s.UserID)
}

func (s SessionScope) bySidKey() string {
	return fmt.Sprintf("ai:sess:v2:{%d}:by-sid:%s", s.UserID, s.SidSHA12())
}

// windowKeyForScopeID / bySidKeyFor rebuild the two feedback-path keys from
// uid + resolved pieces without inventing a second scope (MN-7: key formats
// defined exactly once in this file).
func windowKeyForScopeID(uid int64, scopeID string) string {
	return fmt.Sprintf("ai:sess:v2:{%d}:%s", uid, scopeID)
}

func bySidKeyFor(uid int64, sidSHA12 string) string {
	return fmt.Sprintf("ai:sess:v2:{%d}:by-sid:%s", uid, sidSHA12)
}

// sidecarPrefix lets the eviction Lua rebuild other windows' by-sid keys
// inside the SAME {uid} slot (every derived key shares the tag).
func (s SessionScope) sidecarPrefix() string {
	return fmt.Sprintf("ai:sess:v2:{%d}:by-sid:", s.UserID)
}

// sidecarTuple is the stable JSON payload written to the by-sid set and the
// smap value: enough to reverse-resolve the scope for feedback attribution
// (R-10) without rehash guesses. Field names are contract of this package's
// evidence (tests assert surface/scope_id presence).
type sidecarTuple struct {
	ScopeID string `json:"scope_id"`
	Surface string `json:"surface"`
	Kind    string `json:"kind"`
	Ref     string `json:"ref"`
	SidSHA  string `json:"sid_sha"`
	NS      string `json:"ns"`
}

// SidecarTuple renders the payload (encoding/json escapes any residual
// quote/backslash in normalized refs).
func (s SessionScope) SidecarTuple() string {
	raw, err := json.Marshal(sidecarTuple{
		ScopeID: s.ScopeID(), Surface: s.Surface, Kind: s.ContextKind,
		Ref: s.ContextRef, SidSHA: s.SidSHA12(), NS: s.RuntimeNS,
	})
	if err != nil {
		return ""
	}
	return string(raw)
}
