#!/usr/bin/env python3
"""SPEC-0046 MJ-2: usage-event-level token amplification per frozen
eval-freeze §2/§3 — SAME-CASE pairing of per-turn prompt_tokens medians.

Usage:
  split_amplify.py OFF.txt ON.txt
Input: two `go run ./cmd/ai-eval` captures containing lines like
  "<case-id>          2/2  avg=  123ms prompt_med=3900"
and "usage-gate: n=.. med=.. p95=.. max=.. over6500=..".
Method:
  ratio_i   = ON[prompt_med(case_i)] / OFF[prompt_med(case_i)]
  ampl_med  = median(ratio_i)   -> gate <= 1.5x
  ampl_p95  = p95(ratio_i)      -> gate <= 2.5x  (frozen 2 dual-gate, HARD)
  ON med absolute               -> frozen §3 gate <= 6500
Exit 0 iff ALL frozen gates pass (med, p95, absolute); prints the table
for EVAL-GATE.md.
"""
import re
import statistics
import sys

LINE = re.compile(r"^(\S+)\s+\d+/\d+\s+avg=\s*\d+ms\s+prompt_med=(\d+)")
GATE = re.compile(r"^usage-gate: n=(\d+) med=(\d+) p95=(\d+) max=(\d+) over6500=(\d+)")


def parse(path):
    per, gate = {}, None
    for raw in open(path, encoding="utf-8"):
        m = LINE.match(raw.strip())
        if m:
            per.setdefault(m.group(1), []).append(int(m.group(2)))
        g = GATE.match(raw.strip())
        if g:
            gate = tuple(int(x) for x in g.groups())
    return {k: statistics.median(v) for k, v in per.items()}, gate


def pct(vals, p):
    vals = sorted(vals)
    idx = max(0, min(len(vals) - 1, int(len(vals) * p + 0.999999) - 1))
    return vals[idx]


def main():
    if len(sys.argv) != 3:
        print(__doc__)
        return 2
    off, off_gate = parse(sys.argv[1])
    on, on_gate = parse(sys.argv[2])
    common = sorted(set(off) & set(on))
    if not common:
        print("no paired cases (prompt_med missing?)")
        return 2
    ratios = [on[k] / off[k] for k in common if off[k] > 0]
    med = statistics.median(ratios)
    p95 = pct(ratios, 0.95)
    print(f"paired cases: {len(common)}/{len(off)}off/{len(on)}on")
    print(f"amplification med={med:.2f}x p95={p95:.2f}x  (frozen 2 gate: med<=1.5x AND p95<=2.5x)")
    ratio_ok = med <= 1.5 and p95 <= 2.5
    if p95 > 2.5:
        print("p95 tail cases (ON/OFF per-case med ratio):")
        for k in sorted(common, key=lambda k: -(on[k] / off[k] if off[k] else 0))[:4]:
            print(f"  {k}: off={off[k]:.0f} on={on[k]:.0f} ratio={on[k] / off[k]:.2f}x")
    if on_gate:
        n, gmed, gp95, gmax, over = on_gate
        print(f"ON absolute: n={n} med={gmed} p95={gp95} max={gmax} over6500={over} (gate med<=6500)")
        abs_ok = gmed <= 6500
    else:
        abs_ok = False
        print("ON absolute: usage-gate line missing")
    ok = ratio_ok and abs_ok
    print("verdict:", "PASS" if ok else "FAIL/未达" )
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
