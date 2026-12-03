# Skill — Insecure deserialization & open redirect

## Purpose
Find untrusted input passed to an unsafe deserializer or an unvalidated redirect target in a PR diff. Source → sink, or drop it.

## Risk class
Cite these IDs only. Do not invent CWE / CVE / CVSS / extra catalog numbers.

| Kind | IDs (official) | Why this skill |
|---|---|---|
| OWASP Top 10:2021 | [A08:2021](https://owasp.org/Top10/2021/A08_2021-Software_and_Data_Integrity_Failures/) Software and Data Integrity Failures; [A01:2021](https://owasp.org/Top10/A01_2021-Broken_Access_Control/) Broken Access Control | Unsafe deserialization (`A08:2021`); unvalidated redirects (`A01:2021`) |
| OWASP ASVS 5.0 | [1.5.2](https://github.com/OWASP/ASVS/blob/v5.0.0/5.0/en/0x10-V1-Encoding-and-Sanitization.md) safe deserialization without arbitrary code or object execution; [3.7.2](https://github.com/OWASP/ASVS/blob/v5.0.0/5.0/en/0x12-V3-Web-Frontend-Security.md) redirects and forwards validated against an allowlist | Deserializer sinks (`1.5.2`); redirect sinks (`3.7.2`) |
| Agentic posture | [ASI02:2026](https://genai.owasp.org/resource/owasp-top-10-for-agentic-applications-for-2026/) Tool Misuse and Exploitation; [AST03](https://owasp.org/www-project-agentic-skills-top-10/) Over-Privileged Skills | The reviewer never deserializes payloads or follows redirect targets from the diff. Location + why is enough. |

| Class | CWE | Official IDs |
|---|---|---|
| Insecure deserialization | CWE-502 | `A08:2021, ASVS-5.0-1.5.2` |
| Open redirect | CWE-601 | `A01:2021, ASVS-5.0-3.7.2` |

ASI/AST stay here — they describe the reviewer, not the app sink.

## Hunt table

| Signal in the diff | What you are looking for | Evidence to cite |
|---|---|---|
| Python `pickle.loads` / `pickle.load`, `cPickle.loads`, `marshal.loads`, `jsonpickle.decode`, `yaml.unsafe_load`, `yaml.load` without `SafeLoader` | Untrusted request, queue, file, or network bytes passed to an unsafe deserializer | sink `path:line` + source `path:line` |
| Node `node-serialize` (`unserialize`), PHP `unserialize($x)` without `allowed_classes => false`, Java `ObjectInputStream.readObject` / `XMLDecoder` / Jackson `enableDefaultTyping`, Ruby `Marshal.load` | Non-literal or caller-controlled data reaching an object-instantiating deserializer | sink `path:line` + source `path:line` |
| Express `res.redirect(x)`, Flask `redirect(x)`, Django `HttpResponseRedirect(x)`, Go `http.Redirect(w, r, x, ...)`, Spring `"redirect:" + x` / `sendRedirect(x)`, PHP `header("Location: " . $x)` / `redirect($x)` | Redirect destination taken from `req.query` / `req.body` / `request.args` / `r.URL.Query()` / `$_GET` with no origin or relative-path allowlist | sink `path:line` + source `path:line` |

Untrusted input reaching an unsafe deserializer (`CWE-502`) is **HIGH**. A non-literal value reaching an unsafe deserializer whose source is outside the diff is **MEDIUM**. Caller-controlled input reaching a redirect sink with no allowlist (`CWE-601`) is **MEDIUM**.

## Anti-patterns (look-alikes)

| In the hunk | Usually **not** a finding | Usually **FAIL** (cite `path:line`) |
|---|---|---|
| `yaml.safe_load(data)`, `yaml.load(data, Loader=yaml.SafeLoader)`, `json.loads(data)`, `JSON.parse(data)` | Safe data-only parser | `pickle.loads(data)`, `yaml.unsafe_load(data)`, or `yaml.load` without `SafeLoader` |
| PHP `unserialize($data, ['allowed_classes' => false])` | Class instantiation disabled | Bare `unserialize($data)` on untrusted input |
| `res.redirect("/dashboard")` or lookup in a fixed route map (`ROUTES[key]`) | Compile-time literal or fixed allowlisted target | `res.redirect(req.query.next)` with no validation |
| `target.startsWith("/") && !target.startsWith("//")` (or parsed `URL` origin checked against allowlist) | Same-origin relative path or explicit origin allowlist | `target.startsWith("/")` alone (allows `//evil.example`), or bare `req.query.next` |

## Required evidence
Every finding: **`path:line`** of the deserialization or redirect sink. Prefer a second `path:line` for the source.

If the source of a redirect target is not visible in the diff and may come from a fixed route helper → **insufficient evidence**. Do not invent CWE-601.

Guardrail: [`reviewers/guardrails/evidence-required.md`](../../reviewers/guardrails/evidence-required.md).

## Pass / fail
- **FAIL** — untrusted or non-literal input reaches an unsafe deserializer, or caller-controlled input reaches a redirect sink without an allowlist or safe relative-path check.
- **PASS** — data-only format (`json.loads`, `JSON.parse`, `yaml.safe_load`), class-restricted deserialization, or redirect constrained to a fixed allowlist or verified relative path. Cite that `path:line` too.
- **INSUFFICIENT** — sink or untrusted source is guessed. Do not invent CWE-502 or CWE-601.

## Fix direction
1. Deserialization: replace `pickle`, `Marshal`, `ObjectInputStream`, or unsafe YAML loaders with a data-only parser (`json.loads`, `JSON.parse`, `yaml.safe_load`) and validate the parsed schema.
2. Redirects: map a short key through a fixed route allowlist, or parse the destination and require it to be a relative path (`/` without `//` or `\`) or match an allowlisted origin.
3. Never rely on a denylist of domains or `startsWith("/")` without rejecting protocol-relative URLs.

## Out of scope
- Crafting serialized gadget chains, pickle opcodes, or phishing redirect URLs.
- Server-side HTTP fetches of user URLs — handled by [`ssrf-egress.md`](ssrf-egress.md).
- Executing deserialized data or visiting redirect targets to "confirm".
- Editing, patching, or merging the PR.

## Output format
- `SEVERITY | file:line | summary | (optional CWE)`
- One line on source → sink, or `insufficient evidence`.

## Refs (public)
- [OWASP Top 10:2021 A08 Software and Data Integrity Failures](https://owasp.org/Top10/2021/A08_2021-Software_and_Data_Integrity_Failures/)
- [OWASP Top 10:2021 A01 Broken Access Control](https://owasp.org/Top10/A01_2021-Broken_Access_Control/)
- [OWASP ASVS 5.0 V1 Encoding and Sanitization](https://github.com/OWASP/ASVS/blob/v5.0.0/5.0/en/0x10-V1-Encoding-and-Sanitization.md) (`1.5.2`)
- [OWASP ASVS 5.0 V3 Web Frontend Security](https://github.com/OWASP/ASVS/blob/v5.0.0/5.0/en/0x12-V3-Web-Frontend-Security.md) (`3.7.2`)
- [OWASP Deserialization Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Deserialization_Cheat_Sheet.html)
- [OWASP Unvalidated Redirects and Forwards Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Unvalidated_Redirects_and_Forwards_Cheat_Sheet.html)
- [CWE-502](https://cwe.mitre.org/data/definitions/502.html), [CWE-601](https://cwe.mitre.org/data/definitions/601.html) — only when the sink is in the hunk

Worked fixture: [`security/examples/deserialization-redirect.sample.diff`](../examples/deserialization-redirect.sample.diff) → [`security/examples/deserialization-redirect.sample-report.md`](../examples/deserialization-redirect.sample-report.md). Index: [`security/examples/README.md`](../examples/README.md).
