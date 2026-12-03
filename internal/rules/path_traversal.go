package rules

import (
	"regexp"
	"strings"

	"github.com/tiagovilasboas/ai-code-review/internal/diff"
	"github.com/tiagovilasboas/ai-code-review/internal/finding"
)

// pathArgs selects which call arguments carry the file path.
type pathArgs int

const (
	firstArg pathArgs = iota
	allArgs
	thirdArg
)

// fileSink is a call that reads, writes, serves or deletes a file by path.
type fileSink struct {
	lang lang
	re   *regexp.Regexp
	args pathArgs
}

var fileSinks = []fileSink{
	{langJS, regexp.MustCompile(`\b(?:fs|fsp|fsPromises|fs\.promises)\.(?:readFile|readFileSync|writeFile|writeFileSync|` +
		`appendFile|appendFileSync|createReadStream|createWriteStream|unlink|unlinkSync|rm|rmSync|` +
		`readdir|readdirSync|open|openSync)\s*\(`), firstArg},
	{langJS, regexp.MustCompile(`\bres\.(?:sendFile|download)\s*\(`), firstArg},
	{langPython, regexp.MustCompile(`(?:^|[^.\w])open\s*\(|\b(?:io|os)\.open\s*\(|\bos\.(?:remove|unlink)\s*\(|` +
		`\bsend_file\s*\(`), firstArg},
	{langPython, regexp.MustCompile(`\bshutil\.(?:copy|copyfile|move|rmtree)\s*\(`), allArgs},
	{langGo, regexp.MustCompile(`\b(?:os\.(?:Open|OpenFile|ReadFile|WriteFile|Create|Remove|RemoveAll)|` +
		`ioutil\.(?:ReadFile|WriteFile)|c\.File)\s*\(`), firstArg},
	{langGo, regexp.MustCompile(`\bhttp\.ServeFile\s*\(`), thirdArg},
	{langJava, regexp.MustCompile(`\bnew\s+(?:File|FileInputStream|FileOutputStream|FileReader|FileWriter|RandomAccessFile)\s*\(|` +
		`\b(?:Paths\.get|Path\.of)\s*\(`), allArgs},
	{langJava, regexp.MustCompile(`\bnew\s+(?:UrlResource|FileUrlResource|FileSystemResource|PathResource)\s*\(`), firstArg},
	{langJava, regexp.MustCompile(`\bFiles\.(?:readAllBytes|readString|readAllLines|lines|newInputStream|newOutputStream|` +
		`newBufferedReader|write|writeString|delete|deleteIfExists)\s*\(`), firstArg},
	{langPHP, regexp.MustCompile(`(?:^|[^\w$>:])(?:file_get_contents|file_put_contents|fopen|readfile|unlink|file|` +
		`include|include_once|require|require_once)\s*\(`), firstArg},
}

var (
	phpIncludeBare = regexp.MustCompile(`^\s*(?:include|require)(?:_once)?\s+([^;(][^;]*)`)
	// A path guard needs both a normalization and a base-directory prefix check,
	// or a basename that drops every directory part.
	pathNormalize = regexp.MustCompile(`\bpath\.(?:resolve|normalize)\s*\(|\bos\.path\.(?:realpath|abspath|normpath)\s*\(|` +
		`\.resolve\s*\(|\bfilepath\.(?:Clean|Abs|EvalSymlinks)\s*\(|\brealpath\s*\(|\.normalize\s*\(\)|` +
		`\.getCanonicalPath\s*\(|\.toRealPath\s*\(`)
	pathPrefix = regexp.MustCompile(`\.startsWith\s*\(|\.startswith\s*\(|\bstrings\.HasPrefix\s*\(|\bfilepath\.Rel\s*\(|` +
		`\.is_relative_to\s*\(|\bstr_starts_with\s*\(|\bstrpos\s*\([^)]*\)\s*[!=]==?\s*0|\bos\.path\.commonpath\s*\(`)
	pathBasename = regexp.MustCompile(`\bpath\.basename\s*\(|\bos\.path\.basename\s*\(|\bfilepath\.Base\s*\(|` +
		`(?:^|[^.\w])basename\s*\(|\bFilenameUtils\.getName\s*\(|\bsecure_filename\s*\(`)
	sendFileRoot = regexp.MustCompile(`\broot\s*:`)
)

// archiveMatcher pairs an archive-extraction hunk indicator with an entry-name
// source pattern for one language.
type archiveMatcher struct {
	ctx   *regexp.Regexp
	entry *regexp.Regexp
}

// archiveEntryInput matches archive entry names (Zip/Tar) when the enclosing
// hunk visibly operates on an archive reader/entry.
var archiveEntryInput = map[lang]archiveMatcher{
	langGo: {
		ctx:   regexp.MustCompile(`\b(?:[Zz]ip\w*|tar\b|tar[A-Z_]\w*|[Aa]rchive\w*|reader\.File)\b`),
		entry: regexp.MustCompile(`\b(?:header|hdr|entry|zf|zipFile|f)\.Name\b(?:\s*[^(]|$)`),
	},
	langJava: {
		ctx:   regexp.MustCompile(`\b(?:ZipEntry|TarArchiveEntry|ZipInputStream|TarArchiveInputStream)\b`),
		entry: regexp.MustCompile(`\b\w+\.getName\s*\(\s*\)`),
	},
	langPython: {
		ctx:   regexp.MustCompile(`\b(?:zipfile|tarfile|ZipFile|TarFile|ZipInfo|TarInfo)\b`),
		entry: regexp.MustCompile(`\b(?:member|info|tarinfo|zi)\.(?:filename|name)\b`),
	},
}

