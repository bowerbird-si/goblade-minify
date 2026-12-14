// Package laravel adapts PHP's minification provider and middleware to Laravel for Go.
package laravel

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/bowerbird-si/goblade-minify"
	"github.com/bowerbird-si/goblade-minify/blade"
	goblade "github.com/bowerbird-si/goblade/laravel"
	framework "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/urls"
	"go.laravel.com/web"
)

// Config is the typed equivalent of PHP's minify.php, including the response
// and asset limits. Change the defaults through WithConfig.
type Config struct {
	Document      minify.Options
	Assets        minify.AssetSettings
	AssetsEnabled bool
	Ignore        []string
}

// DefaultConfig returns the PHP configuration defaults with safe HTML policy
// and obfuscation disabled.
func DefaultConfig(base string) Config {
	return Config{Document: minify.DefaultOptions(), Assets: minify.DefaultAssetSettings(base), AssetsEnabled: true}
}

// Option configures the equivalent of PHP's MinifyServiceProvider.
type Option func(*Config)

// WithConfig applies changes after the package reads its environment defaults.
func WithConfig(change func(*Config)) Option { return Option(change) }

// Package registers the provider and the named GET and HEAD asset route.
// Register the response middleware in the web group with Append.
func Package(options ...Option) framework.Package {
	return registration{slices.Clone(options)}
}

type registration struct{ options []Option }
type services struct{ config Config }

const assetRoute = "minify.assets"

func (p registration) Register(app *framework.Registrar) error {
	cfg := DefaultConfig(app.Config().App.BasePath)
	env := app.Env()
	cfg.Document.Enabled = env.Bool("MINIFY_ENABLED", cfg.Document.Enabled)
	cfg.Document.Obfuscate = env.Bool("MINIFY_OBFUSCATE", false)
	cfg.Document.HTML.RemoveComments = env.Bool("MINIFY_REMOVE_COMMENTS", cfg.Document.HTML.RemoveComments)
	cfg.Document.SkipLDJSON = env.Bool("MINIFY_SKIP_LD_JSON", cfg.Document.SkipLDJSON)
	cfg.Document.InsertSemicolonCSS = env.Bool("MINIFY_CSS_SEMICOLON", false)
	cfg.Document.InsertSemicolonJS = env.Bool("MINIFY_JS_SEMICOLON", false)
	cfg.Document.Directives.Enabled = env.Bool("MINIFY_ENABLE_DIRECTIVE_REPLACEMENT", false)
	cfg.Document.MaxResponseBytes = env.Int("MINIFY_MAX_RESPONSE_BYTES", cfg.Document.MaxResponseBytes)
	cfg.AssetsEnabled = env.Bool("MINIFY_ASSETS_ENABLED", cfg.AssetsEnabled)
	cfg.Assets.Prefix = env.String("MINIFY_ASSETS_ROUTE", cfg.Assets.Prefix)
	cfg.Assets.Storage = env.String("MINIFY_ASSETS_STORAGE", cfg.Assets.Storage)
	cfg.Assets.MaxBytes = int64(env.Int("MINIFY_MAX_ASSET_BYTES", int(cfg.Assets.MaxBytes)))
	cfg.Assets.InsertSemicolonCSS = cfg.Document.InsertSemicolonCSS
	cfg.Assets.InsertSemicolonJS = cfg.Document.InsertSemicolonJS
	if raw := env.String("MINIFY_IGNORE", ""); raw != "" {
		cfg.Ignore = strings.Split(raw, ",")
	}
	for _, opt := range p.options {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.Document.Obfuscate || cfg.Assets.Obfuscate {
		return minify.ErrObfuscation
	}
	cfg.Assets.Prefix = strings.Trim(cfg.Assets.Prefix, "/")
	if cfg.AssetsEnabled && !minify.ValidAssetPrefix(cfg.Assets.Prefix) {
		return errors.New("minify: invalid asset route prefix")
	}
	cfg.Ignore = slices.Clone(cfg.Ignore)
	cfg.Document.Directives.Pairs = slices.Clone(cfg.Document.Directives.Pairs)
	cfg.Document.Directives.Keep = slices.Clone(cfg.Document.Directives.Keep)
	app.Services(&services{cfg})
	if cfg.AssetsEnabled {
		app.Bare(func(router *routing.Router, _ *config.Config) {
			prefix := "/" + cfg.Assets.Prefix
			router.Handle("GET "+prefix, http.NotFoundHandler())
			router.Handle("GET "+prefix+"/{file...}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				minify.WriteAsset(w, r, r.PathValue("file"), cfg.Assets)
			})).Name(assetRoute)
		})
	}
	return nil
}

