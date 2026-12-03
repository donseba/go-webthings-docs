# go-webthings-docs
Go Webthings Documentation

## Local routing proof

Run the docs server:

```bash
go run ./cmd/website
```

Routes are selected by host:

- `http://docs.rocketweb.nl:8080/go-partial`
- `http://docs.rocketweb.nl:8080/go-partial/rendering`
- `http://docs.rocketweb.nl:8080/go-clue`
- `http://docs.rocketweb.nl:8080/go-clue/install`
- `http://docs.rocketweb.nl:8080/go-router`
- `http://docs.rocketweb.nl:8080/go-router/hosts`
- `http://docs.rocketweb.nl:8080/go-form/submissions`
- `http://docs.rocketweb.nl:8080/go-importmap/serving`
- `http://docs.rocketweb.nl:8080/go-translator/extraction`
- `http://docs.rocketweb.nl:8080/go-webthings`
- `http://showcase.rocketweb.nl:8080/go-partial`
- `http://modules.rocketweb.nl:8080/publishing`
- `http://modules.localhost:8080/publishing` (no DNS needed)
- `https://docs.gowebthings.com/go-partial`
- `https://docs.gowebthings.com/go-router`
- `https://docs.gowebthings.com/go-webthings`
- `https://showcase.gowebthings.com/go-partial`
- `https://modules.gowebthings.com/publishing`

The same router currently supports:

- `go-partial`
- `go-clue`
- `go-router`
- `go-form` — fields, metadata, submissions, validation, CSRF, themes, and translations
- `go-importmap` — vendoring, packages, providers, storage, rendering, serving, and deployment
- `go-translator` — catalogues, locales, template helpers, plurals, contexts, extraction, the extract package, and editing
- `go-webthings` — the user guides, generated from the `docs/` folder of go-webthings

go-partial, go-form, go-importmap and go-translator each have an overview, topic pages, an API reference,
and sidebar navigation. The form, importmap, and translator examples use versions v2.6.0,
v1.5.0, and v2.0.0 (module `github.com/donseba/go-translator/v2`) respectively. Full-page
and HTMX section requests are covered by the route tests.

Check the route behavior with:

```bash
go test ./...
go vet ./...
golangci-lint run
go tool go-clue templates .
```

Build the shared docs stylesheet from its Tailwind source with:

```bash
task build-css
```

The deployable website lives under `deploy/website` and is split into deploy sections:

- `deploy/website/docs`
- `deploy/website/main`
- `deploy/website/showcase`

The app loads deploy files from the filesystem at runtime. When running from the repository
root, it uses `deploy/website/docs`; when running the built binary from `deploy/website`,
it uses the `docs` directory next to the executable. Set `ASSET_DIR` to override this.

## Visitor statistics

The website counts its visits with [Track](https://track.savage-software.com/docs),
on the server: no script goes in the pages and no cookie in the browser. The
token stays out of the repository; the server's environment holds it:

| Variable | |
| --- | --- |
| `TRACK_TOKEN` | the token of gowebthings.com at Track. Without it, as in development, nothing is counted. |
| `TRACK_CLIENT_IP_HEADER` | the request header that holds the visitor's address. gowebthings.com runs behind Cloudflare and Caddy, so set `CF-Connecting-IP`; set it only when every request comes through Cloudflare. |
| `TRACK_TRUSTED_PROXIES` | without `TRACK_CLIENT_IP_HEADER`: the proxies in front of the website, comma-separated addresses or ranges such as `172.16.0.0/12`, whose `X-Forwarded-For` gives the visitor's address. Leave both empty when visitors reach the website directly. |

One registration covers gowebthings.com and its subdomains. With a token, the
main site's footer links to `/track-opt-out`, where visitors choose not to be
counted on any of them. Links in the docs load pages into `#content` with
htmx; these count as page views too (`cmd/website/track.go`). The website
sends what is left when it stops on `SIGTERM`.

The element documentation templates live under `deploy/website/docs/templates/go_partial`,
`go_clue`, `go_router`, `go_form`, `go_importmap`, and `go_translator`;
shared shell templates live under `deploy/website/docs/templates/general`.
The go-webthings guides and the module pages use `deploy/website/docs/templates/guides`
and `deploy/website/docs/templates/modules`.
The shared docs-family stylesheet source lives at `deploy/website/docs/tailwind/main.css`;
the generated output is `deploy/website/docs/assets/css/styles.css` and is served as
`/assets/css/styles.css` for each docs/showcase host.

The main website has its own deploy files under `deploy/website/main`. Its templates are in
`deploy/website/main/templates`: `layout.gohtml` around `page.gohtml` (the home page),
`components.gohtml`, `modules.gohtml` and `generate.gohtml`. Its copied image assets live in
`deploy/website/main/assets/img`, and its stylesheet source/output live at
`deploy/website/main/tailwind/main.css` and `deploy/website/main/assets/css/styles.css`.

## Modules

`gowebthings.com/modules` lists the modules bundled with go-webthings and
`modules.gowebthings.com/<module>` documents each one: its guide, then
Configuration, Templates, Database and Go API pages.

The pages are rendered from `deploy/website/docs/modules/<module>.json`. Those
files are generated, not edited: `tools/moduledocs` (its own Go module, with a
`replace` to a go-webthings checkout next to this repository) starts every
module on a throwaway SQLite database and reads its code, then writes the JSON.
The guide is the module's `README.md` in go-webthings; everything else comes
from the code: constructor and options, admin sections, settings, addresses,
template functions, templates and their data, e-mail templates, migrations,
tables and the Go API.

After changing a module, its README or a guide in the `docs/` folder of
go-webthings, regenerate and commit the JSON:

```bash
task modules
```

It also writes `deploy/website/docs/guides/go-webthings.json`, the guides at
`docs.gowebthings.com/go-webthings`.

Use `WEBTHINGS=/path/to/go-webthings task modules` for a checkout elsewhere.
The deployed website itself does not depend on go-webthings.

Every guide is also served as Markdown, with `.md` added to its address, such
as `docs.gowebthings.com/go-webthings/getting-started.md`, and linked from the
guide's "On this page", which lists its second-level headings. `/llms.txt` on
the main and docs hosts lists the guides (as Markdown), the modules and the
packages, for language models and other tools (https://llmstxt.org).

## Tutorials

The tutorials are guides too, in the `docs/` folder of go-webthings, such as
`tutorial-first-site.md`. Their images live here, in
`deploy/website/docs/assets/tutorials/<tutorial>/`, and the Markdown links to
them on `docs.gowebthings.com`, so GitHub shows them as well; the generator
points them at the serving host, so a local server shows its own copies.

`tools/tutorials` (its own Go module) follows each tutorial as a reader would,
from an empty folder, and makes the images on the way:

```bash
task tutorials
```

It runs the commands of the tutorial's own `sh` blocks: `gonew` copies the
released starter, `task dev` starts it. Then Playwright follows the steps in
the admin, takes the screenshots and records the browser clips (animated WebP),
the tutorial's `gohtml` blocks are the template change it makes, and VHS
records the terminal (a GIF). A step that no longer works stops the run with
an error, so run it after changing a tutorial or before a release, and commit
the images it writes. It needs Task, VHS, ffmpeg and gif2webp, and port 8092
free; the first run downloads Playwright's Chromium.

