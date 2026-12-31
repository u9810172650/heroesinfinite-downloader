# Heroes Infinite Downloader

Downloads the product thumbnail, ZIP archives, artwork, player thumbnails, and supported videos from your Heroes Infinite library. ZIP filenames from the server and image filenames from their source URLs are preserved.

Wistia videos are saved as the highest-resolution available MP4 using their media name. Direct MP4, M4V, MOV, and WebM video sources are also supported. Videos are stored alongside their lesson files; unsupported streams and unavailable Wistia MP4s are reported as errors.

The output is grouped by product and category, then by lesson title, matching the layout in [`references/README.md`](./references/README.md):

```text
downloads/<product>/<category>/<lesson>/<original filenames>
```

For the `Bases` category, files are placed directly in the category directory:

```text
downloads/<product>/Bases/STL_Hybrid_bases_Supported.zip
downloads/<product>/Heroes/1. La Madrina Catrina Reaper of the Crucible/<original image and ZIP names>
downloads/<product>/<product thumbnail filename>
```

Files already present in the target directory are skipped. Files from the previous `<product>/<lesson>` layout are moved into the category layout without downloading them again. Use `--force` to download files again.

Product folders use the Go template `Heroes Infinite - {{if .YEAR_ISO}}{{.YEAR_ISO}} - {{end}}{{.TITLE}}` by default. For example, `October 2026 - Sovereign DAUGHTERS OF THE CRUCIBLE - Guns and Rosaries` becomes `Heroes Infinite - 2026-10 - Sovereign DAUGHTERS OF THE CRUCIBLE - Guns and Rosaries`.

Set `--folder-template` (or `HEROESINFINITE_FOLDER_TEMPLATE`) to customize the folder name. Available fields are `{{.DATE}}` (original month and year, e.g. `October 2026`), `{{.YEAR_ISO}}` (e.g. `2026-10`), `{{.TITLE}}` (the remainder of the name), and `{{.ORIGINAL}}` (the complete source name). For products without a recognized `Month Year - ` prefix, the date fields are empty and the title is the full source name. Folder names are sanitized; empty results are errors.

Existing files in the original product folder are moved to the new folder as needed without downloading again. Files in folders produced by a different custom template are not automatically moved.

```sh
./bin/heroesinfinite-downloader --cookies-file cookies.txt --folder-template '{{.DATE}} - {{.TITLE}}'
```

## Authentication

Export cookies from a logged-in browser session in Netscape `cookies.txt` or JSON-array format. The supplied reference cookie export is sensitive; refresh it when expired and do not commit or share it.

For example use : https://chromewebstore.google.com/detail/get-cookiestxt-locally/cclelndahbckbenkjhflpdbgdldlbecc

![](screenshot-export-cookies.png)


`--list` shows only product entries from `/library`; it does not open product pages or enumerate lesson files. Use `--product` to narrow that listing. `--item` is for download selection and cannot be combined with `--list`.
When `--item` is used, a product thumbnail is downloaded only for products with a matching lesson.

## Examples

List the first-level library products:

```sh
./bin/heroesinfinite-downloader --cookies-file references/www.heroesinfinite.com_cookies.txt --list
```

Download a product or lesson selection (without `--list`):

```sh
./bin/heroesinfinite-downloader --cookies-file references/www.heroesinfinite.com_cookies.txt --product "November 2026"
./bin/heroesinfinite-downloader --cookies-file references/www.heroesinfinite.com_cookies.txt --item Lazarus
```

Choose output directory and request pacing:

```sh
./bin/heroesinfinite-downloader --cookies-file cookies.txt --output ./downloads --delay 1s --concurrency 2
```

Configuration can also be supplied by environment variables or a JSON/TOML config file. Raw cookies supplied with `--cookie` are redacted from resolved configuration logs.

## Build and tests

```sh
make build
make test
make generate
make distribution # binaries for all platforms, in distribution/
```

## Release

1. Set `VERSION` and `VERSION_LABEL` (`SNAPSHOT` or `RELEASE`) in the `Makefile`, and describe the version in `CHANGELOG.md`.
2. Commit, then push the matching tag: `git tag "$(make -s get-version)"` and `git push github "$(make -s get-version)"`.

GitHub Actions then checks the code, builds the Linux, Windows and macOS binaries, and publishes them with their checksums. A `SNAPSHOT` is published as a pre-release.

## Usage

