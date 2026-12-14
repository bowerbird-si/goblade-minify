# goblade-minify

Go port of fahlisaputra/laravel-minify for compact HTML responses, inline CSS and JavaScript, and CSS and JavaScript assets.

The root package works with any Go application. The Laravel adapter adds middleware and an asset route. The goblade extension makes that route available from templates through `minify()`.

| If you want to… | Read |
| --- | --- |
| Install the module and minify a page | [Getting started](getting-started.md) |
| Choose response stages and whitespace rules | [Responses](responses.md) |
| Serve a stylesheet and link it from Blade | [Assets](assets.md) |
| Set environment variables, limits and options | [Configuration](configuration.md) |
| Opt out per response or preserve a subtree | [Cookbook](cookbook.md) |
| Move a Laravel application from PHP to Go | [Migrating from PHP](migrating-from-php.md) |
| Compare PHP and Go behavior | [Differences from PHP](differences.md) |
| Diagnose an unchanged response or missing asset | [Troubleshooting](troubleshooting.md) |
| Understand the trust and resource boundaries | [Security](security.md) |

Community package, not affiliated with Laravel.
