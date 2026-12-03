# Sample report — Insecure deserialization & open redirect (fixture)

Not a production incident. Walkthrough of [`security/skills/deserialization-redirect.md`](../skills/deserialization-redirect.md) against [`deserialization-redirect.sample.diff`](deserialization-redirect.sample.diff).

## Hunt
- Diff adds `load_session_blob`: passes raw `request.data` directly to `pickle.loads` (hunt table: untrusted bytes in an unsafe Python deserializer).
- Diff adds `load_manifest`: passes `request.data` to `yaml.safe_load` — anti-pattern table: **not** a finding.
- Diff adds `continueAfterLogin`: passes `req.query.next` directly to `res.redirect` with no allowlist or relative-path check.
- `home` redirects to compile-time literal `"/dashboard"` — unchanged context, not a finding.

## Findings

```text
HIGH | app/importer.py:6 | untrusted request.data passed directly to pickle.loads | CWE-502
MEDIUM | src/routes/redirect.js:2 | caller-controlled req.query.next passed to res.redirect without an allowlist or relative-path check | CWE-601
```

## Evidence
- Deserialization source & sink: `app/importer.py:6` — `return jsonify(pickle.loads(request.data))`.
- Explicit non-finding: `app/importer.py:9` — `data = yaml.safe_load(request.data)` uses `yaml.safe_load`.
- Redirect source & sink: `src/routes/redirect.js:2` — `return res.redirect(req.query.next);`.

## Verdict
**FAIL**

## Fix direction
Replace `pickle.loads` at `app/importer.py:6` with a data-only parser such as `json.loads` or `yaml.safe_load` plus schema validation. At `src/routes/redirect.js:2`, map a route key through a fixed allowlist or validate that the destination is a same-origin relative path (starts with `/` and not `//` or `\`) or matches an allowlisted origin.

## Out of scope / not claimed
- No pickle gadget payloads or phishing redirect URLs.
- No CVSS, no runtime execution of payloads or redirect targets.
- `health` (`app/importer.py:12`) and `home` (`src/routes/redirect.js:5`) are unchanged → not findings.
- Agent does not patch the handlers or merge the PR. Human decides request-changes.
