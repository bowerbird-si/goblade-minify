package minify

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyntaxGuards(t *testing.T) {
	t.Run("protected HTML", func(t *testing.T) {
		source := `<div ignore--minify><img>  <pre>  a </pre><span> b </span></div><p title="a  b"> c </p>`
		want := `<div ignore--minify><img>  <pre>  a </pre><span> b </span></div><p title="a  b">c</p>`
		for _, policy := range []Policy{SafePolicy, PHPPolicy} {
			if got := MinifyHTML(source, HTMLOptions{Policy: policy, RemoveComments: true}); got != want {
				t.Errorf("policy %d: %q, want %q", policy, got, want)
			}
		}
	})
	t.Run("comment boundaries", func(t *testing.T) {
		long := "&#" + strings.Repeat("0", 90) + "65"
		for source, want := range map[string]string{
			"<<!-- x -->img>":                     "&lt;img>",
			"Hello <!-- x --!> world":             "Hello world",
			"Hello<!-- c -->\n<span>world</span>": "Hello <span>world</span>",
			long + "<!-- x -->6;":                 long + "<!---->6;",
		} {
			for _, policy := range []Policy{SafePolicy, PHPPolicy} {
				if got := MinifyHTML(source, HTMLOptions{Policy: policy, RemoveComments: true}); got != want {
					t.Errorf("policy %d: %q, want %q", policy, got, want)
				}
			}
		}
	})
	t.Run("stylesheet values", func(t *testing.T) {
		source := `a { --origin: 0 0; background: url(x/*y*/z.png); content: "0px #aabbcc"; transform-origin: 0 0 } a { font-family: 'serif' }`
		want := `a{--origin:0 0;background:url(x/*y*/z.png);content:"0px #aabbcc";transform-origin:0 0}a{font-family:'serif'}`
		if got := MinifyCSS(source, false); got != want {
			t.Errorf("%q, want %q", got, want)
		}
		nested := `a { --block: { color: #aabbcc; }; }`
		if got := MinifyCSS(nested, false); got != nested {
			t.Errorf("rewrote a nested custom value: %q", got)
		}
		if got := MinifyCSS(`a { width: calc(100% - 0px) }`, false); got != `a{width:calc(100% - 0px)}` {
			t.Errorf("rewrote a dimension in calc(): %q", got)
		}
	})
	t.Run("scripts", func(t *testing.T) {
		source := "let f = function() {}\nf()\nlet g = class {}\nnew g()\nvar re = /;}/;\nif (f);\na +/*x*/+b"
		want := "let f=function(){}\nf()\nlet g=class{}\nnew g()\nvar re=/;}/;if(f);a+ +b"
		if got := MinifyJS(source, false); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	})
	t.Run("document payloads", func(t *testing.T) {
		source := `<html><head><script type="application/json">  {"s": "a  b"}  </script><style type="text/plain"> a  b </style></head>
<body><div ignore--minify><script> let a = 1; </script></div><script>/* gone */</script><script ignore--minify>  let x = "a  b";  </script></body></html>`
		want := `<html><head><script type="application/json">  {"s": "a  b"}  </script><style type="text/plain"> a  b </style></head><body><div ignore--minify><script> let a = 1; </script></div><script></script><script ignore--minify>  let x = "a  b";  </script></body></html>`
		got, err := MinifyDocument(source, DefaultOptions())
		if err != nil || got != want {
			t.Errorf("%q, %v, want %q", got, err, want)
		}
	})
}

func TestResponseGuards(t *testing.T) {
	for _, name := range []string{"etag", "LAST-MODIFIED", "Content-Range", "Content-MD5", "Content-Digest", "Repr-Digest", "Digest", "Content-Disposition", "Trailer", "Transfer-Encoding"} {
		if Eligible(200, http.Header{name: {"value"}}) {
			t.Errorf("accepted %s", name)
		}
	}
	for _, status := range []int{100, 199, 204, 205, 206, 304} {
		if Eligible(status, nil) {
			t.Errorf("accepted status %d", status)
		}
	}
	for _, h := range []http.Header{
		{"Content-Type": {"text/htmlish"}}, {"Content-Encoding": {"gzip"}},
		{"Content-Security-Policy-Report-Only": {"default-src 'self'", "script-src 'SHA512-example'"}},
	} {
		if Eligible(200, h) {
			t.Errorf("accepted headers %v", h)
		}
	}
	if !Eligible(201, http.Header{"Content-Type": {" TEXT/HTML ; charset=utf-8"}, "Content-Encoding": {"IDENTITY"}}) {
		t.Fatal("declined eligible HTML")
	}
	source := `<html><head><meta http-equiv="Content-Security-Policy" content="script-src &#39;sha256-example&#39;" content="default-src 'self'"><script> let x = 1; </script></head><body> x </body></html>`
	if got, err := MinifyDocument(source, DefaultOptions()); err != nil || got != source {
		t.Fatalf("changed CSP-protected document: %q, %v", got, err)
	}
	for _, tc := range []struct {
		path, pattern string
		want          bool
	}{
		{"/", "*", true}, {"/a%2Fb/", "a/b", true}, {"/a%252Fb", "a/b", false},
		{"/admin", "/admin", false}, {"/a%FF", "*", false}, {"/prefix-x-middle-y-end", "prefix*middle*end", true},
	} {
		if got := Ignored(tc.path, []string{tc.pattern}); got != tc.want {
			t.Errorf("Ignored(%q,%q)=%t", tc.path, tc.pattern, got)
		}
	}
}

