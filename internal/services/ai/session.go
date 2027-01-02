package ai

import (
	"context"
	"strings"
	"time"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/redis/go-redis/v9"
)

// sessionStore keeps a bounded conversation window per SERVER SCOPE
// (SPEC-0043; the legacy (user, sessionID) form is retired — P-1/P-2: no
// wrapper, no dual read). Append additionally maintains the three same-slot
// index structures atomically (research R-3):
//
//	idx  zset   windowKey -> last-used unix seconds (LRU order, cap 16)
//	smap hash   windowKey -> "sidSHA\x1FsidecarTuple" (co-fate locator)
//	by-sid set  sidSHA    -> sidecarTuple members (feedback reverse index)
type sessionStore interface {
	Load(ctx context.Context, scope SessionScope) ([]*contract.Message, error)
	Append(ctx context.Context, scope SessionScope, msgs ...*contract.Message) error
}

const (
	sessionTTL   = 30 * time.Minute
	scopeIdxTTL  = 31 * time.Minute
	scopeMaxMsgs = 20

	// entrySep separates role from content inside a window entry (same
	// physical encoding the legacy store used; the KEY namespace changed).
	entrySep = "\x00"
	// sidSHAChars is the fixed hex length of SidSHA12() (data-model §1 pin);
	// the eviction Lua slices smap values by this constant — no delimiter.
	sidSHAChars = 12
)

// scopeAppendScript: RPUSH values + LTRIM cap + window TTL; ZADD touch; HSET
// smap; SADD by-sid; idx/smap/by-sid TTLs; then evict least-recently-used
// windows beyond scopeResidencyMax, removing their window key, smap entry and
// by-sid member in the SAME script (atomic co-fate, MJ-3).
//
// KEYS: window, idx, smap, bysid  (all share the {uid} hash tag)
// ARGV: 1 now(unix µs) | 2 n | 3..2+n values | 3+n windowTTL(ms) |
//
//	4+n idxTTL(ms) | 5+n cap(20) | 6+n residency(16) | 7+n sidsha+tuple |
//	8+n bysidPrefix | 9+n tuple
var scopeAppendScript = redis.NewScript(`
local now = tonumber(ARGV[1])
local n = tonumber(ARGV[2])
-- Total recency order: clock ties (identical µs readings on fast runners)
-- would ZSET-fall back to lexicographic member order and evict the wrong
-- window (CI run 53285873546, TestScopeLRUBound). Bump past the current idx
-- max so every touch strictly increases the score; scripts are atomic.
local top = redis.call('ZRANGE', KEYS[2], -1, -1, 'WITHSCORES')
if #top == 2 and now <= tonumber(top[2]) then
  now = tonumber(top[2]) + 1
end
local base = 2 + n
for i = 3, base do
  redis.call('RPUSH', KEYS[1], ARGV[i])
end
redis.call('LTRIM', KEYS[1], -tonumber(ARGV[base + 3]), -1)
redis.call('PEXPIRE', KEYS[1], tonumber(ARGV[base + 1]))
redis.call('ZADD', KEYS[2], now, KEYS[1])
redis.call('HSET', KEYS[3], KEYS[1], ARGV[base + 5])
redis.call('SADD', KEYS[4], ARGV[base + 7])
redis.call('PEXPIRE', KEYS[2], tonumber(ARGV[base + 2]))
redis.call('PEXPIRE', KEYS[3], tonumber(ARGV[base + 2]))
redis.call('PEXPIRE', KEYS[4], tonumber(ARGV[base + 2]))
local keep = tonumber(ARGV[base + 4])
-- self-healing residency purge (CODE-REVIEW MJ-2): drop ghost index members
-- (windows vanished via TTL/explicit DEL) FIRST so the count bounds only live
-- windows; a historical ghost can no longer push a live window out early.
local ghosts = redis.call('ZRANGE', KEYS[2], 0, -1)
for _, w in ipairs(ghosts) do
  if redis.call('EXISTS', w) == 0 then
    redis.call('ZREM', KEYS[2], w)
  end
end
local over = redis.call('ZCARD', KEYS[2]) - keep
if over > 0 then
  local victims = redis.call('ZRANGE', KEYS[2], 0, over - 1)
  for _, w in ipairs(victims) do
    local meta = redis.call('HGET', KEYS[3], w)
    if meta then
      local sidsha = string.sub(meta, 1, 12)
      local tuple = string.sub(meta, 13)
      redis.call('SREM', ARGV[base + 6] .. sidsha, tuple)
      redis.call('HDEL', KEYS[3], w)
    end
    redis.call('DEL', w)
    redis.call('ZREM', KEYS[2], w)
  end
end
return 1
`)

