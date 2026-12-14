# Migrating from PHP

Map PHP's provider, Blade helper and configuration to goblade-minify, and check the response and asset differences as you move an application to Go.

| PHP | Go |
| --- | --- |
| Composer discovers `MinifyServiceProvider` | Add `minifylaravel.Package()` to `framework.Options.Packages` |
| `MinifyHtml`, `MinifyCss`, `MinifyJavascript` in the web stack | Append `MinifyHTML{}`, `MinifyCSS{}`, `MinifyJavascript{}` to `m.Web` |
| `minify('css/app.css')` in PHP | `minifylaravel.Minify(r, "css/app.css")` |
| `{{ minify('css/app.css') }}` in Blade | Install `minifylaravel.BladeOption()` and keep the same expression |
| `CSS::replace($text, false)` | `minify.MinifyCSS(text, false)` |
| `Javascript::replace($text, false)` | `minify.MinifyJS(text, false)` |
| `ignore_minify => true` in view data | `minifylaravel.SkipMinify(response)` |
| `vendor:publish` and `config/minify.php` | [Typed configuration and environment variables](configuration.md) |

For a view previously skipped with PHP view data, move the opt-out to the handler.

```php
return view('receipt', ['ignore_minify' => true]);
```

```go
return minifylaravel.SkipMinify(gobladeLaravel.View(r, "receipt", nil).ToResponse())
```

For templates that rely on PHP's whitespace decisions, set `c.Document.HTML.Policy = minify.PHPPolicy` in `WithConfig`. Check pages with adjacent inline elements under the default policy before deciding. Preserve `ignore--minify` on any marked template regions or files whose formatting is significant.

Set `obfuscate` to false when migrating configuration, keep extensions limited to CSS and JS, and use storage-relative paths. See [Differences from PHP](differences.md) for each guarded behavior and its migration impact.
