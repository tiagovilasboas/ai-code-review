# Sample report — AuthN, TLS & session cookies (fixture)

Not a production incident. Walkthrough of [`security/skills/authn-session.md`](../skills/authn-session.md) against [`authn-session.sample.diff`](authn-session.sample.diff).

## Hunt
- Diff adds `authenticateToken`: verifies the bearer token with `algorithms: ["RS256", "none"]`, allowing unsigned `alg: none` tokens.
- Diff adds `upstreamAgent` with `rejectUnauthorized: false`, used by `fetchUserProfile` for outbound `https.get`.
- Diff adds `issueLegacyCookie`: sets cookie `"sid"` with `httpOnly: false`.
- Diff adds `issueSessionCookie`: sets cookie `"session_id"` with `httpOnly: true, secure: true, sameSite: "lax"` — anti-pattern table: **not** a finding.

## Findings

```text
HIGH | src/auth/session.ts:7 | JWT verification accepts unsigned "none" algorithm | CWE-347
HIGH | src/auth/session.ts:11 | outbound https.Agent disables TLS certificate verification with rejectUnauthorized: false | CWE-295
MEDIUM | src/auth/session.ts:19 | session cookie "sid" sets httpOnly: false, exposing the cookie to client-side script | CWE-1004
```

## Evidence
- Source: `src/auth/session.ts:6` — `token = req.headers.authorization?.replace("Bearer ", "") ?? ""`.
- JWT sink: `src/auth/session.ts:7` — `return jwt.verify(token, process.env.JWT_PUBLIC_KEY ?? "", { algorithms: ["RS256", "none"] });`.
- TLS sink: `src/auth/session.ts:11` — `rejectUnauthorized: false` on `upstreamAgent`, passed to `https.get` at `src/auth/session.ts:15`.
- Cookie sink: `src/auth/session.ts:19` — `res.cookie("sid", sid, { httpOnly: false, secure: true, sameSite: "lax" })`.
- Explicit non-finding: `src/auth/session.ts:23` — `res.cookie("session_id", sid, { httpOnly: true, secure: true, sameSite: "lax" })` enables both `httpOnly` and `secure`.

## Verdict
**FAIL**

## Fix direction
Verify the token at `src/auth/session.ts:7` with `jwt.verify` using a key loaded from environment/secrets and an explicit `algorithms` allowlist (never `"none"`). Remove `rejectUnauthorized: false` at `src/auth/session.ts:11`. Set `httpOnly: true` on the `"sid"` cookie at `src/auth/session.ts:19`.

## Out of scope / not claimed
- No forged JWTs, no `alg: none` payloads, no live TLS probing.
- No claim about IdP configuration or key rotation schedules outside the diff.
- `healthCheck` is unchanged → not a finding.
- Agent does not patch the handler or merge the PR. Human decides request-changes.