func TestBudgets(t *testing.T) {
	source := strings.Repeat("x ", defaultLimit/2+1)
	for name, actual := range map[string]string{
		"html": MinifyHTML(source, DefaultHTMLOptions()), "css": MinifyCSS(source, true), "js": MinifyJS(source, true),
	} {
		if actual != source {
			t.Errorf("%s crossed its input limit", name)
		}
	}
	page := "<html><head><script> let x = 1; </script></head><body>" + strings.Repeat("@", 96) + "</body></html>"
	options := DefaultOptions()
	options.MaxResponseBytes = len(page) - 1
	if actual, err := MinifyDocument(page, options); err != nil || actual != page {
		t.Fatal("response input limit")
	}
	options = DefaultOptions()
	options.Directives.Enabled = true
	options.Directives.Pairs = []Replacement{{"@", strings.Repeat("x", 100)}}
	if actual, err := MinifyDocument(page, options); err != nil || actual != page {
		t.Fatal("directive expansion changed the response")
	}
	options.Obfuscate = true
	if _, err := MinifyDocument(page, options); !errors.Is(err, ErrObfuscation) {
		t.Fatalf("obfuscation: %v", err)
	}
}

func TestAssetConfinement(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, "resources")
	if err := os.MkdirAll(filepath.Join(storage, "styles"), 0755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const original = "a { color: #aabbcc; }"
	write("resources/styles/app.css", original)
	write("resources/styles/100% ready.CSS", original)
	write("resources/styles/data.txt", "private")
	write("outside.css", "outside")
	for name, dst := range map[string]string{
		"link.css": "styles/app.css", "escape.css": "../outside.css", "wrong.css": "styles/data.txt",
		"absolute.css": filepath.Join(storage, "styles/app.css"), "loop.css": "loop.css",
	} {
		if err := os.Symlink(dst, filepath.Join(storage, name)); err != nil {
			t.Fatal(err)
		}
	}
	settings := DefaultAssetSettings(root)
	for _, path := range []string{"escape.css", "absolute.css", "loop.css", "wrong.css", "styles", "styles/../styles/app.css", "styles/app.css\x00", "styles/app.css/", "styles\\app.css", "../outside.css"} {
		if f, err := ServeAsset(path, settings); !errors.Is(err, ErrAssetNotFound) {
			if f.Body != nil {
				f.Body.Close()
			}
			t.Errorf("served %q: %v", path, err)
		}
		if _, err := AssetURL(path, settings); !errors.Is(err, ErrAssetNotFound) {
			t.Errorf("linked %q: %v", path, err)
		}
	}
	link, err := AssetURL("styles/100% ready.CSS", settings)
	if err != nil || link != "/_minify/styles/100%25%20ready.CSS" {
		t.Fatalf("link %q: %v", link, err)
	}
	for _, method := range []string{"GET", "HEAD"} {
		w := httptest.NewRecorder()
		AssetHandler(settings).ServeHTTP(w, httptest.NewRequest(method, link, nil))
		want := "a{color:#abc}"
		if method == "HEAD" {
			want = ""
		}
		if w.Code != 200 || w.Body.String() != want || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: %d %q", method, w.Code, w.Body.String())
		}
	}
	settings.MaxBytes = 4
	asset, err := ServeAsset("link.css", settings)
	if err != nil {
		t.Fatal(err)
	}
	defer asset.Body.Close()
	body, err := io.ReadAll(asset.Body)
	if err != nil || string(body) != original || asset.Size != int64(len(original)) {
		t.Fatalf("large asset %q, %v", body, err)
	}
}

