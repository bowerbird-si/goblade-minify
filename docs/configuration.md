# Configuration

Set response and asset options with environment variables or a typed Laravel provider configuration, including limits for buffered minification.

The provider reads the environment and then applies each `WithConfig` callback. Use `minify.DefaultOptions()` and `minify.DefaultAssetSettings(base)` in standalone applications.

| PHP configuration | Environment | Go field | Default |
| --- | --- | --- | --- |
| `enabled` | `MINIFY_ENABLED` | `Document.Enabled` | true |
| `assets_enabled` | `MINIFY_ASSETS_ENABLED` | `AssetsEnabled` | true |
| `assets_route` | `MINIFY_ASSETS_ROUTE` | `Assets.Prefix` | `_minify` |
| `assets_storage` | `MINIFY_ASSETS_STORAGE` | `Assets.Storage` | `resources` |
| `insert_semicolon.css` | `MINIFY_CSS_SEMICOLON` | `Document.InsertSemicolonCSS`, `Assets.InsertSemicolonCSS` | false |
| `insert_semicolon.js` | `MINIFY_JS_SEMICOLON` | `Document.InsertSemicolonJS`, `Assets.InsertSemicolonJS` | false |
| `remove_comments` | `MINIFY_REMOVE_COMMENTS` | `Document.HTML.RemoveComments` | true |
| `obfuscate` | `MINIFY_OBFUSCATE` | `Document.Obfuscate`, `Assets.Obfuscate` | false, true is refused |
| `skip_ld_json` | `MINIFY_SKIP_LD_JSON` | `Document.SkipLDJSON` | true |
| `ignore` | `MINIFY_IGNORE` | `Ignore` | empty |
| `enable_directive_replacement` | `MINIFY_ENABLE_DIRECTIVE_REPLACEMENT` | `Document.Directives.Enabled` | false |
| `directives` | — | `Document.Directives.Pairs` | `@` to `x-on:` |
| `keep_directives` | — | `Document.Directives.Keep` | `@vite` |
| — | `MINIFY_MAX_RESPONSE_BYTES` | `Document.MaxResponseBytes` | 1,048,576 bytes |
| — | `MINIFY_MAX_ASSET_BYTES` | `Assets.MaxBytes` | 2,097,152 bytes |
| — | — | `Document.HTML.Policy` | `minify.SafePolicy` |
| — | — | `Assets.Minify` | true |

`MINIFY_IGNORE` takes comma-separated, case-sensitive patterns. Match the path without leading or trailing slashes after one URL decode. Use `/` for the root and `*` for any substring. `admin/*` matches `/admin/users`.

Directive replacement runs once, from the first actual body start tag through the end of the document. Replacement pairs apply in order to text between protected directive spellings. Enable it only on templates where that textual replacement is wanted.

## Limits

The Laravel adapter works on the framework's buffered body and skips the body above the configured limit. A directive expansion or a stage that would grow the finished page past the response limit or four times the original size leaves the document as it was. A large asset streams from the validated open handle. Each buffered asset read is limited to the configured size plus one byte to detect growth.

Use nonpositive limits to select the corresponding default. Direct HTML, CSS and JavaScript helper calls use a 1 MiB input limit.
