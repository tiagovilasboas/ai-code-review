# Skill — AuthN, TLS & session cookies

## Purpose
Catch unverified JWT signature/algorithm handling, disabled TLS certificate verification, and missing `Secure` or `HttpOnly` attributes on session cookies introduced or weakened in a PR diff.

## Risk class
Cite these IDs only. Do not invent CWE / CVE / CVSS / extra catalog numbers.

| Kind | IDs (official) | Why this skill |
|---|---|---|
| OWASP Top 10:2021 | [A07:2021](https://owasp.org/Top10/A07_2021-Identification_and_Authentication_Failures/) Identification and Authentication Failures; [A02:2021](https://owasp.org/Top10/A02_2021-Cryptographic_Failures/) Cryptographic Failures; [A05:2021](https://owasp.org/Top10/A05_2021-Security_Misconfiguration/) Security Misconfiguration | Unverified JWTs (`A07:2021`); broken TLS cert checks (`A02:2021`, `A05:2021`) |
| OWASP API:2023 | [API2:2023](https://owasp.org/API-Security/editions/2023/en/0xa2-broken-authentication/) Broken Authentication | Token validation bypass on API auth paths |
| OWASP ASVS 5.0 | [9.1.1](https://github.com/OWASP/ASVS/tree/v5.0.0/5.0) and [9.1.2](https://github.com/OWASP/ASVS/tree/v5.0.0/5.0) self-contained token signature and algorithm verification; [12.3.2](https://github.com/OWASP/ASVS/tree/v5.0.0/5.0) TLS certificate verification on outbound connections; [3.3.1](https://github.com/OWASP/ASVS/blob/v5.0.0/5.0/en/0x12-V3-Web-Frontend-Security.md) and [3.3.4](https://github.com/OWASP/ASVS/blob/v5.0.0/5.0/en/0x12-V3-Web-Frontend-Security.md) `Secure` and `HttpOnly` on session cookies | JWT signature/alg allowlist (`9.1.1`, `9.1.2`); TLS cert check (`12.3.2`); cookie flags (`3.3.1`, `3.3.4`) |
| Agentic posture | [ASI09:2026](https://genai.owasp.org/resource/owasp-top-10-for-agentic-applications-for-2026/) Human-Agent Trust Exploitation; [AST03](https://owasp.org/www-project-agentic-skills-top-10/) Over-Privileged Skills | Report location and why only. Never forge tokens, never rotate secrets, never edit or merge the PR. |

| Class | CWE | Official IDs |
|---|---|---|
| JWT signature / algorithm bypass | CWE-347 | `A07:2021, API2:2023, ASVS-5.0-9.1.1, ASVS-5.0-9.1.2` |
| Disabled TLS certificate verification | CWE-295 | `A02:2021, A05:2021, ASVS-5.0-12.3.2` |
| Missing cookie `Secure` flag | CWE-614 | `ASVS-5.0-3.3.1` |
| Missing cookie `HttpOnly` flag | CWE-1004 | `ASVS-5.0-3.3.4` |

ASI/AST stay here — they describe the reviewer, not the app sink.

## Hunt table

| Signal in the diff | What you are looking for | Evidence to cite |
|---|---|---|
| `jwt.decode` / `decodeJwt` / `ParseUnverified` / `verify_signature: False` / `verify=False` | JWT parsed for auth or identity without signature verification | decode call `path:line` + token source `path:line` |
| `algorithms: ["none"]` or `"none"` allowed, or `jwt.verify` without an explicit `algorithms` allowlist | `alg: none` or algorithm-confusion path accepted on verification | verify call / options `path:line` |
| `rejectUnauthorized: false`, `NODE_TLS_REJECT_UNAUTHORIZED = "0"`, `verify=False` (`requests`/`httpx`), `InsecureSkipVerify: true` (Go), `CURLOPT_SSL_VERIFYPEER` `false` (PHP), trust-all `TrustManager` / `NoopHostnameVerifier` (Java) | Outbound TLS certificate or hostname verification disabled | option / config `path:line` |
| `res.cookie(...)`, `set_cookie(...)`, `http.Cookie{...}`, `setcookie(...)`, session config with `httpOnly: false` / `HttpOnly: false` / `httponly=False` | Session or auth cookie exposed to client-side script (`HttpOnly` disabled) | cookie call / config `path:line` |
| Session or auth cookie with `secure: false` / `Secure: false` (or `Secure` omitted when other flags are explicitly set on an HTTPS session cookie) | Session or auth cookie allowed over cleartext HTTP (`Secure` disabled) | cookie call / config `path:line` |

Unverified JWT authentication/claims parsing and disabled TLS verification are **HIGH**. Weakened session cookie flags (`httpOnly: false` or `secure: false`) are **MEDIUM**.

## Anti-patterns (look-alikes)

| In the hunk | Usually **not** a finding | Usually **FAIL** (cite `path:line`) |
|---|---|---|
| `jwt.verify(token, key, { algorithms: ["RS256"] })` or PyJWT `jwt.decode(token, key, algorithms=["RS256"])` | Signature verified and algorithm explicitly allowlisted | `jwt.decode(token)` without verify, `verify_signature: False`, or `"none"` in `algorithms` |
| `jwt.decode(token)` used only for non-auth debug logging *after* `jwt.verify` in the same hunk | Verified first before inspection | Claims returned or trusted for auth without a prior verify call |
| `rejectUnauthorized: true`, `verify=True`, `InsecureSkipVerify: false` | Certificate verification explicitly enabled | `false` / `0` / `true` on `InsecureSkipVerify` |
| `res.cookie("session_id", sid, { httpOnly: true, secure: true, sameSite: "lax" })` | Both `httpOnly: true` and `secure: true` set on session cookie | `httpOnly: false` (`CWE-1004`) or `secure: false` (`CWE-614`) on a session/auth cookie |
| Non-sensitive UI preference cookie (e.g., `theme`, `locale`) with `httpOnly: false` | Client-readable preference, not a session/auth token | Session, refresh, or auth token cookie with `httpOnly: false` |

## Required evidence
Every finding: **`path:line`** of the unverified JWT call, TLS verification override, or cookie configuration in the diff.

If the diff only shows `jwt.decode` on a helper whose caller is outside the diff and it is unclear whether signature verification already happened → **insufficient evidence**. Do not invent a CWE.

Guardrail: [`reviewers/guardrails/evidence-required.md`](../../reviewers/guardrails/evidence-required.md).

## Pass / fail
- **FAIL** — JWT claims are read/accepted for auth without signature verification or with `alg: none`; TLS certificate verification is disabled; or a session/auth cookie sets `httpOnly: false` or `secure: false`.
- **PASS** — JWT verification uses a fixed `algorithms` allowlist and key; TLS verification remains enabled; and session cookies set `httpOnly: true` and `secure: true`. Cite that `path:line` too.
- **INSUFFICIENT** — verification or cookie scope lives outside the diff and cannot be determined from the hunk. Do not invent CWE-347, CWE-295, CWE-614, or CWE-1004.

## Fix direction
1. JWT: call the library's signature-verifying API (`jwt.verify` / `jwt.decode` with `verify_signature` enabled) and pass an explicit `algorithms` allowlist (never `"none"`). Load verification keys from environment or secret management, not literals.
2. TLS: remove `rejectUnauthorized: false`, `verify=False`, and `InsecureSkipVerify: true`. Configure the proper CA bundle or truststore when talking to internal services.
3. Cookies: set `httpOnly: true` and `secure: true` on all session and authentication cookies. Use `sameSite` (`"lax"` or `"strict"`) as appropriate for the session flow.

## Out of scope
- Forging JWTs, generating `alg: none` payloads, or testing live TLS endpoints.
- Auditing key rotation schedules, token TTL policy, or IdP configuration not shown in the diff.
- Hardcoded JWT signing secrets — handled by [`secrets-config.md`](secrets-config.md).
- Editing, patching, rotating credentials, or merging the PR.

## Output format
- `SEVERITY | file:line | summary | (optional CWE)`
- One line on what check or attribute is missing or disabled, or `insufficient evidence`.

## Refs (public)
- [OWASP Top 10:2021 A07 Identification and Authentication Failures](https://owasp.org/Top10/A07_2021-Identification_and_Authentication_Failures/)
- [OWASP Top 10:2021 A02 Cryptographic Failures](https://owasp.org/Top10/A02_2021-Cryptographic_Failures/)
- [OWASP Top 10:2021 A05 Security Misconfiguration](https://owasp.org/Top10/A05_2021-Security_Misconfiguration/)
- [OWASP API2:2023 Broken Authentication](https://owasp.org/API-Security/editions/2023/en/0xa2-broken-authentication/)
- [OWASP ASVS 5.0](https://github.com/OWASP/ASVS/tree/v5.0.0/5.0) (`3.3.1`, `3.3.4`, `9.1.1`, `9.1.2`, `12.3.2`)
- [CWE-347](https://cwe.mitre.org/data/definitions/347.html), [CWE-295](https://cwe.mitre.org/data/definitions/295.html), [CWE-614](https://cwe.mitre.org/data/definitions/614.html), [CWE-1004](https://cwe.mitre.org/data/definitions/1004.html) — only when the sink is in the hunk

Worked fixture: [`security/examples/authn-session.sample.diff`](../examples/authn-session.sample.diff) → [`security/examples/authn-session.sample-report.md`](../examples/authn-session.sample-report.md). Index: [`security/examples/README.md`](../examples/README.md).