func installed(ctx context.Context) (s *services) {
	defer func() { _ = recover() }()
	return framework.ServicesOf[*services](ctx)
}

// Minify is PHP's minify() helper. It checks the asset and returns its named
// route URL, for example Minify(r, "css/app.css").
func Minify(ctx context.Context, file string) (string, error) {
	s := installed(ctx)
	if s == nil || !s.config.AssetsEnabled {
		return "", minify.ErrAssetsDisabled
	}
	asset, err := minify.AssetPath(file, s.config.Assets)
	if err != nil {
		return "", err
	}
	return urls.Route(ctx, assetRoute, "file", asset)
}

// BladeOption installs {{ minify('css/app.css') }} in a goblade Laravel package.
// Use it as an option to github.com/bowerbird-si/goblade/laravel.Package.
func BladeOption() goblade.Option { return goblade.WithExtensions(blade.Extensions(Minify)...) }

// MinifyHTML is the equivalent of PHP's MinifyHtml middleware.
type MinifyHTML struct{}

// MinifyCSS is the equivalent of PHP's MinifyCss middleware.
type MinifyCSS struct{}

// MinifyJavascript is the equivalent of PHP's MinifyJavascript middleware.
type MinifyJavascript struct{}

// Handle applies PHP's HTML response stage.
func (MinifyHTML) Handle(r *web.Request, next web.Next) *web.Response {
	return run(r, next, minify.HTMLStage)
}

// Handle applies PHP's CSS response stage.
func (MinifyCSS) Handle(r *web.Request, next web.Next) *web.Response {
	return run(r, next, minify.CSSStage)
}

// Handle applies PHP's JavaScript response stage.
func (MinifyJavascript) Handle(r *web.Request, next web.Next) *web.Response {
	return run(r, next, minify.JavaScriptStage)
}

const skipHeader = "X-Goblade-Minify-Skip"

// SkipMinify marks a response as PHP's strict ignore_minify view-data flag
// would. Use SkipMinify(web.View("page", data)) with minification middleware.
func SkipMinify(res *web.Response) *web.Response { return res.WithHeader(skipHeader, "1") }

type pipelineKey struct{}

func run(r *web.Request, next web.Next, stage minify.Stage) *web.Response {
	pipeline, _ := r.Context().Value(pipelineKey{}).(*minify.Pipeline)
	outer := pipeline == nil
	if outer {
		pipeline = new(minify.Pipeline)
		r = r.WithContext(context.WithValue(r.Context(), pipelineKey{}, pipeline))
	}
	res := next(r)
	if res == nil {
		return nil
	}
	return res.Then(func(r *web.Request, res *web.Response) error {
		// Finish hooks run in response order, after the view has rendered.
		if res.Header.Get(skipHeader) != "" {
			return nil
		}
		s := installed(r.Context())
		if s == nil || len(res.Body) == 0 || !minify.Eligible(res.Status, res.Header) ||
			minify.Ignored(r.URL.EscapedPath(), s.config.Ignore) {
			return nil
		}
		options := s.config.Document
		limit := options.MaxResponseBytes
		if limit <= 0 {
			limit = minify.DefaultOptions().MaxResponseBytes
		}
		if len(res.Body) > limit {
			return nil
		}
		before := string(res.Body)
		body, err := pipeline.Run(stage, before, options)
		if err == nil && body != before {
			res.Body = []byte(body)
			res.Header.Del("Content-Length")
		}
		return err
	}).Then(func(_ *web.Request, res *web.Response) error {
		if outer {
			res.Header.Del(skipHeader)
		}
		return nil
	})
}
