# Differences from PHP

Compare the Go behavior with the pinned PHP 1.2.5 release in cases where preserving source, response integrity or file confinement changes the output.

| Design rule | Go behavior |
| --- | --- |
| D1 | Tokenize without DOM serialization. Tag and attribute spellings, entities and non-ASCII bytes retain their original form. A blank Go response keeps its original whitespace. |
| D2 | Preserve content in `pre`, `textarea`, `xmp`, `listing` and `plaintext`. |
| D3 | Preserve significant spaces across removed comments and protect text where the join could form a tag or character reference. |
| D4 | Preserve LD+JSON byte for byte while its skip flag is on. The type match is case-insensitive. |
| D5 | Preserve literals when the HTML stage consolidates whitespace in CSS or JavaScript that already ran through its own stage. |
| D6 | Preserve any element marked `ignore--minify`, including descendants of a marked subtree. |
| D7 | Keep line breaks required by automatic semicolon insertion, numeric member access separators, separated signs and empty statements used as control bodies. Preserve the hashbang line. |
| D8 | Preserve string, regex and template literal bytes. Minify the expressions inside template substitutions. Keep numeric keys quoted unless the unquoted number spells the same key. Keep scripts with unterminated strings intact. |
| D9 | Keep token separators around removed JavaScript comments. An unterminated block comment leaves the source intact. |
| D10 | Keep CSS strings and retained comments opaque. Guard quoted URLs, charset and grid-template strings, custom values, shorthand zeros and declaration colors. Keep typed zero dimensions in CSS math and leave complex custom-property blocks intact. Go scopes later declaration rewrites independently of protected values in earlier declarations. |
| D11 | Preserve attribute values, including their whitespace. |
| D12 | Skip bodyless statuses, partial responses, downloads and responses protected by validators, digests, CSP hashes or special transport headers. Skip non-HTML media types. |
| D13 | The PHP ignore matching contract is retained. The comparison uses the decoded path, with edge slashes removed. |
| D14 | Use explicit input and output limits. Over-limit responses stay verbatim and over-limit assets stream from the validated handle. |
| D15 | Replace directives from the first real body tag, with ASCII case-insensitive tag recognition. Preserve the end of the document. |
| D16 | Use typed configuration and environment variables in place of a published PHP config file. |
| D17 | The default policy preserves whitespace between inline content, and preserves raw text in title and similar elements. `PHPPolicy` selects legacy spacing with the markup guards. |
| D18 | Inline CSS honors its own semicolon setting. PHP always runs the inline CSS inserter. |
| D19 | Minify inline JavaScript and modules. Preserve other script types such as JSON blocks and import maps. |
| D20 | Obfuscation defaults off. Enabling it returns `ErrObfuscation`, including at provider startup. |
| D21 | Install the provider explicitly. Asset errors use the framework or HTTP handler's status and body. Missing or unreadable files and the bare prefix return 404. Reject parent paths even when they would lead back into storage. The helper validates the same eligibility as the route. The HTTP parser rejects malformed escapes. Framework JSON encoding and redirect bodies follow Laravel for Go. |
| D22 | Safe policy preserves kept comment text and uses adjacent visible content to decide spacing. |
| D23 | Use `SkipMinify(response)` for the effect of PHP's strict `ignore_minify` view-data flag. |
| D24 | Recognize the browser's alternate comment boundaries, including `--!>` and abruptly closed empty comments. |

The full ability matrix and fixture references are in [parity.toml](../parity.toml). The Go replay uses the same pinned fixture files, checks their exact digests, and asserts the exact Go outcome for each guarded case.