// PathTraversal flags file reads, writes and sends whose path visibly comes
// from request input or an archive entry with no normalization plus
// base-directory check (or basename) in the same hunk (CWE-22).
func PathTraversal(f diff.File) []finding.Finding {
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
		path, call, ok := filePathArg(f.Lines, i, lg)
		if !ok {
			continue
		}
		masked := maskAllowlisted(path, safe)
		fromReq := reachesRequest(masked, tainted, php)
		fromArchive := !fromReq && reachesArchivePath(f.Lines, i, lg, masked, tainted, php)
		if !fromReq && !fromArchive {
			continue
		}
		if sendFileRoot.MatchString(call) || pathGuarded(guardScope(f.Lines, i, lg)) {
			continue
		}
		title := "File path from request input"
		if fromArchive {
			title = "File path from archive entry"
		}
		out = add(out, finding.Input{
			Title:    title,
			Class:    finding.PathTraversal,
			Path:     f.Path,
			Line:     l.Line,
			CWE:      "CWE-22",
			OWASP:    finding.LabelsFor(finding.PathTraversal),
			Severity: finding.High,
		})
	}
	return out
}

// reachesArchivePath reports whether path carries an archive entry name (or a
// variable assigned from one in the same archive-extraction hunk).
func reachesArchivePath(lines []diff.Line, index int, lg lang, path string, baseTainted map[string]bool, php bool) bool {
	m, ok := archiveEntryInput[lg]
	if !ok {
		return false
	}
	hunk := hunkAround(lines, index)
	if !anyCodeMatches(hunk, m.ctx) {
		return false
	}
	archTainted := archiveTaintedNames(hunk, m.entry, baseTainted, php)
	return reachesArchiveEntry(path, m.entry, archTainted, php)
}

func anyCodeMatches(lines []diff.Line, re *regexp.Regexp) bool {
	for _, l := range lines {
		if !IsCommentLine(l.Text) && re.MatchString(l.Text) {
			return true
		}
	}
	return false
}

func archiveTaintedNames(hunk []diff.Line, entry *regexp.Regexp, baseTainted map[string]bool, php bool) map[string]bool {
	archTainted := map[string]bool{}
	for _, l := range hunk {
		if IsCommentLine(l.Text) {
			continue
		}
		a, ok := parseAssignment(l.Text)
		if !ok || recordLookup.MatchString(a.rhs) {
			continue
		}
		if reachesArchiveEntry(a.rhs, entry, archTainted, php) || reachesRequest(a.rhs, baseTainted, php) {
			for _, n := range a.names {
				archTainted[n] = true
			}
		}
	}
	return archTainted
}

func reachesArchiveEntry(text string, entry *regexp.Regexp, archTainted map[string]bool, php bool) bool {
	e := scanExpr(text, php)
	hay := e.code + " " + strings.Join(e.interps, " ")
	if entry.MatchString(hay) {
		return true
	}
	return mentionsAny(hay, archTainted)
}

// filePathArg returns the path argument(s) and the call text of the first
// file sink on lines[index].
func filePathArg(lines []diff.Line, index int, lg lang) (path, call string, ok bool) {
	text := lines[index].Text
	if lg == langPHP {
		if m := phpIncludeBare.FindStringSubmatch(text); m != nil {
			return m[1], m[1], true
		}
	}
	for _, s := range fileSinks {
		loc := s.re.FindStringIndex(text)
		if s.lang != lg || loc == nil {
			continue
		}
		call = callFrom(lines, index, loc[0])
		args := callArgs(call, loc[1]-1-loc[0])
		switch {
		case len(args) == 0:
			continue
		case s.args == allArgs:
			return strings.Join(args, ","), call, true
		case s.args == thirdArg && len(args) >= 3:
			return args[2], call, true
		case s.args == firstArg:
			return args[0], call, true
		}
	}
	return "", "", false
}

// guardScope is where a guard must sit: the enclosing function for brace
// languages, the whole contiguous hunk for Python. Both stop at the hunk.
func guardScope(lines []diff.Line, index int, lg lang) []diff.Line {
	if lg == langPython {
		return hunkAround(lines, index)
	}
	return enclosingHandler(lines, index)
}

// pathGuarded reports a visible guard in the hunk: normalization plus a
// base-directory prefix check, or a basename.
func pathGuarded(hunk []diff.Line) bool {
	if goContained(hunk) {
		return true
	}
	normalized, prefixed := false, false
	for _, l := range hunk {
		if IsCommentLine(l.Text) {
			continue
		}
		if pathBasename.MatchString(l.Text) {
			return true
		}
		normalized = normalized || pathNormalize.MatchString(l.Text)
		prefixed = prefixed || pathPrefix.MatchString(l.Text)
	}
	return normalized && prefixed
}
