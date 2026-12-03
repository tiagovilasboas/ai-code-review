package rules

import (
	"testing"

	"github.com/tiagovilasboas/ai-code-review/internal/finding"
)

func TestAuthNTokenJWTFires(t *testing.T) {
	runRuleCases(t, AuthNToken, finding.AuthNToken, "CWE-347", []ruleCase{
		{"js algorithms none", mkFile("src/auth/jwt.ts",
			`+  return jwt.verify(token, pubKey, { algorithms: ['HS256', 'none'] });`,
		), []int{1}, finding.High},
		{"js alg none in jose context", mkFile("src/auth/token.js",
			`+  const jwt = await new jose.SignJWT(claims)`,
			`+    .setProtectedHeader({ alg: 'none' });`,
		), []int{2}, finding.High},
		{"js verify false in jwt context", mkFile("src/auth/verify.ts",
			`+  const payload = jwt.verify(token, secret, { verify: false });`,
		), []int{1}, finding.High},
		{"python jwt.decode verify=False", mkFile("app/auth.py",
			`+    claims = jwt.decode(token, verify=False)`,
		), []int{1}, finding.High},
		{"python jwt.decode multiline verify=False", mkFile("app/auth.py",
			`     claims = jwt.decode(`,
			`         token,`,
			`+        verify=False,`,
			`     )`,
		), []int{3}, finding.High},
		{"python jwt.decode verify_signature False", mkFile("app/auth.py",
			`+    claims = jwt.decode(token, options={"verify_signature": False})`,
		), []int{1}, finding.High},
		{"go jwt.ParseUnverified", mkFile("internal/auth/jwt.go",
			`+	tok, _, err := jwt.NewParser().ParseUnverified(raw, jwt.MapClaims{})`,
		), []int{1}, finding.High},
		{"java SignatureAlgorithm.NONE", mkFile("src/main/java/Auth.java",
			`+        return Jwts.builder().setSubject(sub).signWith(SignatureAlgorithm.NONE).compact();`,
		), []int{1}, finding.High},
	})
}

func TestAuthNTokenCookiesFire(t *testing.T) {
	t.Run("cookie httpOnly false", func(t *testing.T) {
		f := mkFile("src/routes/login.ts",
			`+  res.cookie("sid", token, { httpOnly: false, secure: true });`,
		)
		got := AuthNToken(f)
		if len(got) != 1 {
			t.Fatalf("want 1 finding, got %+v", got)
		}
		if got[0].CWE != "CWE-1004" || got[0].Severity != finding.Medium || got[0].Action != finding.Review {
			t.Fatalf("unexpected finding: %+v", got[0])
		}
		if len(got[0].OWASP) != 2 || got[0].OWASP[0] != "A07:2021" || got[0].OWASP[1] != "ASVS-5.0-3.3.4" {
			t.Fatalf("unexpected owasp: %v", got[0].OWASP)
		}
	})

	t.Run("cookie secure false", func(t *testing.T) {
		f := mkFile("src/routes/login.ts",
			`+  res.cookie("sid", token, { httpOnly: true, secure: false });`,
		)
		got := AuthNToken(f)
		if len(got) != 1 {
			t.Fatalf("want 1 finding, got %+v", got)
		}
		if got[0].CWE != "CWE-614" || got[0].Severity != finding.Medium || got[0].Action != finding.Review {
			t.Fatalf("unexpected finding: %+v", got[0])
		}
		if len(got[0].OWASP) != 2 || got[0].OWASP[0] != "A07:2021" || got[0].OWASP[1] != "ASVS-5.0-3.3.1" {
			t.Fatalf("unexpected owasp: %v", got[0].OWASP)
		}
	})

	t.Run("go SetCookie both insecure", func(t *testing.T) {
		f := mkFile("internal/auth/session.go",
			`+	http.SetCookie(w, &http.Cookie{`,
			`+		Name:     "sid",`,
			`+		HttpOnly: false,`,
			`+		Secure:   false,`,
			`+	})`,
		)
		got := AuthNToken(f)
		if len(got) != 2 {
			t.Fatalf("want 2 findings, got %+v", got)
		}
		if got[0].CWE != "CWE-1004" || got[0].Line != 3 {
			t.Fatalf("first finding = %+v", got[0])
		}
		if got[1].CWE != "CWE-614" || got[1].Line != 4 {
			t.Fatalf("second finding = %+v", got[1])
		}
	})

	t.Run("django and flask cookie settings", func(t *testing.T) {
		f := mkFile("app/settings.py",
			`+SESSION_COOKIE_HTTPONLY = False`,
			`+SESSION_COOKIE_SECURE = False`,
			`+resp.set_cookie("sid", val, httponly=False, secure=False)`,
		)
		got := AuthNToken(f)
		if len(got) != 4 {
			t.Fatalf("want 4 findings, got %+v", got)
		}
	})

	t.Run("java servlet cookie", func(t *testing.T) {
		f := mkFile("src/main/java/LoginServlet.java",
			`+        Cookie c = new Cookie("sid", token);`,
			`+        c.setHttpOnly(false);`,
			`+        c.setSecure(false);`,
		)
		got := AuthNToken(f)
		if len(got) != 2 || got[0].CWE != "CWE-1004" || got[1].CWE != "CWE-614" {
			t.Fatalf("got %+v", got)
		}
	})
}

