# Threat model

The request path, rendered response and asset bytes enter the minifiers as data. The application's configuration, base directory and storage tree belong to a trusted deployer. A client can request an asset or cause application-controlled content to appear in a rendered page.

## Threats and controls

| Threat | Control |
| --- | --- |
| Read application code, credentials or other files outside asset storage | Decode the wildcard once. Reject parent segments, absolute input paths, NUL bytes and Windows drive or separator syntax. Use an opened `os.Root` for the application base and then another for storage. |
| Follow an escaping symlink or swap the target between lookup and read | Resolve relative symlinks inside the opened storage root, cap the link hops, and check the extension of the resolved target. Check the opened file's identity and regular-file mode. Read and stream from that verified handle. Unix opens use nonblocking and no-follow flags to reject a swapped FIFO or terminal symlink. |
| Learn filesystem paths from an error | Missing, invalid and unreadable asset paths produce a generic failure. Client-visible errors omit OS and path details. |
| Load an eligible asset as a different media type | Send the CSS or JavaScript media type and `X-Content-Type-Options: nosniff`. |
| Exhaust memory or processing time | Check response size before scanning. Keep a response expansion budget, limit the lexical lookahead and template depth, and consume scanner runs in order. The asset handler reads at most its configured size plus one byte before switching to streaming. |
| Change markup through comment removal or whitespace folding | Preserve attribute values and protected subtrees. Use the HTML tokenizer's raw-text and comment boundaries, and keep a separator or encode text at sensitive joins. Use the default policy for inline content. |
| Change inline code through a second pass | Separate raw payloads from HTML. Check rewritten script and style text against the tokenizer's raw span. Treat code literals as opaque and preserve JavaScript separators around comments and automatic semicolon insertion points. |
| Break validators, signatures, CSP or compression | Skip responses with integrity headers, hashes, byte ranges, content disposition, encoding or trailers. Skip CSP hash-bearing meta policies. Recompute the framework body length after a rewrite. |
| Produce executable packing code or navigate outside the asset route | Refuse configurations that ask for JavaScript obfuscation. Generate helper URLs from eligible assets through the named Laravel route or the escaped configured prefix. |

## Assumptions

- Trusted deployers control the configured asset tree, including symlinks, mounts and hard links. Publish replacements atomically when clients might read them concurrently.
- Decode and escape user input for its context before rendering. Syntax preservation and HTML sanitization solve different problems.
- The optional semicolon modes follow experimental PHP line heuristics. Use the default off setting for source that depends on JavaScript line continuations.
- When switching to PHP whitespace policy, review layout-dependent inline content. Mark subtrees with custom whitespace behavior using `ignore--minify`.

The test suite replays pinned PHP outcomes and exact Go guard expectations. Native fuzz targets exercise HTML, CSS, JavaScript and pipeline input. Confinement, response guards and concurrent requests run alongside the fixture replay.
