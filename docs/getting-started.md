# Getting started

Install goblade-minify in Go and run the document pipeline on an HTML page, then register the middleware in a Laravel for Go application.

Use Go 1.27 or newer. The Laravel adapter targets Laravel for Go v0.7.0 and the Blade helper targets goblade v0.10.0.

```sh
go get github.com/bowerbird-si/goblade-minify
```

```go
package main

import (
	"fmt"

	"github.com/bowerbird-si/goblade-minify"
)

func main() {
	page := "<html><head><style>body { color: #aabbcc }</style></head><body><p> Hello   world </p></body></html>"
	compact, err := minify.MinifyDocument(page, minify.DefaultOptions())
	if err != nil {
		panic(err)
	}
	fmt.Println(compact)
}
```

The program prints the document with `body{color:#abc}` in its style element and `<p>Hello world</p>` in its body. Use `MinifyHTML` when you have a fragment.

## Laravel for Go

Import the adapter as `minifylaravel` and add it to your application options. Keep any existing packages and middleware in those options.

```go
import (
	minifylaravel "github.com/bowerbird-si/goblade-minify/laravel"
	framework "go.laravel.com"
	"go.laravel.com/config"
)

func minifyOptions() framework.Options {
	return framework.Options{
		Packages: []framework.Package{minifylaravel.Package()},
		Middleware: func(m *framework.Middleware, _ *config.Config) {
			m.Web.Append(
				minifylaravel.MinifyHTML{},
				minifylaravel.MinifyCSS{},
				minifylaravel.MinifyJavascript{},
			)
		},
	}
}
```

This order runs JavaScript and CSS before HTML on the response path. Put CSS and JavaScript files under `resources` to serve them at `/_minify/`. Read [Responses](responses.md) for the skip rules and [Assets](assets.md) to link the route from a template.
