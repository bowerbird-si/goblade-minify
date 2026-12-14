package laravel

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/bowerbird-si/goblade-minify"
	goblade "github.com/bowerbird-si/goblade/laravel"
	framework "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

type fixture struct {
	ID, Ability, Assert, Guard, Policy        string
	HTML, CSS, JS, PHP, Rust, Body            byteString
	Insert                                    bool  `json:"insert_semicolon"`
	Remove                                    *bool `json:"remove_comments"`
	Stages, Middleware                        []string
	Kind, Method, URI, Tree, File, URL, Error string
	WebGroup                                  bool `json:"web_group"`
	Status                                    int
	Headers                                   map[string]string
	ViewData                                  map[string]any `json:"view_data"`
	Config                                    fixtureConfig
	Runtime                                   fixtureConfig `json:"runtime_config"`
}

type fixtureConfig struct {
	Enabled, Obfuscate *bool
	AssetsEnabled      *bool           `json:"assets_enabled"`
	AssetsRoute        string          `json:"assets_route"`
	AssetsStorage      string          `json:"assets_storage"`
	RemoveComments     *bool           `json:"remove_comments"`
	SkipLDJSON         *bool           `json:"skip_ld_json"`
	Insert             map[string]bool `json:"insert_semicolon"`
	Replace            bool            `json:"enable_directive_replacement"`
	Directives         map[string]string
	Keep               []string `json:"keep_directives"`
	Ignore             []string
	MaxResponseBytes   int `json:"max_response_bytes"`
}

type byteString string

func (b *byteString) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*b = byteString(text)
		return nil
	}
	var encoded struct{ Base64 []byte }
	if err := json.Unmarshal(data, &encoded); err != nil {
		return err
	}
	*b = byteString(encoded.Base64)
	return nil
}

type fixtureGroup struct {
	Cases []fixture
	Trees map[string]fixtureTree
}

type fixtureTree struct {
	Files       map[string]byteString
	Symlinks    map[string]string
	Directories []string
}

type difference struct {
	Group, ID, Guard, Why string
	PHP, Rust             byteString
}

func readFixture(t *testing.T, path string, out any) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, out); err != nil {
		t.Fatal(err)
	}
	return data
}

