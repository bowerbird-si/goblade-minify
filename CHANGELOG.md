# Changelog

Follow [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). During 0.x releases, minor versions may change APIs and patch versions maintain compatibility.

## [Unreleased]

## [0.3.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.4.0) and `github.com/bowerbird-si/goblade` v0.10.0 (was v0.9.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.4.0).
- Updated `github.com/bowerbird-si/goblade` to v0.10.0.

### Migration from 0.2

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/goblade-minify v0.2.0
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/goblade-minify@v0.3.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/goblade-minify v0.3.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.2.0] - 2026-12-17

### Changed

- **Breaking:** Upgraded minimum dependencies to `go.laravel.com v0.4.0` and `github.com/bowerbird-si/goblade v0.9.0`.
- Updated the package kit pin to `kit-v0.3.29`.

### Migration

- **Upgrading from `v0.1.x`:** Upgrade your application to `go.laravel.com v0.4.0` and `github.com/bowerbird-si/goblade v0.9.0` before bumping to `goblade-minify v0.2.0`. Public Go APIs are unchanged. Applications staying on `go.laravel.com v0.3.0` can continue on `v0.1.x`, which receives security fixes until 17 Mar 2027.

## [0.1.0] - 2026-12-14

### Added

- HTML, CSS, JavaScript and document minifiers with bounded work and input limits.
- Laravel for Go response middleware, typed configuration, a confined CSS and JavaScript asset route, and a goblade `minify()` helper.
- A replay of 1,023 pinned PHP fixtures, including byte assertions for guarded differences.
