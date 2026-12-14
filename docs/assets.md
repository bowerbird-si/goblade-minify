# Assets

Serve application-owned CSS and JavaScript through a confined GET and HEAD route, and use the same path rules when linking it from a template.

## Put a CSS file under storage

Create `resources/css/app.css` with `body { color: #aabbcc; }`. With `minifylaravel.Package()` installed, `GET /_minify/css/app.css` returns `body{color:#abc}` as `text/css; charset=UTF-8`. A script uses `application/javascript; charset=UTF-8`. Both get `X-Content-Type-Options: nosniff`. HEAD returns the same headers and length with an empty body.

The handler reads the path after one URL decode. It serves regular `.css` and `.js` files, with case-insensitive extensions, based on the resolved name. Relative symlinks inside storage can resolve to eligible files. Parent segments in request paths, absolute paths, NUL bytes, path escapes and other file types yield a generic 404.

## Link the route from goblade

Install the option on the goblade package and install the minify provider in the same app.

```go
Packages: []framework.Package{
	minifylaravel.Package(),
	gobladeLaravel.Package(minifylaravel.BladeOption()),
},
```

```blade
<link rel="stylesheet" href="{{ minify('css/app.css') }}">
<script defer src="{{ minify('js/app.js') }}"></script>
```

From a handler, call `minifylaravel.Minify(r, "css/app.css")`. It returns an absolute named-route URL using the application's URL configuration. Use `errors.Is` with `minify.ErrAssetNotFound` or `minify.ErrAssetsDisabled` to handle failures, including errors returned by a Blade render.

## Use the route without Laravel

Create settings with `minify.DefaultAssetSettings(base)` and mount `minify.AssetHandler(settings)` at the matching prefix. `minify.AssetURL(file, settings)` returns a root-relative escaped path. For example, `styles/100% ready.CSS` becomes `/_minify/styles/100%25%20ready.CSS`.

Use `minify.ServeAsset` if you need the validated reader, type and length for another transport. Close the returned `Body` after use. Assets above the configured limit stream from the validated file in their original form.
