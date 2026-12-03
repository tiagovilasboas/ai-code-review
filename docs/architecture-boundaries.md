# Architecture Boundaries: Deterministic Diff Gate vs. AST/Dataflow SAST

`ai-code-review` (`cmd/review`) is a deterministic, fail-closed PR diff gate. It is designed to complement—not replace—whole-program AST/dataflow SAST (such as CodeQL or Semgrep) and Software Composition Analysis (SCA).

## Why `cmd/review` Uses Line/Hunk Matching + Local Taint in Pure Go Stdlib

The security engine (`internal/review`, `internal/rules`) analyzes unified diffs using pattern matching over changed hunks combined with lightweight intra-hunk taint tracking (e.g. `taintedNames` in `internal/rules/injection_taint.go`), implemented exclusively with the Go standard library:

- **Zero external dependencies:** `go.mod` carries no third-party runtime modules, and `TestGoFilesSizeAndStdlibImports` in `internal/review/docs_consistency_test.go` enforces stdlib-only imports across `cmd/` and `internal/`. This minimizes the tool's own supply-chain surface and keeps CI execution self-contained.
- **Reproducible diff-only gate:** The engine reads only the unified diff with no network calls, no clock dependencies, and no LLM in the blocking path. Identical diff input always produces identical findings, decisions (`BLOCK` / `REVIEW`), and exit codes.
- **Millisecond-range execution:** Scanning scales with the size of the PR diff rather than the full repository AST, making it cheap enough to run fail-closed on every push and local pre-PR check.
- **Strict `path:line` anchoring:** Every reported finding must anchor to an added/modified new-file `path:line` extracted from the diff hunk and map to an entry in `internal/finding/catalog.go`. Findings without a valid line anchor or official catalog mapping are suppressed rather than guessed.
- **Resistant to untrusted diff instructions:** Diff contents (comments, strings, commit-like directives) are processed strictly as untrusted data. Instructions embedded inside a patch cannot override a `BLOCK` verdict or suppress rules.

## Measured Structural Ceiling (`bench/blind4`)

Out-of-sample evaluation quantifies exactly where line/hunk matching stops scaling.

In [`bench/blind4`](benchmark.md#10-fourth-blind-set-benchblind4-less-common-frameworks) (80 cases: 42 expected findings, 38 clean cases across frameworks absent from earlier benchmark sets—`aiohttp`, `Tornado`, `Starlette`, `fasthttp`, `gorilla/mux`, `Vert.x`, `Ktor`, `Quarkus`, `CodeIgniter 4`, `Laminas`, `Hono`, `Remix`, and others—with most sinks placed inside unchanged handlers), the engine's first blind run scored:

| Metric | Value | Breakdown |
|---|---|---|
| Precision | **0.89** | 25 TP, 3 FP |
| Recall | **0.60** | 25 TP, 17 FN |
| F1 | **0.71** | 36 of 38 clean cases silent |

**Precision holds out of sample; recall does not.** Of the 17 false negatives:

- **13 FN** came from unseen framework source/sink APIs (path traversal in `aiohttp`, `Quarkus`, `CodeIgniter 4`, and a Go `filepath.Join` static handler; SSRF in `aiohttp`, `Ktor`, and `CodeIgniter` curl; XSS in `fasthttp` and `Vert.x`; `Ktor` wildcard CORS; Spring `JdbcTemplate` string queries; Java `ProcessBuilder("sh", "-c", ...)`; passwords in `Laminas` PHP config arrays).
- **2 FN** came from missing AuthZ detection on `gorilla/mux` and Spring by-id lookups inside unchanged handlers.
- **2 FN** reflected explicit label/policy conventions (`registry-host` vs. `lockfile-rewrite`, and `actions/setup-node@v4` under the trusted first-party `actions/`/`github/` rule).

After inspecting `bench/blind4`, adding targeted patterns raised the informed (non-blind) score to **0.95 precision / 0.95 recall** (40 TP, 2 FP, 2 FN). As documented in [`docs/benchmark.md`](benchmark.md), that informed pass is **not** an out-of-sample estimate; **0.89 precision / 0.60 recall** remains the honest measure of unseen-framework coverage.

### Why Chasing Long-Tail Syntax with Regexes Yields Diminishing Returns

1. **Combinatorial framework drift:** Each framework introduces distinct request extractors, sink methods, and sanitizer helpers. Encoding every long-tail API into diff regexes expands rule volume faster than it improves out-of-sample recall.
2. **Hunk-visibility ceiling:** A unified diff omits callers, middleware chains, route registration outside the hunk, and helper definitions in other files. Without an AST or call graph, a diff-only scanner cannot reliably track tainted values across function or file boundaries without trading away precision.
3. **False-positive pressure on a blocking gate:** Because `cmd/review` fails closed (`exit 1` on `HIGH`/`CRITICAL`), broad heuristic regexes would create noisy merge blocks. Maintaining high precision (`0.89` blind) requires conservative rules—leaving interprocedural and framework-generic coverage to AST/dataflow tools.

## Pairing `ai-code-review` with AST/Dataflow SAST and SCA in CI

| Layer | Role in CI | What It Sees | Merge Gate Behavior |
|---|---|---|---|
| **`ai-code-review` (`cmd/review`)** | Fast, deterministic diff gate | Changed hunks (`path:line`), secrets, diff-local sinks/guards, untrusted-diff injection, workflow/lockfile diff rules | Fail-closed (`exit 1`) on `HIGH`/`CRITICAL` findings on every PR update |
| **AST / Dataflow SAST (CodeQL, Semgrep)** | Deep semantic analysis (e.g. `.github/workflows/codeql.yml`) | Full-repo AST, type resolution, cross-file & interprocedural taint from external sources to sinks inside unchanged handlers | Blocking or security-events alert per branch policy |
| **SCA & Secret Scanning** | Dependency & repo-history hygiene | Transitive dependency graphs, advisory databases, full git history beyond the PR diff | Advisory / policy gate on vulnerable packages and leaked historical credentials |
| **Risk-Tiered Human Review** | Domain & authorization invariants (`docs/review-tier.en.md`) | Business logic, tenant isolation, permission models, intentional exceptions | Required human approval proportional to PR risk tier |

In practice, run `cmd/review` first as the fast, dependency-free diff gate to block obvious diff-local regressions immediately, and run CodeQL or Semgrep alongside it to catch cross-file dataflow and long-tail framework APIs that sit outside the diff hunk boundary.
