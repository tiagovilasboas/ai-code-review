package rules

import (
	"regexp"
	"strings"

	"github.com/tiagovilasboas/ai-code-review/internal/diff"
	"github.com/tiagovilasboas/ai-code-review/internal/finding"
)

type deserSink struct {
	lang       lang
	re         *regexp.Regexp
	safeInCall *regexp.Regexp
}

var deserSinks = []deserSink{
	{langPython, regexp.MustCompile(`\b(?:c?[Pp]ickle\.(?:loads|load)|marshal\.(?:loads|load)|yaml\.unsafe_load)\s*\(`), nil},
	{langPython, regexp.MustCompile(`\byaml\.load\s*\(`), regexp.MustCompile(`\bC?SafeLoader\b`)},
	{langPHP, regexp.MustCompile(`(?:^|[^\w$>:])unserialize\s*\(`), regexp.MustCompile(`(?i)allowed_classes["']?\s*=>\s*false`)},
	{langJava, regexp.MustCompile(`\bnew\s+(?:ObjectInputStream|XMLDecoder)\s*\(`), nil},
	{langJS, regexp.MustCompile(`\b(?:serialize|nodeSerialize)\.unserialize\s*\(`), nil},
}

type redirectSink struct {
	lang lang
	re   *regexp.Regexp
	args pathArgs
}

var redirectSinks = []redirectSink{
	{langJS, regexp.MustCompile(`\b(?:res|reply)\.redirect\s*\(`), allArgs},
	{langJS, regexp.MustCompile(`\bNextResponse\.redirect\s*\(`), firstArg},
	{langPython, regexp.MustCompile(`(?:^|[^\w.])redirect\s*\(|\b(?:HttpResponseRedirect|RedirectResponse)\s*\(`), firstArg},
	{langGo, regexp.MustCompile(`\bhttp\.Redirect\s*\(`), thirdArg},
	{langJava, regexp.MustCompile(`\.sendRedirect\s*\(`), firstArg},
	{langPHP, regexp.MustCompile(`\bheader\s*\(\s*["'](?i:location):`), firstArg},
	{langPHP, regexp.MustCompile(`\bredirect\s*\(\s*\)->away\s*\(`), firstArg},
	{langPHP, regexp.MustCompile(`\bredirect\s*\(`), firstArg},
}

var (
	javaSpringRedirect = regexp.MustCompile(`\breturn\s+"redirect:"\s*\+\s*([^;]+)`)
	pyLitPrefix        = regexp.MustCompile(`^(?:[bBrRuU]{1,2})(["'])`)
	redirectFixedPath  = regexp.MustCompile("^[\"`']/[A-Za-z0-9_.-]")
	redirectGuardNamed = regexp.MustCompile(`(?i)\b(?:url_has_allowed_host_and_scheme|is_safe_url)\s*\(|\b(?:ALLOWED_HOSTS|allowed_?hosts|allowedHosts|allowed_?domains|allowedDomains|allowed_?origins|allowedOrigins)\b`)
	redirectParseCall  = regexp.MustCompile(`\b(?:url\.Parse|new\s+URL|urlparse|parse_url|URI\.create|new\s+URI)\s*\(`)
	redirectHostCheck  = regexp.MustCompile(`\.(?:Host|Hostname|Scheme|IsAbs|host|hostname|protocol|origin|netloc|scheme|getHost)\b|\bPHP_URL_HOST\b`)
	singleSlashPrefix  = regexp.MustCompile(`(?:\.startsWith|\.startswith|\bstrings\.HasPrefix|\bstr_starts_with)\s*\([^)]*["']/["']`)
	doubleSlashPrefix  = regexp.MustCompile(`(?:\.startsWith|\.startswith|\bstrings\.HasPrefix|\bstr_starts_with)\s*\([^)]*["']//["']`)
)

// InsecureDeserialize flags unsafe object deserialization sinks (CWE-502).
// Literal-only arguments are ignored; request-tainted inputs escalate to High.
func InsecureDeserialize(f diff.File) []finding.Finding {
	lg := langOf(f.Path)
	if lg == langOther {
		return nil
	}
	php := lg == langPHP
	tainted := taintedNames(f.Lines, php)
	safe := allowlistedValues(f.Lines)
	var out []finding.Finding
	for i, l := range f.Lines {
		if l.Kind != diff.Added || IsCommentLine(l.Text) {
			continue
		}
		arg, ok := deserArg(f.Lines, i, lg)
		if !ok || isLiteralDeserArg(arg, lg) {
			continue
		}
		sev := finding.Medium
		if reachesRequest(maskAllowlisted(arg, safe), tainted, php) {
			sev = finding.High
		}
		out = add(out, finding.Input{
			Title:    "Unsafe deserialization of untrusted data",
			Class:    finding.InsecureDeserialize,
			Path:     f.Path,
			Line:     l.Line,
			CWE:      "CWE-502",
			OWASP:    finding.LabelsFor(finding.InsecureDeserialize),
			Severity: sev,
		})
	}
	return out
}

