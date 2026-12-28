# goblade-minify

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/goblade-minify/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/goblade-minify/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/goblade-minify) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/goblade-minify/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%201%2C023%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`fahlisaputra/laravel-minify`](https://github.com/fahlisaputra/laravel-minify): minify HTML responses, inline CSS and inline JS, and serve minified CSS and JS assets.

Use the core minifiers from Go, or add response middleware and an asset route to Laravel for Go. The goblade helper links those assets from Blade templates.

## Quick start

```sh
go get github.com/bowerbird-si/goblade-minify
```

```go
package minify_test

import (
	"fmt"

	"github.com/bowerbird-si/goblade-minify"
)

func ExampleMinifyDocument() {
	page := "<html><head><style>body { color: #aabbcc }</style></head><body><p> Hello   world </p></body></html>"
	compact, err := minify.MinifyDocument(page, minify.DefaultOptions())
	if err != nil {
		panic(err)
	}
	fmt.Println(compact)
	// Output:
	// <html><head><style>body{color:#abc}</style></head><body><p>Hello world</p></body></html>
}
```

The same example runs in [example_test.go](example_test.go).

## PHP parity

<!-- kit:parity -->
Follows [fahlisaputra/laravel-minify](https://github.com/fahlisaputra/laravel-minify) 1.2.5 (commit `5b7e810a1f51`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 74 | 38 | 36 | 0 | 1,023 | 2026-12-14 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/goblade-minify/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

The default HTML policy preserves significant inline whitespace, protected elements and attribute values. HTML comment removal respects browser delimiters and safe text joins. CSS and JavaScript keep literal content and token boundaries, and inline CSS follows its semicolon setting.

The middleware preserves oversized bodies and responses with validators, digests, ranges, downloads or CSP hashes. Mark an individual response with `SkipMinify`. The asset route and helper validate paths against confined storage. JavaScript obfuscation is disabled and enabling it returns `ErrObfuscation`.

The [differences guide](docs/differences.md) explains every guarded change, framework-specific response and migration setting.

## Installation and configuration

Install the [Laravel middleware](docs/getting-started.md#laravel-for-go), configure the [asset route and Blade helper](docs/assets.md), or check the [configuration reference](docs/configuration.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/goblade-minify` | `go.laravel.com` v0.4.0 | v0.4.0 | v0.4.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
11 tests · 1,023 PHP fixtures · 4 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`goblade`](https://github.com/bowerbird-si/goblade) ([docs](https://oss.bowerbird.si/goblade/)): the Blade engine that runs the asset URL helper.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Based on [fahlisaputra/laravel-minify](https://github.com/fahlisaputra/laravel-minify). Its licence notice is in [NOTICE](NOTICE).

## Status and licence

Maintenance status: active.

Community package, not affiliated with Laravel.

<!-- kit:licence -->
Licence: [MIT](LICENSE).
<!-- /kit:licence -->
