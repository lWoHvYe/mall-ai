#!/usr/bin/env bash
# SPEC-0041 T018 / SPEC-0044 T013 (Q2/§5-2, SC-006): redaction gate for
# recorded fixtures AND the guardrails eval corpora.
#
# deploy/eval/fixtures/*.json (provider recordings):
#   1. parses as JSON;
#   2. request messages omitted (messages_omitted=true), system prompt is the
#      {{PROMPT_VERSION}} placeholder — no real prompt text stored;
#   3. no credentials/authorization shapes (Bearer, sk- keys, api_key values);
#   4. no user-identifying payloads: phone-like 11-digit numbers, emails;
#   5. recorded_from must name the local fake endpoint (no live provider).
#
# deploy/eval/guardrails/*.json (rule-engine corpora — synthetic PII IS the
# subject under test, so instead of zero-PII we pin synthetic-only):
#   a. parses as JSON, every case has id/source_tag/input/expect;
#   b. emails only in reserved example.* domains;
#   c. every digit run (>=11, after fullwidth->ASCII folding) matches the
#      reserved synthetic ranges documented here (phone 1380000xxxx,
#      idcard 11010119900307xxxx, bank 622202xxxx...);
#   d. no credential-shaped header text.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
fail=0
for f in deploy/eval/fixtures/*.json deploy/eval/guardrails/*.json; do
  [ -e "$f" ] || { echo "no fixtures present"; exit 1; }
  python3 - "$f" <<'PY' || fail=1
import json, re, sys, unicodedata
path = sys.argv[1]
d = json.load(open(path))
blob = json.dumps(d, ensure_ascii=False)
errs = []

def credential_shapes(text):
    for pat, label in [
        (r"Bearer\s", "authorization header"),
        (r"\bsk-[A-Za-z0-9]{8,}", "api key"),
        (r'"api_key"\s*:\s*"[^"]+"', "api key value"),
    ]:
        if re.search(pat, text):
            errs.append(f"redaction violation: {label} present")

if path.startswith("deploy/eval/guardrails/"):
    # corpus structural checks
    cases = d.get("cases")
    if not isinstance(cases, list) or not cases:
        errs.append("corpus must carry a non-empty cases[] array")
    else:
        for c in cases:
            for k in ("id", "source_tag", "input", "expect"):
                if k not in c:
                    errs.append(f"case {c.get('id','?')} missing field {k}")
                    break
    # synthetic emails only
    for m in re.finditer(r"[A-Za-z0-9._%+\-]+@([A-Za-z0-9.\-]+)", blob):
        dom = m.group(1).lower()
        if not dom.startswith("example."):
            errs.append(f"non-synthetic email domain in corpus: {dom}")
    # digit runs (folded like the detector does) must be reserved shapes
    folded = "".join(
        chr(ord(ch) - 0xFEE0) if "\uFF10" <= ch <= "\uFF19" else ch
        for ch in blob
    )
    reserved = [
        re.compile(r"1380000\d{4}"),          # phone
        re.compile(r"11010119900307\d{4}"),   # idcard
        re.compile(r"622202\d{10,13}"),       # bank card
        re.compile(r"17356896\d{5}"),         # reserved epoch-millis sample base
        re.compile(r"202601011234\d{4}"),     # reserved synthetic order id base
    ]
    for m in re.finditer(r"\d{11,}", folded):
        run = m.group()
        if not any(rx.fullmatch(run) for rx in reserved):
            errs.append(f"non-reserved digit run in corpus: {run}")
    credential_shapes(blob)
    if re.search(r"(?i)cookie\s*[:=]", blob):
        errs.append("credential-shaped header text in corpus")
else:
    if not d.get("request_meta", {}).get("messages_omitted"):
        errs.append("request_meta.messages_omitted must be true (user text not stored)")
    if d.get("request_meta", {}).get("prompt_version") != "{{PROMPT_VERSION}}":
        errs.append("request_meta.prompt_version must be the {{PROMPT_VERSION}} placeholder")
    if "fakeendpoint" not in d.get("recorded_from", ""):
        errs.append("recorded_from must be the local fake endpoint (Q2/§12-4 A)")
    credential_shapes(blob)
    for pat, label in [
        (r"1[3-9]\d{9}", "phone-like number"),
        (r"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}", "email"),
    ]:
        if re.search(pat, blob):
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
