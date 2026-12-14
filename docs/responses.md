# Responses

Apply HTML, stylesheet and script minification to buffered pages, with whitespace rules for inline elements and guards for response integrity.

## Stages and order

| Registration | What it transforms |
| --- | --- |
| `MinifyHTML{}` | HTML whitespace and removable comments |
| `MinifyCSS{}` | Inline stylesheets in `style` elements |
| `MinifyJavascript{}` | Inline scripts in `script` elements |

Middleware runs in reverse order when the response comes back. With HTML registered first, the HTML pass also consolidates whitespace outside literals in styles and scripts already minified. In PHP policy, stages after HTML retain the line ending PHP emits in the corresponding pipeline order.

To use the pipeline directly, pass registration order in `Options.Stages`. For one stage at a time, create a fresh zero-value `Pipeline` for each response and call `Run` in execution order. Use `MinifyHTML`, `MinifyCSS` and `MinifyJS` directly for fragments and standalone sources.

## Whitespace and literals

`SafePolicy` follows the default browser layout for block and inline elements. For example, a newline between two links becomes a space and indentation between two paragraphs disappears. CSS can change rendering rules. Mark a subtree using `ignore--minify` when your CSS gives its whitespace meaning.

`PHPPolicy` follows PHP's whitespace decisions while keeping the guards for attribute values, literal content and comment boundaries. The PHP policy can remove whitespace between inline elements. Select it when migrating templates that already rely on that output.

## What is left alone

The document pipeline requires explicit `html`, `head` and `body` elements with their closing tags in order. The middleware also skips file and stream responses, opt-outs, ignored request paths, oversized responses and disabled minification.

It preserves bodyless or partial responses, downloads, transferred or compressed bodies, responses with a non-HTML media type and bodies covered by validators, digests or inline CSP hashes. A CSP hash in a `meta` element also preserves the whole page. Laravel for Go computes body length from the finished response.

The inline JavaScript stage accepts regular scripts, recognized JavaScript media types and modules. JSON data blocks, import maps and script templates stay opaque. `application/ld+json` stays opaque with its default skip setting. Raw script and style payloads stay separate from the HTML tokenizer's whitespace rules.

Use [configuration](configuration.md) to choose the policy, ignore paths or set limits.