// scopeTouchScript: LRU touch on read for an EXISTING window only (EXISTS
// inside the script closes the old non-atomic EXISTS+ZADD drift). Same
// monotonic bump as scopeAppendScript so a read touch never ties with, or
// ranks below, the write it follows.
var scopeTouchScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 1 then
  local now = tonumber(ARGV[1])
  local top = redis.call('ZRANGE', KEYS[2], -1, -1, 'WITHSCORES')
  if #top == 2 and now <= tonumber(top[2]) then
    now = tonumber(top[2]) + 1
  end
  redis.call('ZADD', KEYS[2], now, KEYS[1])
end
`)

type redisSessionStore struct {
	client redis.UniversalClient
}

func newSessionStore(client redis.UniversalClient) sessionStore {
	if client == nil {
		return memorySessionStore{}
	}
	return &redisSessionStore{client: client}
}

func (s *redisSessionStore) Load(ctx context.Context, scope SessionScope) ([]*contract.Message, error) {
	raw, err := s.client.LRange(ctx, scope.windowKey(), 0, int64(scopeMaxMsgs-1)).Result()
	if err != nil {
		return nil, err
	}
	// LRU touch on read (R-3) ONLY for existing windows (CODE-REVIEW MJ-2):
	// ghost members (Load on absent window) would poison residency counting
	// and refresh stale ranks — EXISTS now lives inside the script. Scores
	// bump monotonically (total order, see scopeTouchScript). Failures never
	// affect the answer path (AI-1).
	_ = scopeTouchScript.Run(ctx, s.client, []string{scope.windowKey(), scope.idxKey()}, time.Now().UnixMicro()).Err()
	msgs := make([]*contract.Message, 0, len(raw))
	for _, item := range raw {
		role, content, ok := cutScopeEntry(item)
		if !ok {
			continue
		}
		msgs = append(msgs, &contract.Message{Role: contract.Role(role), Content: content})
	}
	return msgs, nil
}

func (s *redisSessionStore) Append(ctx context.Context, scope SessionScope, msgs ...*contract.Message) error {
	values := make([]string, 0, len(msgs))
	for _, m := range msgs {
		if m == nil {
			continue
		}
		values = append(values, string(m.Role)+entrySep+m.Content)
	}
	if len(values) == 0 {
		return nil
	}
	tuple := scope.SidecarTuple()
	argv := make([]any, 0, len(values)+9)
	// LRU scores use MICROSECOND clock precision PLUS a script-side monotonic
	// bump (score=max(now, idxTop+1)): ties of any clock granularity would
	// ZSET-fall back to member lexicographic order and evict the wrong window
	// (CI run 53285873546). µs alone is not enough — fast runners land
	// multiple writes in the same µs; the bump gives the total order.
	argv = append(argv, time.Now().UnixMicro(), len(values))
	for _, v := range values {
		argv = append(argv, v)
	}
	argv = append(argv,
		sessionTTL.Milliseconds(),
		scopeIdxTTL.Milliseconds(),
		scopeMaxMsgs,
		scopeResidencyMax,
		scope.SidSHA12()+tuple,
		scope.sidecarPrefix(),
		tuple,
	)
	keys := []string{scope.windowKey(), scope.idxKey(), scope.smapKey(), scope.bySidKey()}
	_, err := scopeAppendScript.Run(ctx, s.client, keys, argv...).Result()
	return err
}

func cutScopeEntry(item string) (role, content string, ok bool) {
	return strings.Cut(item, entrySep)
}

// memorySessionStore is the nil-Redis fallback for tests/dev. It keeps the
// same bounded-window semantics without persistence (no LRU index needed —
// nothing is shared across processes).
type memorySessionStore struct{}

func (memorySessionStore) Load(context.Context, SessionScope) ([]*contract.Message, error) {
	return nil, nil
}
func (memorySessionStore) Append(context.Context, SessionScope, ...*contract.Message) error {
	return nil
}
