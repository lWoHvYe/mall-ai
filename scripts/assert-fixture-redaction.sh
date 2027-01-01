#!/usr/bin/env bash
# SPEC-0041 T018 (Q2/§5-2): fixture redaction gate for deploy/eval/fixtures.
# Rules asserted:
#   1. every fixture parses as JSON;
#   2. request messages are omitted (messages_omitted=true) and the system
#      prompt is a version placeholder ({{PROMPT_VERSION}}) — no real prompt
#      text is ever stored;
#   3. no credentials/authorization shapes (Bearer, sk- keys, api_key values);
#   4. no user-identifying payloads: phone-like 11-digit numbers, emails;
#   5. recorded_from must name the local fake endpoint (no live provider).
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
fail=0
for f in deploy/eval/fixtures/*.json; do
  [ -e "$f" ] || { echo "no fixtures present"; exit 1; }
  python3 - "$f" <<'PY' || fail=1
import json, re, sys
path = sys.argv[1]
d = json.load(open(path))
errs = []
if not d.get("request_meta", {}).get("messages_omitted"):
    errs.append("request_meta.messages_omitted must be true (user text not stored)")
if d.get("request_meta", {}).get("prompt_version") != "{{PROMPT_VERSION}}":
    errs.append("request_meta.prompt_version must be the {{PROMPT_VERSION}} placeholder")
if "fakeendpoint" not in d.get("recorded_from", ""):
    errs.append("recorded_from must be the local fake endpoint (Q2/§12-4 A)")
blob = json.dumps(d, ensure_ascii=False)
for pat, label in [
    (r"Bearer\s", "authorization header"),
    (r"\bsk-[A-Za-z0-9]{8,}", "api key"),
    (r'"api_key"\s*:\s*"[^"]+"', "api key value"),
    (r"1[3-9]\d{9}", "phone-like number"),
    (r"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}", "email"),
]:
    m = re.search(pat, blob)
    if m:
        errs.append(f"redaction violation: {label} present")
if '"role": "user"' in blob or '"role":"user"' in blob:
    errs.append("request user messages must not appear in recorded responses")
if errs:
    print(path)
    for e in errs:
        print("  BLOCK:", e)
    sys.exit(1)
print(path, "redaction OK")
PY
done
exit $fail
