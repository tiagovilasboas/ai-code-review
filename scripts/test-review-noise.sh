#!/usr/bin/env bash
# Exercises scripts/review-noise.sh with a mock gh CLI: classification rules,
# round extraction, date/bot filtering, summary totals, and bad-arg exit 2.
set -euo pipefail

HERE=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
SCRIPT="$HERE/review-noise.sh"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
FAILS=0

ok() { printf 'ok   %s\n' "$1"; }
fail() { printf 'FAIL %s\n' "$1"; FAILS=$((FAILS + 1)); }
check() { # check <name> <command...>
  local name=$1
  shift
  if "$@" >/dev/null 2>&1; then ok "$name"; else fail "$name"; fi
}

mkdir -p "$TMP/bin"

cat >"$TMP/graphql-response.json" <<'EOF'
{
  "data": {
    "repository": {
      "pullRequests": {
        "pageInfo": {
          "hasNextPage": false,
          "endCursor": null
        },
        "nodes": [
          {
            "number": 101,
            "updatedAt": "2026-11-10T12:00:00Z",
            "reviews": {
              "nodes": [
                {
                  "body": "Round 1 of 3\nInitial automated review.",
                  "author": { "login": "claude", "__typename": "Bot" }
                }
              ]
            },
            "comments": {
              "nodes": [
                {
                  "body": "Round 2 of 3\nFollow-up after push.",
                  "author": { "login": "claude", "__typename": "Bot" }
                }
              ]
            },
            "reviewThreads": {
              "nodes": [
                {
                  "isResolved": true,
                  "isOutdated": false,
                  "comments": {
                    "nodes": [
                      { "body": "Possible SQL injection.", "author": { "login": "claude", "__typename": "Bot" } },
                      { "body": "This is a false positive; query is parameterized.", "author": { "login": "alice", "__typename": "User" } }
                    ]
                  }
                },
                {
                  "isResolved": true,
                  "isOutdated": false,
                  "comments": {
                    "nodes": [
                      { "body": "Wildcard CORS origin.", "author": { "login": "claude", "__typename": "Bot" } },
                      { "body": "Public asset endpoint, open CORS is by design.", "author": { "login": "alice", "__typename": "User" } }
                    ]
                  }
                },
                {
                  "isResolved": true,
                  "isOutdated": false,
                  "comments": {
                    "nodes": [
                      { "body": "Consider renaming helper.", "author": { "login": "claude", "__typename": "Bot" } }
                    ]
                  }
                },
                {
                  "isResolved": true,
                  "isOutdated": true,
                  "comments": {
                    "nodes": [
                      { "body": "Missing nil check.", "author": { "login": "claude", "__typename": "Bot" } }
                    ]
                  }
                },
                {
                  "isResolved": true,
                  "isOutdated": false,
                  "comments": {
                    "nodes": [
                      { "body": "Human nit: typo in comment.", "author": { "login": "bob", "__typename": "User" } },
                      { "body": "Fixed.", "author": { "login": "alice", "__typename": "User" } }
                    ]
                  }
                }
              ]
            }
          },
          {
            "number": 102,
            "updatedAt": "2026-11-05T09:30:00Z",
            "reviews": {
              "nodes": [
                {
                  "body": "Automated security review.",
                  "author": { "login": "github-actions[bot]", "__typename": "Bot" }
                }
              ]
            },
            "comments": {
              "nodes": []
            },
            "reviewThreads": {
              "nodes": [
                {
                  "isResolved": false,
                  "isOutdated": false,
                  "comments": {
                    "nodes": [
                      { "body": "Split this handler.", "author": { "login": "github-actions[bot]", "__typename": "Bot" } },
                      { "body": "Out of scope for this PR.", "author": { "login": "alice", "__typename": "User" } }
                    ]
                  }
                },
                {
                  "isResolved": false,
                  "isOutdated": false,
                  "comments": {
                    "nodes": [
                      { "body": "Unescaped HTML output.", "author": { "login": "github-actions[bot]", "__typename": "Bot" } },
                      { "body": "Good catch, escaped it.", "author": { "login": "alice", "__typename": "User" } }
                    ]
                  }
                },
                {
                  "isResolved": false,
                  "isOutdated": false,
                  "comments": {
                    "nodes": [
                      { "body": "Missing ownership check.", "author": { "login": "github-actions[bot]", "__typename": "Bot" } }
                    ]
                  }
                },
                {
                  "isResolved": false,
                  "isOutdated": false,
                  "comments": {
                    "nodes": [
                      { "body": "Hardcoded timeout value.", "author": { "login": "github-actions[bot]", "__typename": "Bot" } },
                      { "body": "What timeout value do you suggest here?", "author": { "login": "alice", "__typename": "User" } }
                    ]
                  }
                }
              ]
            }
          },
          {
            "number": 100,
            "updatedAt": "2026-11-03T08:00:00Z",
            "reviews": {
              "nodes": [
                {
                  "body": "LGTM",
                  "author": { "login": "bob", "__typename": "User" }
                }
              ]
            },
            "comments": { "nodes": [] },
            "reviewThreads": { "nodes": [] }
          },
          {
            "number": 99,
            "updatedAt": "2026-10-15T10:00:00Z",
            "reviews": {
              "nodes": [
                {
                  "body": "Old PR before --since",
                  "author": { "login": "claude", "__typename": "Bot" }
                }
              ]
            },
            "comments": { "nodes": [] },
            "reviewThreads": {
              "nodes": [
                {
                  "isResolved": false,
                  "isOutdated": false,
                  "comments": {
                    "nodes": [
                      { "body": "Old finding.", "author": { "login": "claude", "__typename": "Bot" } }
                    ]
                  }
                }
              ]
            }
          }
        ]
      }
    }
  }
}
EOF

