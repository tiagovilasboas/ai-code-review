package rules

import (
	"regexp"

	"github.com/tiagovilasboas/ai-code-review/internal/diff"
	"github.com/tiagovilasboas/ai-code-review/internal/finding"
)

var (
	jwtContext          = regexp.MustCompile(`(?i)\b(?:jwt|jose|jsonwebtoken|jws|jwe|signjwt|jwtverify|decodejwt|token)\b|["']typ["']\s*:\s*["']JWT["']`)
	jwtAlgListNone      = regexp.MustCompile(`\balgorithms\s*:\s*\[[^\]]*["'](?i:none)["']`)
	jwtAlgNone          = regexp.MustCompile(`["']?alg["']?\s*:\s*["'](?i:none)["']`)
	jwtVerifyKeyFalse   = regexp.MustCompile(`\bverify\s*:\s*(?i:false)\b`)
	jwtVerifySigFalse   = regexp.MustCompile(`["']verify_signature["']\s*:\s*(?i:false)\b`)
	jwtDecodeRe         = regexp.MustCompile(`\bjwt\.decode\s*\(`)
	jwtVerifyArgFalse   = regexp.MustCompile(`\bverify\s*=\s*(?i:false)\b`)
	jwtParseUnverified  = regexp.MustCompile(`\.ParseUnverified\s*\(`)
	jwtJavaSigNone      = regexp.MustCompile(`\bSignatureAlgorithm\.NONE\b`)
	cookieContext       = regexp.MustCompile(`(?i)cookie`)
	cookieHTTPOnlyFalse = regexp.MustCompile(`(?i)(?:\bhttp_?only|SESSION_COOKIE_HTTPONLY|CSRF_COOKIE_HTTPONLY)\s*[:=]\s*false\b|\.setHttpOnly\s*\(\s*false\s*\)`)
	cookieSecureFalse   = regexp.MustCompile(`(?i)(?:\bsecure|SESSION_COOKIE_SECURE|CSRF_COOKIE_SECURE)\s*[:=]\s*false\b|\.setSecure\s*\(\s*false\s*\)`)

	tlsGoSkipVerify    = regexp.MustCompile(`\bInsecureSkipVerify\s*:\s*true\b`)
	tlsJSRejectUnauth  = regexp.MustCompile(`\brejectUnauthorized\s*:\s*false\b`)
	tlsNodeEnvDisable  = regexp.MustCompile(`\bNODE_TLS_REJECT_UNAUTHORIZED\s*=\s*["']0["']`)
	tlsPyVerifyFalse   = regexp.MustCompile(`\bverify\s*=\s*False\b`)
	tlsPyContext       = regexp.MustCompile(`requests\.|httpx\.|Session\(|Client\(|(?i)\bssl\b|(?i)\bhttp\b`)
	tlsPyUnverifiedCtx = regexp.MustCompile(`\bssl\._create_unverified_context\s*\(`)
	tlsPyCertNone      = regexp.MustCompile(`\.verify_mode\s*=\s*ssl\.CERT_NONE\b`)
	tlsPHPCurlPeer     = regexp.MustCompile(`\bCURLOPT_SSL_VERIFYPEER\s*=>\s*(?i:false|0)\b`)
	tlsPHPVerifyFalse  = regexp.MustCompile(`["']verify["']\s*=>\s*(?i:false)\b`)
	tlsJavaNoopHost    = regexp.MustCompile(`\bNoopHostnameVerifier\.INSTANCE\b`)
	tlsJavaTrueHost    = regexp.MustCompile(`\bsetHostnameVerifier\s*\((?:[^()]|\([^)]*\))*->\s*(?:\{\s*return\s+)?true\b`)
)

