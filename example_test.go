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