func TestUnreadableAsset(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "resources")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "locked.css")
	if err := os.WriteFile(file, []byte("body { color: red }"), 0000); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(file); err == nil {
		t.Skip("the current process bypasses file permission bits")
	}
	w := httptest.NewRecorder()
	AssetHandler(DefaultAssetSettings(base)).ServeHTTP(w, httptest.NewRequest("GET", "/_minify/locked.css", nil))
	if w.Code != 404 || w.Body.String() != "404 page not found\n" {
		t.Fatalf("unreadable asset returned %d %q", w.Code, w.Body.String())
	}
}

func TestGateRegressions(t *testing.T) {
	jsCases := []struct {
		name, in, want string
	}{
		{"postfix-inc-asi", "x++\ny()", "x++\ny()"},
		{"postfix-dec-asi", "let n = 0;\nn--\nconsole.log(n);", "let n=0;n--\nconsole.log(n);"},
		{"logical-or-object-asi", "let x=a||{}\ny()", "let x=a||{}\ny()"},
		{"nullish-object-asi", "let x=a??{}\ny()", "let x=a??{}\ny()"},
		{"if-else-asi", "if(x) f()\nelse g()", "if(x)f()\nelse g()"},
		{"bracket-to-dot-keyword", "obj['x'] in map", "obj.x in map"},
		{"if-header-array", "if(x) ['a'].map(f)", "if(x)['a'].map(f)"},
		{"hashbang-semicolon", "#!/usr/bin/env node\n;console.log(1)", "#!/usr/bin/env node\n;console.log(1)"},
		{"html-comment-line", "<!--\nfoo()\n//-->", "<!--\nfoo()"},
		{"spread-typeof-array", "[...typeof ['a']]", "[...typeof['a']]"},
		{"spread-await-array", "[...await ['a']]", "[...await['a']]"},
		{"annex-b-close-comment", "a()\n--> end comment\nb()", "a()\n--> end comment\nb()"},
		{"html-comment-then-regex", "<!--\n/a +b/.test('a b')", "<!--\n/a +b/.test('a b')"},
		{"bracket-to-dot-no-space-keyword", "obj['x']in map", "obj.x in map"},
		{"postfix-inc-then-of-call", "x++\nof()", "x++\nof()"},
		{"for-arrow-body-of-call", "for (let f = () => {x++\nof()}; ; ) break;", "for(let f=()=>{x++\nof()};;)break;"},
		{"for-of-loop", "for (let x\nof items) f(x)", "for(let x\nof items)f(x)"},
	}
	for _, tc := range jsCases {
		t.Run("js/"+tc.name, func(t *testing.T) {
			if got := MinifyJS(tc.in, false); got != tc.want {
				t.Fatalf("MinifyJS(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}

	cssCases := []struct {
		name, in, want string
	}{
		{"negative-attr-value", `[data-x="-1"]{color:red}`, `[data-x="-1"]{color:red}`},
		{"nested-empty-rule", `a{color:red;&:hover{}}`, `a{color:red;&:hover{}}`},
	}
	for _, tc := range cssCases {
		t.Run("css/"+tc.name, func(t *testing.T) {
			if got := MinifyCSS(tc.in, false); got != tc.want {
				t.Fatalf("MinifyCSS(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}

	htmlCases := []struct {
		name, in, want string
	}{
		{"vtab-comment-join", "<<!-- c -->b>\v", "&lt;b>\v"},
		{"template-inline-space", "a <template><div></div></template>b", "a <template><div></div></template>b"},
		{"template-inner-minifies", "a <template><div>  hi  </div></template>b", "a <template><div>hi</div></template>b"},
		{"template-preserves-pre", "<template><pre>a  b</pre></template>", "<template><pre>a  b</pre></template>"},
		{"template-preserves-pre-inline", "a <template><pre>a  b</pre></template>b", "a <template><pre>a  b</pre></template>b"},
		{"nested-template-inline-space", "<template>a <template><div></div></template>b</template>", "<template>a <template><div></div></template>b</template>"},
	}
	for _, tc := range htmlCases {
		t.Run("html/"+tc.name, func(t *testing.T) {
			if got := MinifyHTML(tc.in, DefaultHTMLOptions()); got != tc.want {
				t.Fatalf("MinifyHTML(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}

	nestedTemplates := strings.Repeat("<template>", 2048) + "a  b" + strings.Repeat("</template>", 2048)
	if got := MinifyHTML(nestedTemplates, DefaultHTMLOptions()); got != strings.Repeat("<template>", 2048)+"a b"+strings.Repeat("</template>", 2048) {
		t.Fatalf("nested templates unexpected output len=%d", len(got))
	}

	if Ignored("/admin%2F", []string{"admin"}) {
		t.Fatal("Ignored(/admin%2F, [admin]) should be false")
	}
	if !Ignored("/admin%2F", []string{"admin/"}) {
		t.Fatal("Ignored(/admin%2F, [admin/]) should be true")
	}
}