// OpenRedirect flags HTTP redirects whose target comes from request input
// without a visible host allowlist or relative-path guard in the hunk (CWE-601).
func OpenRedirect(f diff.File) []finding.Finding {
	lg := langOf(f.Path)
	if lg == langOther {
		return nil
	}
	php := lg == langPHP
	tainted := taintedNames(f.Lines, php)
	safe := allowlistedValues(f.Lines)
	var out []finding.Finding
	for i, l := range f.Lines {
		if l.Kind != diff.Added || IsCommentLine(l.Text) {
			continue
		}
		target, ok := redirectTargetArg(f.Lines, i, lg)
		if !ok || redirectFixedTarget(target) {
			continue
		}
		if !reachesRequest(maskAllowlisted(target, safe), tainted, php) {
			continue
		}
		if redirectGuarded(guardScope(f.Lines, i, lg)) {
			continue
		}
		out = add(out, finding.Input{
			Title:    "Redirect target from request input",
			Class:    finding.OpenRedirect,
			Path:     f.Path,
			Line:     l.Line,
			CWE:      "CWE-601",
			OWASP:    finding.LabelsFor(finding.OpenRedirect),
			Severity: finding.Medium,
		})
	}
	return out
}

func deserArg(lines []diff.Line, index int, lg lang) (string, bool) {
	text := lines[index].Text
	for _, s := range deserSinks {
		loc := s.re.FindStringIndex(text)
		if s.lang != lg || loc == nil {
			continue
		}
		call := callFrom(lines, index, loc[0])
		if s.safeInCall != nil && s.safeInCall.MatchString(call) {
			return "", false
		}
		args := callArgs(call, loc[1]-1-loc[0])
		if len(args) == 0 {
			return "", false
		}
		return args[0], true
	}
	return "", false
}

func isLiteralDeserArg(arg string, lg lang) bool {
	t := strings.TrimSpace(arg)
	if lg == langPython {
		t = pyLitPrefix.ReplaceAllString(t, `$1`)
	}
	return IsStringLiteral(t)
}

func redirectTargetArg(lines []diff.Line, index int, lg lang) (string, bool) {
	text := lines[index].Text
	if lg == langJava {
		if m := javaSpringRedirect.FindStringSubmatch(text); m != nil {
			return strings.TrimSpace(m[1]), true
		}
	}
	for _, s := range redirectSinks {
		loc := s.re.FindStringIndex(text)
		if s.lang != lg || loc == nil {
			continue
		}
		openOffset := strings.LastIndexByte(text[loc[0]:loc[1]], '(')
		if openOffset < 0 {
			continue
		}
		call := callFrom(lines, index, loc[0])
		args := callArgs(call, openOffset)
		switch {
		case len(args) == 0:
			continue
		case s.args == allArgs:
			return strings.Join(args, ","), true
		case s.args == thirdArg && len(args) >= 3:
			return args[2], true
		case s.args == firstArg:
			return args[0], true
		}
	}
	return "", false
}

func redirectFixedTarget(arg string) bool {
	t := strings.TrimSpace(arg)
	return ssrfFixedHost.MatchString(t) || redirectFixedPath.MatchString(t)
}

func redirectGuarded(hunk []diff.Line) bool {
	var hasSingleSlash, hasDoubleSlash, hasParse, hasHostCheck bool
	for _, l := range hunk {
		if IsCommentLine(l.Text) {
			continue
		}
		if redirectGuardNamed.MatchString(l.Text) || ssrfAllowCheck.MatchString(l.Text) {
			return true
		}
		hasSingleSlash = hasSingleSlash || singleSlashPrefix.MatchString(l.Text)
		hasDoubleSlash = hasDoubleSlash || doubleSlashPrefix.MatchString(l.Text)
		hasParse = hasParse || redirectParseCall.MatchString(l.Text)
		hasHostCheck = hasHostCheck || redirectHostCheck.MatchString(l.Text)
	}
	return (hasSingleSlash && hasDoubleSlash) || (hasParse && hasHostCheck)
}
