# Cookbook

Use the response marker for one handler, keep custom whitespace inside one element, or serve original assets while you diagnose a stylesheet.

## Leave one response as it is

If a handler returns a page that already has exact byte requirements, mark that response. The surrounding web group can still use the three minify stages.

```go
func receipt(r *web.Request) *web.Response {
	return minifylaravel.SkipMinify(gobladeLaravel.View(r, "receipt", nil).ToResponse())
}
```

Use the marker where minification middleware is installed. It applies to all of the stages on that response.

## Preserve a code sample or an inline script

When a component applies its own CSS whitespace rules, mark the containing element.

```html
<div class="example" ignore--minify>
  <span> keep   these   spaces </span>
  <script>const text = "a  b";</script>
</div>
```

The HTML stage copies the subtree. The script and style stages pass over descendants of the marked element as well.

## Keep the route while serving the original asset bytes

If a build tool already emits the desired CSS and JavaScript, configure the provider to stream the files without rewriting them. The template helper keeps the same URLs and the handler still verifies path confinement and media type.

```go
minifylaravel.Package(minifylaravel.WithConfig(func(c *minifylaravel.Config) {
	c.Assets.Minify = false
}))
```

A package installed with `AssetsEnabled=false` omits the route and makes the helper return `ErrAssetsDisabled`.