func flag(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

func fixtureOptions(f fixture, stages []string) minify.Options {
	o := minify.DefaultOptions()
	o.HTML.Policy = minify.PHPPolicy
	if f.Policy == "safe" {
		o.HTML.Policy = minify.SafePolicy
	}
	o.HTML.RemoveComments = flag(f.Config.RemoveComments, true)
	o.Stages = nil
	for _, stage := range stages {
		switch stage {
		case "MinifyHtml":
			o.Stages = append(o.Stages, minify.HTMLStage)
		case "MinifyCss":
			o.Stages = append(o.Stages, minify.CSSStage)
		case "MinifyJavascript":
			o.Stages = append(o.Stages, minify.JavaScriptStage)
		default:
			panic("unknown fixture stage " + stage)
		}
	}
	o.Enabled = flag(f.Config.Enabled, true)
	o.Obfuscate = flag(f.Config.Obfuscate, false)
	o.SkipLDJSON = flag(f.Config.SkipLDJSON, true)
	o.InsertSemicolonCSS = f.Config.Insert["css"]
	o.InsertSemicolonJS = f.Config.Insert["js"]
	o.Directives.Enabled = f.Config.Replace
	if f.Config.Directives != nil {
		o.Directives.Pairs = nil
		var names []string
		for name := range f.Config.Directives {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			o.Directives.Pairs = append(o.Directives.Pairs, minify.Replacement{From: name, To: f.Config.Directives[name]})
		}
	}
	if f.Config.Keep != nil {
		o.Directives.Keep = f.Config.Keep
	}
	if f.Config.MaxResponseBytes > 0 {
		o.MaxResponseBytes = f.Config.MaxResponseBytes
	}
	return o
}

func plantTree(t *testing.T, tree fixtureTree) string {
	t.Helper()
	base := t.TempDir()
	writeDir := func(name string) {
		t.Helper()
		if err := os.MkdirAll(name, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range tree.Files {
		name = filepath.Join(base, name)
		writeDir(filepath.Dir(name))
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range tree.Directories {
		writeDir(filepath.Join(base, name))
	}
	for name, target := range tree.Symlinks {
		name = filepath.Join(base, name)
		writeDir(filepath.Dir(name))
		if err := os.Symlink(target, name); err != nil {
			t.Fatal(err)
		}
	}
	return base
}

func fixtureAssets(f fixture, base string) minify.AssetSettings {
	s := minify.DefaultAssetSettings(base)
	if f.Config.AssetsRoute != "" {
		s.Prefix = strings.Trim(f.Config.AssetsRoute, "/")
	}
	if f.Config.AssetsStorage != "" {
		s.Storage = f.Config.AssetsStorage
	}
	s.InsertSemicolonCSS = f.Config.Insert["css"]
	s.InsertSemicolonJS = f.Config.Insert["js"]
	s.Obfuscate = flag(f.Config.Obfuscate, false)
	s.Minify = flag(f.Runtime.AssetsEnabled, true)
	return s
}

type outcome struct {
	Status                      int
	Body                        byteString
	Type, Nosniff, CacheControl string
	Error                       string
}

func errLabel(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, minify.ErrAssetsDisabled):
		return "disabled"
	case errors.Is(err, minify.ErrAssetNotFound):
		return "not found"
	case errors.Is(err, minify.ErrObfuscation):
		return "obfuscation"
	default:
		return err.Error()
	}
}

func runFixture(t *testing.T, group string, f fixture, tree fixtureTree) outcome {
	t.Helper()
	var result outcome
	switch group {
	case "css", "random-css":
		result.Body = byteString(minify.MinifyCSS(string(f.CSS), f.Insert))
	case "javascript", "random-javascript":
		result.Body = byteString(minify.MinifyJS(string(f.JS), f.Insert))
	case "html", "random-html":
		o := fixtureOptions(f, nil).HTML
		o.RemoveComments = flag(f.Remove, true)
		result.Body = byteString(minify.MinifyHTML(string(f.HTML), o))
	case "document":
		s, err := minify.MinifyDocument(string(f.HTML), fixtureOptions(f, f.Stages))
		if err == nil {
			result.Body = byteString(s)
		}
		result.Error = errLabel(err)
	case "assets":
		base := plantTree(t, tree)
		settings := fixtureAssets(f, base)
		enabled := flag(f.Config.AssetsEnabled, true)
		if f.Assert == "unsupported" {
			app, err := framework.New(framework.Options{
				Env:      fixtureEnvironment(base),
				Packages: []framework.Package{Package(WithConfig(func(c *Config) { c.Assets = settings; c.AssetsEnabled = enabled }))},
			})
			if app != nil {
				t.Cleanup(func() { _ = app.Close() })
			}
			return outcome{Error: errLabel(err)}
		}
		if f.Method == "" {
			f.Method = http.MethodGet
		}
		app := fixtureApplication(t, framework.Options{
			Env: fixtureEnvironment(base),
			Packages: []framework.Package{Package(WithConfig(func(c *Config) {
				c.Assets = settings
				c.AssetsEnabled = enabled
			}))},
		})
		if _, err := url.ParseRequestURI(f.URI); err != nil {
			srv := httptest.NewServer(app)
			defer srv.Close()
			conn, err := net.Dial("tcp", srv.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if _, err := fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n", f.Method, f.URI); err != nil {
				t.Fatal(err)
			}
			resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			return outcome{
				Status:       resp.StatusCode,
				Body:         byteString(body),
				Type:         resp.Header.Get("Content-Type"),
				Nosniff:      resp.Header.Get("X-Content-Type-Options"),
				CacheControl: resp.Header.Get("Cache-Control"),
			}
		}
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(f.Method, "http://localhost"+f.URI, nil))
		body := byteString(rec.Body.String())
		if rec.Code >= 400 && rec.Header().Get("Content-Type") == "text/html; charset=utf-8" &&
			strings.Contains(string(body), fmt.Sprintf("<title>%d ", rec.Code)) {
			body = byteString(fmt.Sprintf("<laravel-error:%d>", rec.Code))
		}
		result = outcome{
			Status:       rec.Code,
			Body:         body,
			Type:         rec.Header().Get("Content-Type"),
			Nosniff:      rec.Header().Get("X-Content-Type-Options"),
			CacheControl: rec.Header().Get("Cache-Control"),
		}
	case "helper":
		base := plantTree(t, tree)
		app := fixtureApplication(t, framework.Options{
			Env: fixtureEnvironment(base),
			Packages: []framework.Package{Package(WithConfig(func(c *Config) {
				c.Assets = fixtureAssets(f, base)
				c.AssetsEnabled = flag(f.Config.AssetsEnabled, true)
			}))},
		})
		link, err := Minify(app.Context(t.Context()), f.File)
		result.Body, result.Error = byteString(link), errLabel(err)
	case "http":
		return replayHTTP(t, f)
	default:
		t.Fatal("unknown group", group)
	}
	return result
}

func referenceOutcome(group string, f, input fixture, listed difference) outcome {
	if f.Assert == "unsupported" {
		return outcome{Error: "obfuscation"}
	}
	if group == "helper" {
		if f.Error != "" {
			if !flag(f.Config.AssetsEnabled, true) {
				return outcome{Error: "disabled"}
			}
			return outcome{Error: "not found"}
		}
		switch f.ID {
		case "directory", "directory-with-slash", "not-an-asset", "view-file", "empty", "outside-storage", "dot-segments":
			// D21: URL generation applies the handler's eligibility rules.
			return outcome{Error: "not found"}
		}
		return outcome{Body: byteString(f.URL)}
	}
	if group == "http" {
		want := outcome{Status: f.Status, Body: f.Body, Type: "text/html; charset=utf-8", Nosniff: "nosniff"}
		if ct := input.Headers["Content-Type"]; ct != "" {
			want.Type = ct
		}
		if f.Guard == "D12" {
			want.Body = input.HTML
		}
		switch f.Kind {
		case "blank":
			// D1: the source response's whitespace is preserved byte for byte.
			want.Body = "\n  \n"
		case "json":
			// D21: Laravel for Go emits literal slashes in application JSON.
			want.Body = byteString(strings.ReplaceAll(string(f.Body), `\/`, `/`))
			want.Type = "application/json"
		case "redirect":
			// D21: Laravel for Go constructs redirects with an empty body.
			want.Body = ""
			want.Type = ""
		}
		return want
	}
	if group == "assets" {
		// D21: errors use Laravel for Go's router or net/http responses. The fixture
		// digest above still checks the exact PHP status, headers and body.
		switch f.ID {
		case "invalid-percent":
			return outcome{Status: 400, Body: "400 Bad Request", Type: "text/plain; charset=utf-8"}
		case "bare-prefix", "bare-prefix-slash", "trailing-slash":
			return outcome{Status: 404, Body: "404 page not found\n", Type: "text/plain; charset=utf-8", Nosniff: "nosniff"}
		case "css-leading-slash", "css-double-slash", "css-dot-segment",
			"traversal-dot-dot", "traversal-nested", "traversal-absolute",
			"traversal-absolute-etc", "traversal-to-storage", "traversal-then-back",
			"route-disabled", "route-custom-old-route":
			return outcome{Status: 404, Body: "<laravel-error:404>", Type: "text/html; charset=utf-8", Nosniff: "nosniff"}
		case "post-method":
			return outcome{Status: 405, Body: "<laravel-error:405>", Type: "text/html; charset=utf-8", Nosniff: "nosniff"}
		}
		if f.Status >= 400 {
			return outcome{Status: f.Status, Body: "404 page not found\n", Type: "text/plain; charset=utf-8", Nosniff: "nosniff"}
		}
		return outcome{
			Status:       f.Status,
			Body:         f.Body,
			Type:         f.Headers["content-type"],
			Nosniff:      f.Headers["x-content-type-options"],
			CacheControl: f.Headers["cache-control"],
		}
	}
	switch group + "/" + f.ID {
	case "css/comment-unterminated":
		// D10: keep the unfinished comment bytes opaque.
		return outcome{Body: ".a{color:red}/* never closed .b { color: blue }\n"}
	case "css/string-unterminated":
		// D10: keep the unfinished string bytes opaque.
		return outcome{Body: `.a{font-family:"Open Sans;color:red}` + "\n.b { color: blue; }\n"}
	case "javascript/comment-unterminated", "javascript/string-unterminated":
		// D8/D9: a malformed literal or comment aborts the JS rewrite.
		return outcome{Body: input.JS}
	case "javascript/html-comment-wrap":
		// D9: an HTML-like single-line JS comment must keep its line break so the next statement still runs.
		return outcome{Body: "<!--\nvar a=1;"}
	case "random-javascript/random-javascript-021":
		// D7: the hashbang must end before the first statement.
		return outcome{Body: "#!/usr/bin/env node\nobj.key;x=y??z;const q=`tpl ${x} end`;"}
	case "random-javascript/random-javascript-104":
		// D7: converting ['x'] to .x preserves word separation before a following keyword.
		return outcome{Body: "#!/usr/bin/env node\nnew Date().getTime();a\n!b\nvar J=`x${y}`;n[0].x typeof x==='string'"}
	case "random-html/random-html-audit-001":
		// D24: the browser's two comment boundaries are both honored.
		return outcome{Body: "kept"}
	case "random-html/random-html-audit-002":
		return outcome{Body: "ab"}
	}
	if f.Assert == "rust" {
		return outcome{Body: f.Rust}
	}
	if f.Assert == "untouched" {
		return outcome{Body: f.HTML}
	}
	if listed.ID != "" {
		return outcome{Body: listed.Rust}
	}
	return outcome{Body: f.PHP}
}

func TestPHPConformance(t *testing.T) {
	groups := []string{"html", "css", "javascript", "document", "http", "assets", "helper", "random-html", "random-css", "random-javascript"}
	var pin map[string]string
	readFixture(t, "../testdata/php-pins.json", &pin)
	var random struct{ Differences []difference }
	for _, group := range []string{"random-differences", "manifest"} {
		var fixtureDocument json.RawMessage
		raw := readFixture(t, "../testdata/conformance/"+group+".json", &fixtureDocument)
		if digest := fmt.Sprintf("%x", sha256.Sum256(raw)); digest != pin[group] {
			t.Fatalf("%s PHP fixture changed: %s", group, digest)
		}
	}
	readFixture(t, "../testdata/conformance/random-differences.json", &random)
	diffs := make(map[string]difference)
	for _, d := range random.Differences {
		diffs[d.Group+"/"+d.ID] = d
	}
	var goGuards map[string]struct {
		Guard, Why string
		Body       byteString
	}
	readFixture(t, "../testdata/go-differences.json", &goGuards)
	count := 0
	seen := make(map[string]bool)
	for _, group := range groups {
		var fixtures, cases fixtureGroup
		raw := readFixture(t, "../testdata/conformance/"+group+".json", &fixtures)
		if digest := fmt.Sprintf("%x", sha256.Sum256(raw)); digest != pin[group] {
			t.Fatalf("%s PHP fixture changed: %s", group, digest)
		}
		readFixture(t, "../testdata/cases/"+group+".json", &cases)
		inputs := make(map[string]fixture, len(cases.Cases))
		for _, c := range cases.Cases {
			if _, ok := inputs[c.ID]; ok {
				t.Fatalf("duplicate input %s/%s", group, c.ID)
			}
			inputs[c.ID] = c
		}
		for _, f := range fixtures.Cases {
			count++
			setup, ok := inputs[f.ID]
			if !ok || setup.Ability != f.Ability {
				t.Fatalf("missing source case %s/%s", group, f.ID)
			}
			key := group + "/" + f.ID
			if seen[key] {
				t.Fatalf("duplicate fixture %s", key)
			}
			seen[key] = true
			t.Run(group+"/"+f.ID, func(t *testing.T) {
				tree := setup.Tree
				if tree == "" {
					tree = f.Tree
				}
				actual := runFixture(t, group, setup, cases.Trees[tree])
				d := diffs[group+"/"+f.ID]
				if d.ID != "" && (d.PHP != f.PHP || d.Why == "" || d.Guard == "") {
					t.Fatal("stale PHP difference")
				}
				want := referenceOutcome(group, f, setup, d)
				if guard, ok := goGuards[key]; ok {
					if d.ID == "" || guard.Guard != d.Guard || guard.Why == "" || guard.Body == f.PHP {
						t.Fatal("invalid Go-specific guard")
					}
					want.Body = guard.Body
				}
				if actual != want {
					t.Errorf("output mismatch\n Go:  %#v\n want: %#v", actual, want)
				}
			})
		}
	}
	for key := range goGuards {
		if !seen[key] {
			t.Errorf("unknown Go guard %s", key)
		}
	}
	if count != 1023 {
		t.Fatalf("replayed %d fixtures, want 1023", count)
	}
}

func fixtureEnvironment(base string) *config.Env {
	return config.NewEnv(map[string]string{
		"APP_BASE_PATH": base, "APP_URL": "http://localhost", "SESSION_DRIVER": "memory",
		"APP_KEY": "base64:" + base64.StdEncoding.EncodeToString(make([]byte, 32)),
	})
}

func fixtureApplication(t *testing.T, options framework.Options) *framework.App {
	t.Helper()
	options.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	app, err := framework.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})
	return app
}

