# Troubleshooting

Find out why a response stayed unchanged, why the asset helper returned an error, or how to preserve spaces that a template depends on.

| Symptom | Check |
| --- | --- |
| A fragment stays unchanged | The middleware and document API expect explicit `html`, `head` and `body` tags. Use `MinifyHTML` for the fragment. |
| A page with a strong validator or CSP hash stays unchanged | Minification would change the bytes those values refer to. Generate validators after transforming the body if your application owns both steps. |
| An inline script or style stays unchanged | Check that its middleware runs, its type is eligible and neither it nor its ancestor has `ignore--minify`. |
| A page loses significant whitespace | Keep the default `SafePolicy` and add `ignore--minify` to markup whose layout uses custom whitespace rules. |
| A large stylesheet is returned unchanged | Compare its size to `MINIFY_MAX_ASSET_BYTES`. The route streams larger files in their original form. |
| `minify()` returns `ErrAssetNotFound` | Check the case-sensitive file path, resolved extension and configured storage. Pass a file name relative to storage. |
| `minify()` returns `ErrAssetsDisabled` | Install the provider and set `MINIFY_ASSETS_ENABLED=true`. |
| Blade reports that `minify` is undefined | Install `minifylaravel.BladeOption()` on the Laravel goblade package. |
| The app refuses to start with `ErrObfuscation` | Set `MINIFY_OBFUSCATE=false`. |
| The route returns 404 for a path with `..` | Generate a storage-relative path with no parent components. |

Use [the configuration table](configuration.md) to check default values and [the response guide](responses.md#what-is-left-alone) for the full skip rules.
