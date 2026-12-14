// Package blade installs the PHP minify() helper into goblade templates.
package blade

import (
	"context"

	"github.com/bowerbird-si/goblade"
)

// Extensions registers the PHP minify() helper. For example, pass the
// returned options to goblade.New and render {{ minify('css/app.css') }}.
func Extensions(resolve func(context.Context, string) (string, error)) []goblade.Option {
	return []goblade.Option{goblade.WithShare("minify", resolve)}
}
