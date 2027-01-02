package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lWoHvYe/mall-ai/internal/platform/metrics"
	"github.com/redis/go-redis/v9"
)

// rag_recycle.go — SPEC-0048 §9#3 closure (Q2: zero retention after publish;
// the ONLY grace is in-flight read protection anchored to RETIREMENT time —
// delta-review B2). Executor: build Job path exclusively (B1, 0008 §5 single
// writer). Never touches the six guard sets: pointer target, alias target,
// registry members, retired-inside-grace, unparseable names, in-progress.

type RecycleStats struct {
	Deleted int
	Skipped int
	Failed  int
}

// ragRecycleGrace centralizes the formula (docs/configuration.md RAG 回收参数
// row is the single source): max(2×RAG_ALIAS_REFRESH, 10m).
func ragRecycleGrace(aliasRefresh time.Duration) time.Duration {
	g := 2 * aliasRefresh
	if g < 10*time.Minute {
		g = 10 * time.Minute
	}
	return g
}

var ragVersionName = regexp.MustCompile(`^([a-zA-Z0-9_:.\-]+)_v(\d{12,})$`)

// RecycleRetiredVersions sweeps retired/orphan versioned indexes of one base.
func RecycleRetiredVersions(ctx context.Context, client redis.UniversalClient, base string, now time.Time, grace time.Duration) (RecycleStats, error) {
	var st RecycleStats
	if grace <= 0 {
		grace = 10 * time.Minute
	}
	guard := map[string]bool{}

	// 1/2) pointer + alias targets
	if current, ok := readCurrentVersion(ctx, client, base); ok {
		guard[current.Index] = true
		if v := strings.TrimSuffix(current.Prefix, ":"); v != "" {
			guard[v] = true
		}
	}
	if info, err := client.Do(ctx, "FT.INFO", base+"_current").Slice(); err == nil {
		for i := 0; i+1 < len(info); i += 2 {
			if fmt.Sprint(info[i]) == "index_name" {
				if name := fmt.Sprint(info[i+1]); name != "" {
					guard[name] = true
				}
			}
		}
	}

	// 3) registry members (active dual-write targets are NEVER recycled here)
	var registered []string
	if members, err := client.SMembers(ctx, "ai:rag:versions").Result(); err == nil {
		for _, raw := range members {
			var v ragVersion
			if json.Unmarshal([]byte(raw), &v) == nil && strings.HasPrefix(v.Index, base) {
				guard[v.Index] = true
				registered = append(registered, raw)
			}
		}
	}

	// 4) retired entries: candidates when retired beyond grace
	type retiredEntry struct {
		name  string
		score float64
	}
	var entries []retiredEntry
	if zs, err := client.ZRangeWithScores(ctx, ragRetiredKey(base), 0, -1).Result(); err == nil {
		for _, z := range zs {
			entries = append(entries, retiredEntry{name: fmt.Sprint(z.Member), score: z.Score})
		}
	}
	candidates := map[string]bool{}
	retiredNamed := map[string]bool{}
	retired := make([]string, 0, len(entries))
	for _, e := range entries {
		retiredNamed[e.name] = true
		retired = append(retired, e.name)
		if !strings.HasPrefix(e.name, base) {
			continue
		}
		if now.Sub(time.Unix(int64(e.score), 0)) >= grace {
			candidates[e.name] = true
		}
	}

	// 5/6) orphans from FT._LIST: only names that (a) parse to a timestamp,
	// (b) were created beyond grace, (c) lack any guard; unparseable => skipped.
	names, err := client.Do(ctx, "FT._LIST").StringSlice()
	if err != nil {
		// FT._LIST unsupported: recycle degrades to retired-set-only sweep.
		names = nil
	}
	for _, name := range names {
		if !strings.HasPrefix(name, base) || guard[name] || candidates[name] {
			continue
		}
		if retiredNamed[name] {
			// a retirement record exists => retirement-time anchor owns this
			// name (inside grace above); never re-admit it via the orphan/
			// creation-time channel (delta-review B2 semantics)
			continue
		}
		m := ragVersionName.FindStringSubmatch(name)
		if m == nil {
			continue // never a deletion candidate without a parseable stamp
		}
		if ts, err := strconv.ParseInt(m[2], 10, 64); err == nil {
			created := time.Unix(0, ts)
			if now.Sub(created) >= grace {
				candidates[name] = true
			}
		}
	}

	for name := range candidates {
		if guard[name] {
			continue
		}
		if err := recycleVersion(ctx, client, base, name, registered); err != nil {
			st.Failed++
			metrics.RAGRecycled.WithLabelValues("failed").Inc()
			continue
		}
		st.Deleted++
		metrics.RAGRecycled.WithLabelValues("deleted").Inc()
	}
	// Skipped: retired-but-in-grace entries we consciously kept.
	for _, name := range retired {
		if guard[name] || candidates[name] {
			continue
		}
		if strings.HasPrefix(name, base) {
			st.Skipped++
			metrics.RAGRecycled.WithLabelValues("skipped").Inc()
		}
	}
	if unparseable := countUnparseable(base, names); unparseable > 0 {
		st.Skipped += unparseable
		metrics.RAGRecycled.WithLabelValues("skipped").Add(float64(unparseable))
	}
	return st, nil
}

func countUnparseable(base string, names []string) int {
	n := 0
	for _, name := range names {
		if strings.HasPrefix(name, base) && !ragVersionName.MatchString(name) && name != base+"_current" {
			n++
		}
	}
	return n
}

func recycleVersion(ctx context.Context, client redis.UniversalClient, base, name string, registered []string) error {
	if err := client.Do(ctx, "FT.DROPINDEX", name).Err(); err != nil {
		return err
	}
	// FT.DROPINDEX does not delete ON-HASH documents: purge the version keys.
	iter := client.Scan(ctx, 0, name+":*", 200).Iterator()
	batch := make([]string, 0, 100)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		err := client.Del(ctx, batch...).Err()
		batch = batch[:0]
		return err
	}
	for iter.Next(ctx) {
		batch = append(batch, iter.Val())
		if len(batch) >= 100 {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	if err := iter.Err(); err != nil {
		return err
	}
	if err := flush(); err != nil {
		return err
	}
	for _, raw := range registered {
		if strings.Contains(raw, fmt.Sprintf("%q", name)) {
			_ = client.SRem(ctx, "ai:rag:versions", raw).Err()
		}
	}
	_ = client.ZRem(ctx, ragRetiredKey(base), name).Err()
	return nil
}

// markRetired records the retirement instant for grace-anchored recycling.
// Called from the build Job right after a newer version takes the pointer.
func markRetired(ctx context.Context, client redis.UniversalClient, base, index string, at time.Time) error {
	if index == "" {
		return nil
	}
	return client.ZAdd(ctx, ragRetiredKey(base), redis.Z{Score: float64(at.Unix()), Member: index}).Err()
}
