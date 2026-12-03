package finding

// Official OWASP identifiers only. Do not add an ID that is not in a cited source.
// Sources: OWASP Top 10:2021, API Security Top 10:2023, ASVS 5.0.0,
// Top 10 for Agentic Applications 2026 (ASI), Agentic Skills Top 10 (AST).
var officialIDs = map[string]bool{
	// OWASP Top 10:2021
	"A01:2021": true, "A02:2021": true, "A03:2021": true, "A04:2021": true, "A05:2021": true,
	"A06:2021": true, "A07:2021": true, "A08:2021": true, "A09:2021": true, "A10:2021": true,

	// OWASP API Security Top 10:2023
	"API1:2023": true, "API2:2023": true, "API3:2023": true, "API4:2023": true, "API5:2023": true,
	"API6:2023": true, "API7:2023": true, "API8:2023": true, "API9:2023": true, "API10:2023": true,

	// OWASP ASVS 5.0.0 verified IDs
	"ASVS-5.0-1.2.4": true, "ASVS-5.0-1.2.5": true, "ASVS-5.0-1.3.1": true,
	"ASVS-5.0-1.3.6": true, "ASVS-5.0-1.5.2": true, "ASVS-5.0-3.3.1": true,
	"ASVS-5.0-3.3.4": true, "ASVS-5.0-3.4.2": true, "ASVS-5.0-3.7.2": true,
	"ASVS-5.0-5.3.2": true, "ASVS-5.0-8.2.2": true, "ASVS-5.0-9.1.1": true,
	"ASVS-5.0-9.1.2": true, "ASVS-5.0-12.3.2": true, "ASVS-5.0-13.3.1": true,
	"ASVS-5.0-15.1.2": true, "ASVS-5.0-15.2.4": true,

	// OWASP Top 10 for Agentic Applications 2026
	"ASI01:2026": true, "ASI02:2026": true, "ASI03:2026": true, "ASI04:2026": true, "ASI05:2026": true,
	"ASI06:2026": true, "ASI07:2026": true, "ASI08:2026": true, "ASI09:2026": true, "ASI10:2026": true,

	// OWASP Agentic Skills Top 10
	"AST01": true, "AST02": true, "AST03": true, "AST04": true, "AST05": true,
	"AST06": true, "AST07": true, "AST08": true, "AST09": true, "AST10": true,
}

// IsOfficialID reports whether id is in the verified OWASP allowlist.
func IsOfficialID(id string) bool { return officialIDs[id] }

// labels are the IDs the CLI may print per class. Agentic posture IDs live on skill docs.
var labels = map[Class][]string{
	AuthZ:           {"A01:2021", "API1:2023", "ASVS-5.0-8.2.2"},
	Secret:          {"A02:2021", "ASVS-5.0-13.3.1"},
	CORS:            {"A05:2021", "ASVS-5.0-3.4.2"},
	XSS:             {"A03:2021", "ASVS-5.0-1.3.1"},
	SSRF:            {"A10:2021", "ASVS-5.0-1.3.6"},
	InstallScript:   {"A08:2021", "ASVS-5.0-15.2.4"},
	RegistryHost:    {"A08:2021", "ASVS-5.0-15.2.4"},
	UnpinnedAction:  {"A08:2021", "ASVS-5.0-15.2.4"},
	LockfileRewrite: {"A06:2021", "ASVS-5.0-15.1.2"},
	UntrustedDiff:   {"ASI01:2026", "AST05"},
	// ASVS 5.0.0 V1.2.4 (parameterized queries) and V1.2.5 (OS command injection).
	SQLInjection: {"A03:2021", "ASVS-5.0-1.2.4"},
	CmdInjection: {"A03:2021", "ASVS-5.0-1.2.5"},
	// Top 10:2021 maps CWE-22 to A01 (Broken Access Control), not A03.
	// ASVS 5.0.0 V5.3.2: file paths from user input need strict validation.
	PathTraversal: {"A01:2021", "ASVS-5.0-5.3.2"},
	// Edge protections weakened in config-as-code (wrangler, Terraform, Worker code).
	// Rules add A01, A02 or API4 per finding where the specific weakness maps there.
	CloudflareConfig:    {"A05:2021"},
	AuthNToken:          {"A07:2021", "API2:2023", "ASVS-5.0-9.1.1", "ASVS-5.0-9.1.2"},
	InsecureTLS:         {"A02:2021", "A05:2021", "ASVS-5.0-12.3.2"},
	InsecureDeserialize: {"A08:2021", "ASVS-5.0-1.5.2"},
	OpenRedirect:        {"A01:2021", "ASVS-5.0-3.7.2"},
}

// LabelsFor returns a copy of the official IDs for a class, or nil if any is unofficial.
func LabelsFor(c Class) []string {
	ids := labels[c]
	if len(ids) == 0 || !allOfficial(ids) {
		return nil
	}
	return append([]string(nil), ids...)
}

func allOfficial(ids []string) bool {
	for _, id := range ids {
		if !IsOfficialID(id) {
			return false
		}
	}
	return true
}
