# Security

The response guards preserve bytes covered by integrity metadata, and the asset route confines file access to the configured storage tree.

Treat minification as a rendering optimization. Escape user-controlled content for the context where it appears, and apply your application's HTML sanitization when accepting markup. Keep response middleware downstream of your trust decisions.

## Storage

Use an application-owned directory with files and parent directories writable only by trusted deployers. A client chooses the path inside that tree. Resolution and file opening use `os.Root`. After a confined open, the route validates the regular file and streams from the same handle. It rejects absolute symlink targets and links that escape the storage root, and emits a generic 404 for missing or forbidden files.

## Responses and workload

Keep CSP hashes, digests and validators coupled to the exact output they cover. The middleware skips any response it can identify as already covered, including a hashed policy declared in a `meta` element. The HTML code preserves protected subtrees and attribute values. CSS and JavaScript treat literals as units and keep the separators needed around them.

The minifiers scan bounded inputs. Nested JavaScript template scanning has a depth limit. The asset reader uses a bounded buffer and streams larger assets from the validated handle. See [Limits](configuration.md#limits) and the [threat model](../design/threat-model.md).

Report suspected vulnerabilities through the private process in the [security policy](../SECURITY.md).
