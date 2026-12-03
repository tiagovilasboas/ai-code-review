package review

import (
	"bytes"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tiagovilasboas/ai-code-review/internal/finding"
)

const (
	modulePrefix = "github.com/tiagovilasboas/ai-code-review/"
	maxGoLines   = 500
)

var owaspTokenPattern = regexp.MustCompile(`(ASVS-5\.0-\d+\.\d+\.\d+|A\d{2}:2021|API\d+:2023|ASI\d{2}:2026|AST\d{2})`)

func TestSecuritySkillsReferenced(t *testing.T) {
	skillsDir := filepath.Join("..", "..", "security", "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		t.Fatalf("read %s: %v", skillsDir, err)
	}
	runbook, err := os.ReadFile(filepath.Join("..", "..", "security", "runbook.md"))
	if err != nil {
		t.Fatalf("read runbook: %v", err)
	}
	agentSkill, err := os.ReadFile(filepath.Join("..", "..", ".agents", "skills", "appsec-pr-review", "SKILL.md"))
	if err != nil {
		t.Fatalf("read appsec-pr-review SKILL.md: %v", err)
	}

	var count int
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		count++
		name := entry.Name()
		if !strings.Contains(string(runbook), name) {
			t.Errorf("security/runbook.md does not reference %s", name)
		}
		if !strings.Contains(string(agentSkill), name) {
			t.Errorf(".agents/skills/appsec-pr-review/SKILL.md does not reference %s", name)
		}
	}
	if count == 0 {
		t.Fatalf("no skill markdown files found in %s", skillsDir)
	}
}

func TestAgentSkillNoStaleMarkers(t *testing.T) {
	path := filepath.Join("..", "..", ".agents", "skills", "appsec-pr-review", "SKILL.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	text := string(data)
	for _, stale := range []string{"(Go CLI only)", "(reviewer only)"} {
		if strings.Contains(text, stale) {
			t.Errorf("%s contains stale marker %q", path, stale)
		}
	}
}

func TestSkillDocsOfficialOWASPIDs(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "security", "skills", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no security skill markdown files matched")
	}
	tokens := 0
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for _, tok := range owaspTokenPattern.FindAllString(string(data), -1) {
			tokens++
			if !finding.IsOfficialID(tok) {
				t.Errorf("%s: unofficial OWASP/ASVS token %q", path, tok)
			}
		}
	}
	if tokens == 0 {
		t.Fatal("no OWASP/ASVS tokens matched in security/skills/*.md")
	}
}

func TestGoFilesSizeAndStdlibImports(t *testing.T) {
	fset := token.NewFileSet()
	checked := 0
	for _, root := range []string{filepath.Join("..", "..", "cmd"), filepath.Join("..", "..", "internal")} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}
			checked++
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if lines := countLines(src); lines > maxGoLines {
				t.Errorf("%s has %d lines (max %d)", path, lines, maxGoLines)
			}
			file, err := parser.ParseFile(fset, path, src, parser.ImportsOnly)
			if err != nil {
				t.Errorf("parse %s: %v", path, err)
				return nil
			}
			for _, imp := range file.Imports {
				pkg, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					t.Errorf("%s: bad import %s: %v", path, imp.Path.Value, err)
					continue
				}
				if !isAllowedImport(pkg) {
					t.Errorf("%s: non-stdlib import %q", path, pkg)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}
	if checked == 0 {
		t.Fatal("no non-test Go files checked")
	}
}

func countLines(src []byte) int {
	if len(src) == 0 {
		return 0
	}
	n := bytes.Count(src, []byte{'\n'})
	if src[len(src)-1] != '\n' {
		n++
	}
	return n
}

func isAllowedImport(pkg string) bool {
	if pkg == "github.com/tiagovilasboas/ai-code-review" || strings.HasPrefix(pkg, modulePrefix) {
		return true
	}
	first, _, _ := strings.Cut(pkg, "/")
	return !strings.Contains(first, ".")
}

func TestSitePagesInSync(t *testing.T) {
	t.Run("skills_in_agents_pages", func(t *testing.T) {
		skillsDir := filepath.Join("..", "..", "security", "skills")
		entries, err := os.ReadDir(skillsDir)
		if err != nil {
			t.Fatalf("read %s: %v", skillsDir, err)
		}

		agentPages := []string{
			filepath.Join("..", "..", "site", "docs", "agents.html"),
			filepath.Join("..", "..", "site", "en", "docs", "agents.html"),
		}
		pageContents := make(map[string]string, len(agentPages))
		for _, page := range agentPages {
			data, err := os.ReadFile(page)
			if err != nil {
				t.Fatalf("read %s: %v", page, err)
			}
			pageContents[page] = string(data)
		}

		skillCount := 0
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}
			skillCount++
			base := strings.TrimSuffix(entry.Name(), ".md")
			for _, page := range agentPages {
				if !strings.Contains(pageContents[page], base) {
					t.Errorf("%s does not reference skill %q", page, base)
				}
			}
		}
		if skillCount == 0 {
			t.Fatalf("no skill markdown files found in %s", skillsDir)
		}
	})

	t.Run("no_stale_references", func(t *testing.T) {
		siteRoot := filepath.Join("..", "..", "site")
		staleMarkers := []string{"Go 1.27", "go 1.27", "1.27+", "cmd/review@main"}
		htmlCount := 0

		err := filepath.WalkDir(siteRoot, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".html") {
				return nil
			}
			htmlCount++
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			text := string(data)
			for _, stale := range staleMarkers {
				if strings.Contains(text, stale) {
					t.Errorf("%s contains stale marker %q", path, stale)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", siteRoot, err)
		}
		if htmlCount == 0 {
			t.Fatalf("no HTML files found under %s", siteRoot)
		}
	})

	t.Run("rules_pages_have_new_ids", func(t *testing.T) {
		rulesPages := []string{
			filepath.Join("..", "..", "site", "docs", "rules.html"),
			filepath.Join("..", "..", "site", "en", "docs", "rules.html"),
		}
		requiredIDs := []string{
			"CWE-347",
			"CWE-295",
			"CWE-502",
			"CWE-601",
			"ASVS-5.0-9.1.1",
			"ASVS-5.0-12.3.2",
			"ASVS-5.0-1.5.2",
			"ASVS-5.0-3.7.2",
		}

		for _, page := range rulesPages {
			data, err := os.ReadFile(page)
			if err != nil {
				t.Fatalf("read %s: %v", page, err)
			}
			text := string(data)
			for _, id := range requiredIDs {
				if !strings.Contains(text, id) {
					t.Errorf("%s missing required ID %q", page, id)
				}
			}
		}
	})
}