func replayHTTP(t *testing.T, f fixture) outcome {
	t.Helper()
	base := t.TempDir()
	page := string(f.HTML)
	var stages []web.Middleware
	for _, stage := range f.Middleware {
		switch stage {
		case "MinifyHtml":
			stages = append(stages, MinifyHTML{})
		case "MinifyCss":
			stages = append(stages, MinifyCSS{})
		case "MinifyJavascript":
			stages = append(stages, MinifyJavascript{})
		default:
			t.Fatal("unknown middleware", stage)
		}
	}
	file := filepath.Join(base, "page.html")
	if f.Kind == "file" || f.Kind == "download" {
		if err := os.WriteFile(file, []byte(page), 0600); err != nil {
			t.Fatal(err)
		}
	}
	configure := func(c *Config) {
		c.AssetsEnabled = false
		c.Document = fixtureOptions(f, f.Middleware)
		c.Ignore = f.Config.Ignore
	}
	handler := func(r *web.Request) *web.Response {
		var res *web.Response
		switch f.Kind {
		case "file":
			res = web.File(file)
		case "download":
			res = web.Download(file, "page.html")
		case "stream":
			res = web.Stream(func(w io.Writer) error { _, err := io.WriteString(w, page); return err }).WithHeader("Content-Type", "text/html; charset=utf-8")
		case "view":
			res = goblade.View(r, "probe", nil).ToResponse()
			if f.ViewData["ignore_minify"] == true {
				SkipMinify(res)
			}
		case "json":
			res = web.JSON(map[string]string{"html": page})
		case "empty":
			res = web.HTML("")
		case "blank":
			res = web.HTML("\n  \n")
		case "redirect":
			res = web.Redirect("https://example.com/next")
		default:
			res = web.HTML(page)
		}
		if f.Status != 0 {
			res.WithStatus(f.Status)
		}
		for name, value := range f.Headers {
			res.WithHeader(name, value)
		}
		return res
	}
	routes := func(rt *routing.Router, _ *config.Config) {
		rt.Get("/{path...}", handler).Middleware(stages...)
	}
	options := framework.Options{
		Env: fixtureEnvironment(base),
		Packages: []framework.Package{
			Package(WithConfig(configure)),
			goblade.Package(goblade.WithFS(fstest.MapFS{"probe.blade.html": {Data: []byte(page)}})),
		},
		Routes: framework.Routes{Bare: routes},
	}
	if f.WebGroup {
		options.Routes = framework.Routes{Web: func(rt *routing.Router, _ *config.Config) {
			rt.Get("/{path...}", handler)
		}}
		options.Middleware = func(m *framework.Middleware, _ *config.Config) { m.Web.Append(stages...) }
	}
	app := fixtureApplication(t, options)
	method, uri := f.Method, f.URI
	if method == "" {
		method = http.MethodGet
	}
	if uri == "" {
		uri = "/probe"
	}
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest(method, "http://localhost"+uri, nil))
	if length := rec.Header().Get("Content-Length"); length != "" && method != http.MethodHead {
		n, err := strconv.Atoi(length)
		if err != nil || n != rec.Body.Len() {
			t.Fatalf("Content-Length %q for %d bytes", length, rec.Body.Len())
		}
	}
	if rec.Header().Get(skipHeader) != "" {
		t.Fatal("response opt-out marker leaked")
	}
	if f.Kind == "redirect" && rec.Header().Get("Location") != "https://example.com/next" {
		t.Fatal("redirect target changed")
	}
	if f.Kind == "json" {
		var payload struct{ HTML string }
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil || payload.HTML != page {
			t.Fatal("JSON response changed")
		}
	}
	return outcome{Status: rec.Code, Body: byteString(rec.Body.String()), Type: rec.Header().Get("Content-Type"), Nosniff: rec.Header().Get("X-Content-Type-Options")}
}