// AuthNToken flags JWT signature verification bypasses (CWE-347) and cookies
// explicitly created without HttpOnly (CWE-1004) or Secure (CWE-614).
func AuthNToken(f diff.File) []finding.Finding {
	var out []finding.Finding
	for i, l := range f.Lines {
		if l.Kind != diff.Added || IsCommentLine(l.Text) {
			continue
		}
		if hasJWTBypass(f.Lines, i) {
			out = add(out, finding.Input{
				Title:    "JWT signature verification bypassed",
				Class:    finding.AuthNToken,
				Path:     f.Path,
				Line:     l.Line,
				CWE:      "CWE-347",
				OWASP:    finding.LabelsFor(finding.AuthNToken),
				Severity: finding.High,
			})
		}
		if !hasWindowContext(f.Lines, i, 5, cookieContext) {
			continue
		}
		if cookieHTTPOnlyFalse.MatchString(l.Text) {
			out = add(out, finding.Input{
				Title:    "Cookie set without HttpOnly flag",
				Class:    finding.AuthNToken,
				Path:     f.Path,
				Line:     l.Line,
				CWE:      "CWE-1004",
				OWASP:    []string{"A07:2021", "ASVS-5.0-3.3.4"},
				Severity: finding.Medium,
			})
		}
		if cookieSecureFalse.MatchString(l.Text) {
			out = add(out, finding.Input{
				Title:    "Cookie set without Secure flag",
				Class:    finding.AuthNToken,
				Path:     f.Path,
				Line:     l.Line,
				CWE:      "CWE-614",
				OWASP:    []string{"A07:2021", "ASVS-5.0-3.3.1"},
				Severity: finding.Medium,
			})
		}
	}
	return out
}

// InsecureTLS flags explicit disabling of TLS certificate or hostname
// verification across Go, JS/TS, Python, PHP and Java/Kotlin (CWE-295).
func InsecureTLS(f diff.File) []finding.Finding {
	lg := langOf(f.Path)
	var out []finding.Finding
	for i, l := range f.Lines {
		if l.Kind != diff.Added || IsCommentLine(l.Text) {
			continue
		}
		if isInsecureTLSLine(f.Lines, i, lg) {
			out = add(out, finding.Input{
				Title:    "TLS certificate verification disabled",
				Class:    finding.InsecureTLS,
				Path:     f.Path,
				Line:     l.Line,
				CWE:      "CWE-295",
				OWASP:    finding.LabelsFor(finding.InsecureTLS),
				Severity: finding.High,
			})
		}
	}
	return out
}

func hasJWTBypass(lines []diff.Line, idx int) bool {
	text := lines[idx].Text
	if jwtAlgListNone.MatchString(text) || jwtVerifySigFalse.MatchString(text) ||
		jwtParseUnverified.MatchString(text) || jwtJavaSigNone.MatchString(text) {
		return true
	}
	if (jwtAlgNone.MatchString(text) || jwtVerifyKeyFalse.MatchString(text)) &&
		anyLineMatches(hunkAround(lines, idx), jwtContext) {
		return true
	}
	if jwtVerifyArgFalse.MatchString(text) && hasPrecedingContext(lines, idx, 5, jwtDecodeRe) {
		return true
	}
	return false
}

func hasPrecedingContext(lines []diff.Line, idx, lookback int, re *regexp.Regexp) bool {
	baseLine := lines[idx].Line
	lo := max(0, idx-lookback)
	for j := idx; j >= lo; j-- {
		if baseLine-lines[j].Line > lookback {
			break
		}
		if !IsCommentLine(lines[j].Text) && re.MatchString(lines[j].Text) {
			return true
		}
	}
	return false
}

func isInsecureTLSLine(lines []diff.Line, idx int, lg lang) bool {
	text := lines[idx].Text
	switch lg {
	case langGo:
		return tlsGoSkipVerify.MatchString(text)
	case langJS:
		return tlsJSRejectUnauth.MatchString(text) || tlsNodeEnvDisable.MatchString(text)
	case langPython:
		if tlsPyUnverifiedCtx.MatchString(text) || tlsPyCertNone.MatchString(text) {
			return true
		}
		return tlsPyVerifyFalse.MatchString(text) &&
			!jwtDecodeRe.MatchString(text) &&
			hasWindowContext(lines, idx, 2, tlsPyContext)
	case langPHP:
		return tlsPHPCurlPeer.MatchString(text) || tlsPHPVerifyFalse.MatchString(text)
	case langJava, langKotlin:
		return tlsJavaNoopHost.MatchString(text) || tlsJavaTrueHost.MatchString(text)
	default:
		return tlsNodeEnvDisable.MatchString(text)
	}
}

func hasWindowContext(lines []diff.Line, idx, radius int, re *regexp.Regexp) bool {
	baseLine := lines[idx].Line
	lo := max(0, idx-radius)
	hi := min(len(lines)-1, idx+radius)
	for j := lo; j <= hi; j++ {
		if d := lines[j].Line - baseLine; d < -radius || d > radius {
			continue
		}
		if !IsCommentLine(lines[j].Text) && re.MatchString(lines[j].Text) {
			return true
		}
	}
	return false
}