<!-- weavehelp:start -->
```
heroesinfinite-downloader 0.1.0

USAGE:
    heroesinfinite-downloader [OPTIONS]

OPTIONS:
    AUTHENTICATION:
        --cookie <COOKIE>                    Raw Cookie header value [env: HEROESINFINITE_COOKIE] [secret]
        --cookies-file <COOKIES_FILE>        Browser cookie export in Netscape or JSON format [env: HEROESINFINITE_COOKIES_FILE]

    DOWNLOAD:
        --folder-template <FOLDER_TEMPLATE>  Go template for product folder names [env: HEROESINFINITE_FOLDER_TEMPLATE] [default: Heroes Infinite - {{if .YEAR_ISO}}{{.YEAR_ISO}} - {{end}}{{.TITLE}}]
        --force                              Download files again even when they already exist
    -j, --concurrency <CONCURRENCY>          Concurrent downloads [default: 2]
    -o, --output <OUTPUT>                    Output directory [env: HEROESINFINITE_OUTPUT] [default: downloads]

    LOGGING:
        --log-level <LOG_LEVEL>              Log level (trace, debug, info, warn, error) [env: HEROESINFINITE_LOG_LEVEL] [default: info]

    NETWORK:
        --delay <DELAY>                      Minimum delay between requests [default: 1s]
        --jitter <JITTER>                    Random extra delay up to this duration [default: 250ms]
        --retries <RETRIES>                  Retries on network errors and 429/5xx responses [default: 3]
        --timeout <TIMEOUT>                  Timeout for one request [default: 10m]
        --user-agent <USER_AGENT>            User-Agent header [default: Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/155.0.0.0 Safari/537.36]

    SELECTION:
    -i, --item <ITEM>                        Case-insensitive item title substring; repeatable
    -l, --list                               List library products without opening them
    -p, --product <PRODUCT>                  Case-insensitive product title or URL substring; repeatable

    SITE:
        --base-url <BASE_URL>                Base URL of the site [env: HEROESINFINITE_BASE_URL] [default: https://www.heroesinfinite.com]

    -h, --help                               Print help information
    -V, --version                            Print version information
    -c, --config <PATH>                      Path to a JSON or TOML config file (auto-detected from the binary name if omitted)
        --print-config                       Print the resolved configuration as JSON
```
<!-- weavehelp:end -->

## Configuration

<!-- weavedoc:start -->
| Group | Type | Long | Short | Aliases | Positional | Env | Required | Default | Requires | Conflicts | Behavior | Description |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Site | string | `--base-url` | - | - | No | `HEROESINFINITE_BASE_URL` | No | `https://www.heroesinfinite.com` | - | - | - | Base URL of the site |
| Authentication | string | `--cookies-file` | - | - | No | `HEROESINFINITE_COOKIES_FILE` | No | - | - | - | - | Browser cookie export in Netscape or JSON format |
| Authentication | string | `--cookie` | - | - | No | `HEROESINFINITE_COOKIE` | No | - | - | - | secret | Raw Cookie header value |
| Download | string | `--output` | `-o` | - | No | `HEROESINFINITE_OUTPUT` | No | `downloads` | - | - | - | Output directory |
| Download | string | `--folder-template` | - | - | No | `HEROESINFINITE_FOLDER_TEMPLATE` | No | `Heroes Infinite - {{if .YEAR_ISO}}{{.YEAR_ISO}} - {{end}}{{.TITLE}}` | - | - | - | Go template for product folder names |
| Selection | []string | `--product` | `-p` | - | No | - | No | - | - | - | - | Case-insensitive product title or URL substring; repeatable |
| Selection | []string | `--item` | `-i` | - | No | - | No | - | - | - | - | Case-insensitive item title substring; repeatable |
| Selection | bool | `--list` | `-l` | - | No | - | No | - | - | - | - | List library products without opening them |
| Download | bool | `--force` | - | - | No | - | No | - | - | - | - | Download files again even when they already exist |
| Download | int | `--concurrency` | `-j` | - | No | - | No | `2` | - | - | - | Concurrent downloads |
| Network | time.Duration | `--delay` | - | - | No | - | No | `1s` | - | - | - | Minimum delay between requests |
| Network | time.Duration | `--jitter` | - | - | No | - | No | `250ms` | - | - | - | Random extra delay up to this duration |
| Network | time.Duration | `--timeout` | - | - | No | - | No | `10m` | - | - | - | Timeout for one request |
| Network | int | `--retries` | - | - | No | - | No | `3` | - | - | - | Retries on network errors and 429/5xx responses |
| Network | string | `--user-agent` | - | - | No | - | No | `Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/155.0.0.0 Safari/537.36` | - | - | - | User-Agent header |
| Logging | string | `--log-level` | - | - | No | `HEROESINFINITE_LOG_LEVEL` | No | `info` | - | - | - | Log level (trace, debug, info, warn, error) |
<!-- weavedoc:end -->