cat >"$TMP/bin/gh" <<EOF
#!/usr/bin/env bash
set -euo pipefail
if [ "\${1:-}" != "api" ] || [ "\${2:-}" != "graphql" ]; then
  echo "mock gh: unexpected invocation: \$*" >&2
  exit 1
fi
printf '%s\n' "\$@" >"$TMP/gh.args"
cat "$TMP/graphql-response.json"
EOF
chmod +x "$TMP/bin/gh"

PATH="$TMP/bin:$PATH"
export PATH

# 1. Run review-noise.sh against the mock GraphQL fixture
bash "$SCRIPT" owner/repo --since 2026-11-01 --max-prs 10 >"$TMP/out.txt"
sed -n '/^{/,$p' "$TMP/out.txt" >"$TMP/out.json"

check "mock gh called with owner" grep -qx 'owner=owner' "$TMP/gh.args"
check "mock gh called with repo" grep -qx 'name=repo' "$TMP/gh.args"
check "output header includes repo and since" grep -q '^Repo owner/repo  since 2026-11-01' "$TMP/out.txt"
check "valid JSON block emitted" jq -e . "$TMP/out.json"

# 2. Assert totals and class counts
check "prsWithBotReview is 2" jq -e '.totals.prsWithBotReview == 2' "$TMP/out.json"
check "findings is 8" jq -e '.totals.findings == 8' "$TMP/out.json"
check "meanRoundsPerPr is 1.5" jq -e '.totals.meanRoundsPerPr == 1.5' "$TMP/out.json"
check "PR #101 extracted Round 2 of 3" jq -e '(.prs[] | select(.pr == 101) | .rounds) == 2' "$TMP/out.json"
check "PR #102 fell back to bot review count 1" jq -e '(.prs[] | select(.pr == 102) | .rounds) == 1' "$TMP/out.json"

check "wrong count is 1" jq -e '.totals.classes.wrong == 1' "$TMP/out.json"
check "intentional count is 1" jq -e '.totals.classes.intentional == 1' "$TMP/out.json"
check "didnt-matter count is 2" jq -e '.totals.classes["didnt-matter"] == 2' "$TMP/out.json"
check "fixed count is 2" jq -e '.totals.classes.fixed == 2' "$TMP/out.json"
check "unanswered count is 1" jq -e '.totals.classes.unanswered == 1' "$TMP/out.json"
check "other count is 1" jq -e '.totals.classes.other == 1' "$TMP/out.json"

# 3. Bad arguments must exit 2
check_exit2() {
  local name=$1
  shift
  local rc=0
  bash "$SCRIPT" "$@" >/dev/null 2>&1 || rc=$?
  check "$name" test "$rc" -eq 2
}

check_exit2 "missing args exits 2"
check_exit2 "repo without slash exits 2" invalidrepo
check_exit2 "unknown flag exits 2" owner/repo --unknown 1
check_exit2 "bad --since date exits 2" owner/repo --since 2026-11
check_exit2 "non-numeric --max-prs exits 2" owner/repo --max-prs abc

if [ "$FAILS" -gt 0 ]; then
  printf '%s check(s) failed\n' "$FAILS"
  exit 1
fi
echo "all review-noise checks passed"