func TestAuthNTokenTrueNegatives(t *testing.T) {
	cases := []struct {
		name string
		file ruleCase
	}{
		{"benign jwt.decode to inspect exp", ruleCase{file: mkFile("src/auth/jwt.ts",
			`+  const decoded = jwt.decode(token);`,
			`+  if (decoded.exp < Date.now() / 1000) throw new Error("expired");`,
		)}},
		{"alg none outside jwt context", ruleCase{file: mkFile("src/compress/config.ts",
			`+  const opts = { alg: 'none', level: 0 };`,
		)}},
		{"safe jwt algorithms and verify", ruleCase{file: mkFile("app/auth.py",
			`+    claims = jwt.decode(token, key, algorithms=["RS256"])`,
			`+    claims2 = jwt.decode(token, options={"verify_signature": True})`,
		)}},
		{"safe cookie flags", ruleCase{file: mkFile("src/routes/login.ts",
			`+  res.cookie("sid", token, { httpOnly: true, secure: true });`,
		)}},
		{"non-cookie secure false", ruleCase{file: mkFile("src/config/redis.ts",
			`+  const redisCfg = { host: "localhost", secure: false };`,
		)}},
		{"cookie outside 5 line window", ruleCase{file: mkFile("src/config/app.ts",
			`   const cookieName = "sid";`,
			`   const a = 1;`,
			`   const b = 2;`,
			`   const c = 3;`,
			`   const d = 4;`,
			`   const e = 5;`,
			`+  const ftp = { secure: false };`,
		)}},
		{"comments ignored", ruleCase{file: mkFile("src/auth/jwt.ts",
			`+  // jwt.verify(token, pub, { algorithms: ['none'] })`,
			`+  // res.cookie("sid", t, { httpOnly: false, secure: false })`,
		)}},
		{"context lines ignored", ruleCase{file: mkFile("src/auth/jwt.ts",
			`   jwt.verify(token, pub, { algorithms: ['none'] });`,
		)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := AuthNToken(tc.file.file); len(got) != 0 {
				t.Fatalf("want 0 findings, got %+v", got)
			}
		})
	}
}

func TestInsecureTLSFires(t *testing.T) {
	runRuleCases(t, InsecureTLS, finding.InsecureTLS, "CWE-295", []ruleCase{
		{"go InsecureSkipVerify", mkFile("internal/http/client.go",
			`+	tr := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}`,
		), []int{1}, finding.High},
		{"js rejectUnauthorized false", mkFile("src/client.ts",
			`+  const agent = new https.Agent({ rejectUnauthorized: false });`,
		), []int{1}, finding.High},
		{"js NODE_TLS_REJECT_UNAUTHORIZED 0", mkFile("src/index.js",
			`+  process.env.NODE_TLS_REJECT_UNAUTHORIZED = "0";`,
		), []int{1}, finding.High},
		{"env NODE_TLS_REJECT_UNAUTHORIZED 0", mkFile(".env",
			`+NODE_TLS_REJECT_UNAUTHORIZED='0'`,
		), []int{1}, finding.High},
		{"python requests verify=False", mkFile("app/client.py",
			`+    r = requests.get(url, verify=False)`,
		), []int{1}, finding.High},
		{"python httpx multiline verify=False", mkFile("app/client.py",
			`     client = httpx.Client(`,
			`+        verify=False,`,
			`     )`,
		), []int{2}, finding.High},
		{"python ssl._create_unverified_context", mkFile("app/client.py",
			`+    ctx = ssl._create_unverified_context()`,
		), []int{1}, finding.High},
		{"python verify_mode CERT_NONE", mkFile("app/client.py",
			`+    ctx.verify_mode = ssl.CERT_NONE`,
		), []int{1}, finding.High},
		{"php curl verifypeer false", mkFile("src/Client.php",
			`+curl_setopt($ch, CURLOPT_SSL_VERIFYPEER, false);`,
			`+$opts = [CURLOPT_SSL_VERIFYPEER => 0];`,
		), []int{2}, finding.High},
		{"php guzzle verify false", mkFile("src/Client.php",
			`+$res = $client->get($url, ['verify' => false]);`,
		), []int{1}, finding.High},
		{"java NoopHostnameVerifier", mkFile("src/main/java/HttpCfg.java",
			`+        builder.setSSLHostnameVerifier(NoopHostnameVerifier.INSTANCE);`,
		), []int{1}, finding.High},
		{"java lambda hostname verifier true", mkFile("src/main/java/HttpCfg.java",
			`+        conn.setHostnameVerifier((hostname, session) -> true);`,
		), []int{1}, finding.High},
	})
}

func TestInsecureTLSTrueNegatives(t *testing.T) {
	runRuleCases(t, InsecureTLS, finding.InsecureTLS, "CWE-295", []ruleCase{
		{"go InsecureSkipVerify false", mkFile("internal/http/client.go",
			`+	tr := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: false}}`,
		), nil, ""},
		{"js rejectUnauthorized true", mkFile("src/client.ts",
			`+  const agent = new https.Agent({ rejectUnauthorized: true });`,
		), nil, ""},
		{"python requests verify=True", mkFile("app/client.py",
			`+    r = requests.get(url, verify=True)`,
		), nil, ""},
		{"python verify=False non-HTTP", mkFile("app/validate.py",
			`+    schema.validate(payload, verify=False)`,
		), nil, ""},
		{"python jwt.decode verify=False is not TLS", mkFile("app/auth.py",
			`+    import http`,
			`+    claims = jwt.decode(token, verify=False)`,
		), nil, ""},
		{"php guzzle verify true", mkFile("src/Client.php",
			`+$res = $client->get($url, ['verify' => true]);`,
		), nil, ""},
		{"comments ignored", mkFile("internal/http/client.go",
			`+	// InsecureSkipVerify: true`,
		), nil, ""},
		{"context lines ignored", mkFile("internal/http/client.go",
			` 	tr := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}`,
		), nil, ""},
	})
}
