//go:build !unix

package minify

import "os"

const assetOpenFlags = os.O_RDONLY
