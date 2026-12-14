package laravel

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func TestLaravelPackage(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "resources", "css")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "app.css"), []byte("body { color: #aabbcc }"), 0600); err != nil {
		t.Fatal(err)
	}
	const page = `<html><head><style>body { color: #aabbcc; }</style><link href="{{ minify('css/app.css') }}" rel="stylesheet"></head><body> <script>let x = 1; </script><p> Hello   world </p> </body></html>`
	app := fixtureApplication(t, framework.Options{
		Env: fixtureEnvironment(base),
		Packages: []framework.Package{
			Package(),
			goblade.Package(BladeOption(), goblade.WithFS(fstest.MapFS{
				"page.blade.html":    {Data: []byte(page)},
				"missing.blade.html": {Data: []byte(`{{ minify('css/missing.css') }}`)},
			})),
		},
		Middleware: func(m *framework.Middleware, _ *config.Config) {
			m.Web.Append(MinifyHTML{}, MinifyCSS{}, MinifyJavascript{})
		},
		Routes: framework.Routes{Web: func(rt *routing.Router, _ *config.Config) {
			rt.Get("/", func(r *web.Request) *web.Response {
				res := goblade.View(r, "page", nil).ToResponse()
				if r.URL.Query().Get("skip") == "1" {
					SkipMinify(res)
				}
				return res
			})
		}},
	})
	request := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest(method, "http://localhost"+path, nil))
		return w
	}
	ctx := app.Context(t.Context())
	link, err := Minify(ctx, "css/app.css")
	if err != nil || link != "http://localhost/_minify/css/app.css" {
		t.Fatalf("minify helper %q, %v", link, err)
	}
	if _, err := goblade.Render(ctx, "missing", nil); !errors.Is(err, minify.ErrAssetNotFound) {
		t.Fatalf("template helper did not preserve the error cause: %v", err)
	}
	for _, tc := range []struct {
		method, path string
		status       int
		body         string
	}{
		{http.MethodGet, "/_minify/css/app.css", 200, "body{color:#abc}"},
		{http.MethodHead, "/_minify/css/app.css", 200, ""},
		{http.MethodGet, "/_minify", 404, ""},
		{http.MethodGet, "/_minify/css/%2e%2e/css/app.css", 404, ""},
		{http.MethodPost, "/_minify/css/app.css", 405, ""},
	} {
		w := request(tc.method, tc.path)
		if w.Code != tc.status || tc.status == 200 && (w.Body.String() != tc.body || w.Header().Get("Content-Type") != "text/css; charset=UTF-8") {
			t.Errorf("%s %s: %d %q", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
	t.Run("concurrent responses", func(t *testing.T) {
		const compact = `<html><head><style>body{color:#abc}</style><link href="http://localhost/_minify/css/app.css" rel="stylesheet"></head><body><script>let x=1;</script><p>Hello world</p></body></html>`
		for i := range 32 {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				t.Parallel()
				path, want := "/", compact
				if i%2 == 0 {
					path = "/?skip=1"
					want = strings.Replace(page, `{{ minify('css/app.css') }}`, link, 1)
				}
				w := request(http.MethodGet, path)
				if w.Code != 200 || w.Body.String() != want || w.Header().Get(skipHeader) != "" {
					t.Errorf("request %s: %d %q", path, w.Code, w.Body.String())
				}
			})
		}
	})
}

func TestConfigDefaultsAndEnvironment(t *testing.T) {
	base := t.TempDir()
	d := DefaultConfig(base)
	if !d.Document.Enabled || !d.Document.SkipLDJSON || !d.Document.HTML.RemoveComments || d.Document.Obfuscate ||
		d.Document.Directives.Enabled || d.Document.InsertSemicolonCSS || d.Document.InsertSemicolonJS ||
		!d.AssetsEnabled || !d.Assets.Minify || d.Assets.Storage != "resources" || d.Assets.Prefix != "_minify" || len(d.Ignore) != 0 ||
		d.Document.MaxResponseBytes != 1048576 || d.Assets.MaxBytes != 2097152 ||
		len(d.Document.Directives.Pairs) != 1 || d.Document.Directives.Pairs[0] != (minify.Replacement{From: "@", To: "x-on:"}) ||
		len(d.Document.Directives.Keep) != 1 || d.Document.Directives.Keep[0] != "@vite" {
		t.Fatalf("unexpected defaults: %+v", d)
	}
	app := fixtureApplication(t, framework.Options{
		Env: config.NewEnv(map[string]string{
			"APP_BASE_PATH": base, "MINIFY_ENABLED": "false", "MINIFY_ASSETS_ENABLED": "false", "MINIFY_ASSETS_ROUTE": "static",
			"MINIFY_ASSETS_STORAGE": "static", "MINIFY_REMOVE_COMMENTS": "false", "MINIFY_JS_SEMICOLON": "true", "MINIFY_CSS_SEMICOLON": "true",
			"MINIFY_MAX_RESPONSE_BYTES": "512", "MINIFY_MAX_ASSET_BYTES": "1024", "MINIFY_IGNORE": "a,b/*",
			"MINIFY_ENABLE_DIRECTIVE_REPLACEMENT": "true", "MINIFY_SKIP_LD_JSON": "false",
		}),
		Packages: []framework.Package{Package()},
	})
	ctx := app.Context(t.Context())
	cfg := installed(ctx).config
	if cfg.Document.Enabled || cfg.AssetsEnabled || cfg.Document.HTML.RemoveComments || cfg.Document.SkipLDJSON ||
		!cfg.Document.InsertSemicolonCSS || !cfg.Document.InsertSemicolonJS || !cfg.Document.Directives.Enabled ||
		cfg.Assets.Prefix != "static" || cfg.Assets.Storage != "static" || cfg.Document.MaxResponseBytes != 512 ||
		cfg.Assets.MaxBytes != 1024 || strings.Join(cfg.Ignore, ",") != "a,b/*" {
		t.Fatalf("environment did not reach provider settings: %+v", cfg)
	}
	if _, err := Minify(ctx, "a.css"); !errors.Is(err, minify.ErrAssetsDisabled) {
		t.Fatalf("disabled: %v", err)
	}
	if _, err := Minify(context.Background(), "a.css"); !errors.Is(err, minify.ErrAssetsDisabled) {
		t.Fatalf("missing provider: %v", err)
	}
}
