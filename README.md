# Heroes Infinite Downloader

Downloads your [Heroes Infinite](https://www.heroesinfinite.com) library: ZIP archives, artwork, thumbnails and videos.

- [Heroes Infinite Downloader](#heroes-infinite-downloader)
  - [Quick start](#quick-start)
  - [Full Examples](#full-examples)
  - [Output](#output)
    - [Full output example](#full-output-example)
  - [Options](#options)
  - [Development](#development)

## Quick start

**1. Download the binary** for your system from the [releases page](https://github.com/u9810172650/heroesinifinite-downloader/releases):

| System | File |
| --- | --- |
| Linux x86-64 | `heroesinfinite-downloader-linux-amd64` |
| Linux ARM64 | `heroesinfinite-downloader-linux-arm64` |
| Windows | `heroesinfinite-downloader-windows-amd64.exe` |
| macOS Apple Silicon | `heroesinfinite-downloader-macos-arm64` |
| macOS Intel | `heroesinfinite-downloader-macos-amd64` |

On Linux and macOS, rename it and make it executable:

```sh
mv heroesinfinite-downloader-linux-amd64 heroesinfinite-downloader
chmod +x heroesinfinite-downloader
```

On Windows, rename it to `heroesinfinite-downloader.exe` and use `.\heroesinfinite-downloader.exe` in the commands below.

**2. Export your cookies**: log in to the site, export its cookies with a browser extension such as [Get cookies.txt LOCALLY](https://chromewebstore.google.com/detail/get-cookiestxt-locally/cclelndahbckbenkjhflpdbgdldlbecc), and save them as `cookies.txt` next to the binary.

![Cookie export](screenshot-export-cookies.png)

> Cookies give access to your account: never share or commit this file. Export it again when it expires.

**3. Run**:

```sh
./heroesinfinite-downloader --cookies-file cookies.txt --list   # list your products
./heroesinfinite-downloader --cookies-file cookies.txt          # download everything
```

## Full Examples

```sh
# Avoid repeating --cookies-file
export HEROESINFINITE_COOKIES_FILE=cookies.txt

# One product, or several
./heroesinfinite-downloader --product "November 2026"
./heroesinfinite-downloader --product "October 2026" --product "November 2026"

# Only the lessons whose title contains "Lazarus"
./heroesinfinite-downloader --item Lazarus

# Another output directory
./heroesinfinite-downloader --output ~/STL

# Download existing files again
./heroesinfinite-downloader --product "November 2026" --force

# Slower, to go easy on the site
./heroesinfinite-downloader --delay 3s --concurrency 1

# Custom product folder names
./heroesinfinite-downloader --folder-template '{{.DATE}} - {{.TITLE}}'
```

## Output

```text
downloads/<product>/<product thumbnail>
downloads/<product>/<category>/<lesson>/<files>
downloads/<product>/Bases/<files>
```

- Original filenames are kept, and existing files are skipped unless `--force` is set.
- Wistia videos are saved as the best available MP4. Unsupported videos are reported as errors.
- A page or a file that fails does not stop the others: failures are listed at the end. Interrupted downloads are retried, and resumed when the server supports it.
- Saved names are recorded in `.heroesinfinite-downloader.jsonl`, in the output directory. Keep this file: it avoids downloading again the files that the server names differently than the page.
- With `--item`, product thumbnails are only downloaded for products with a matching lesson.

By default, `October 2026 - Sovereign` is saved in `Heroes Infinite - 2026-10 - Sovereign`. Fields available for `--folder-template`:

| Field | Example |
| --- | --- |
| `{{.DATE}}` | `October 2026` |
| `{{.YEAR_ISO}}` | `2026-10` |
| `{{.TITLE}}` | `Sovereign` |
| `{{.ORIGINAL}}` | `October 2026 - Sovereign` |

Without a `Month Year - ` prefix, the date fields are empty and the title is the full name. Changing the template does not move existing folders: rename them first, or their files are downloaded again.

### Full output example

```bash
.
├── Heroes Infinite - 2026-10 - Sovereign DAUGHTERS OF THE CRUCIBLE - Guns and Rosaries
│   ├── 2f41cd2-0fac-c1c7-c625-3be5a0bf0b0_Sovereign-Tier.jpg
│   ├── Bases
│   │   ├── 0cb50c2-650a-1766-7f4-a844c03e7588_Exclusive-Bases.jpg
│   │   ├── 2a34602-17b3-c3d-e526-f48c7ec73f6_Exclusive-Bases.jpg
│   │   ├── LYS_Hybrid_bases_Supported.zip
│   │   ├── STL_Hybrid_bases_Supported.zip
│   │   └── STL_Hybrid_bases_Unsupported.zip
│   ├── Heroes
│   │   ├── La Madrina Catrina Reaper of the Crucible
│   │   ├── Santa Gloria Altagracia The Radiant One + HI excl
│   │   ├── Sister Colors Consuelo Banner of Faith + HI excl
│   │   ├── Sister Duende Dulcinea the Fatal Sevillana
│   │   ├── Sister Killshot Veronica
│   │   ├── Sister Nevermore La Sombra + HI excl
│   │   ├── Sister Quick Fix Caridad Field Hospitalier + HI excl
│   │   ├── Sister Soledad Inmaculada Guardian of Ashes + HI excl
│   │   └── Sister Vade Retro Rita Exorcist
│   ├── Machines & Monsters
│   │   ├── El Requiem Battle Hearse
│   │   ├── La Sepultura Battle Hearse
│   │   └── Mad Rose Madonna
│   ├── Sceneries
│   │   ├── Centerpiece
│   │   └── Modular parts
│   ├── Sovereign Dioramas
│   │   ├── Blessed Be The Bullet Diorama
│   │   └── The Gunslingers Benediction Diorama
│   ├── Sovereign Machines & Monsters
│   │   ├── El Réquiem Battle Hearse El Réquiem Battle Hearse
│   │   └── La Sepultura Battle Hearse Extra Crew
│   ├── Sovereign Troops
│   │   ├── Daughters Hell Riders Extra
│   │   ├── Daughters of the Crucible All Stars Command
│   │   ├── Daughters of the Crucible All Stars Troops
│   │   ├── Las Balacerceras Extras
│   │   ├── Matadora Gunslinger
│   │   └── Santa Muerte Hermanitas Command
│   ├── Sovereign heroes
│   │   ├── Taquita Bang-Bang
│   │   └── Venusia Tormenta
│   ├── Troops
│   │   ├── Daughters Hell Riders
│   │   ├── Las Balaceras
│   │   ├── Matadora Gunslingers
│   │   ├── Santa Muerte Hermanitas
│   │   └── Sicarias de la Soleá
│   ├── misc_images
│   │   ├── 15a467d-8da-c52-dc2-63ee538e64_Additional_Sicaria_de_la_Sole_.jpg
│   │   ├── 24e7586-a60e-01f-21f2-6bdaf06d2530_Guardian-of-Ashes-CLOSE.jpg
│   │   ├── 2f006f0-6825-f06-bf1f-e4afdff5bc_The-Fatal-Sevillana-CLOSE.jpg
│   │   ├── 52c2f1-ae70-f026-6b2-81f03dac02a_La-Sepultura-CLOSE-1.jpg
│   │   ├── 764cb-f22-5d76-630b-4a7e032417_Field-Hospitalier-CLOSE.jpg
│   │   ├── a0d048-d50a-41f-060-16d16d4384c_Sister_La_Sombra_Catrina_Sytle.jpg
│   │   ├── aa23811-258-12c3-d6ca-da7fc42fe8ca_MODULAR-SCENERY-EXAMPLES-5.jpg
│   │   ├── b2a5f35-54b3-114-feed-5b4501cad4fc_Sister-_Killshot_-Ver_nica-CLOSE.jpg
│   │   ├── c0d5728-6364-d884-014f-eee04c6af_Hell-Rider-Pack-Leader-CLOSE.jpg
│   │   ├── d57763a-4cdc-ead-e01f-3d27c5fe5104_Sister-_Nevermore_-La-Sombra-CLOSE.jpg
│   │   ├── e1112ac-eb2e-440-038f-e8f1a7041d_The-Radiant-One-CLOSE.jpg
│   │   └── e32632c-307-812-c8f8-a476ca1f5aa_MODULAR-SCENERY-EXAMPLES-1.jpg
│   └── 💥 Subscribers Discount code + Video & Line-ups
│       ├── If you just UPGRADED and now have 2 subscriptions for this month
│       ├── Up to 71% OFF for Sovereign members! Codes inside!
│       ├── Video & Line-ups
│       ├── Which minis are you _
│       └── Your Files Will Be Ready on the 2nd of the month!
├── Heroes Infinite - 2026-11 - Sovereign IRON EMPIRE -The Trenches' Parade
│   (...)
└── Heroes Infinite - 2026-12 - Sovereign BERENDEI LORDS OF WINTER - Of Swans and Wolves
    (...)
143 directories, 30 files

```

## Options

Options can be set by flag, by environment variable (when listed) or in a JSON/TOML file (`--config`).

<details>
<summary>Command-line help</summary>

<!-- weavehelp:start -->
```shell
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
    -j, --concurrency <CONCURRENCY>          Concurrent downloads [default: 3]
    -o, --output <OUTPUT>                    Output directory [env: HEROESINFINITE_OUTPUT] [default: downloads]

    LOGGING:
        --log-level <LOG_LEVEL>              Log level (trace, debug, info, warn, error) [env: HEROESINFINITE_LOG_LEVEL] [default: info]

    NETWORK:
        --delay <DELAY>                      Minimum delay between requests to the site; not applied to its CDNs [default: 1s]
        --jitter <JITTER>                    Random extra delay up to this duration [default: 250ms]
        --retries <RETRIES>                  Retries on network errors and 429/5xx responses [default: 3]
        --timeout <TIMEOUT>                  Longest wait without receiving any data; 0 for no limit [default: 1m]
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

</details>

<details>
<summary>Full reference</summary>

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
| Download | int | `--concurrency` | `-j` | - | No | - | No | `3` | - | - | - | Concurrent downloads |
| Network | time.Duration | `--delay` | - | - | No | - | No | `1s` | - | - | - | Minimum delay between requests to the site; not applied to its CDNs |
| Network | time.Duration | `--jitter` | - | - | No | - | No | `250ms` | - | - | - | Random extra delay up to this duration |
| Network | time.Duration | `--timeout` | - | - | No | - | No | `1m` | - | - | - | Longest wait without receiving any data; 0 for no limit |
| Network | int | `--retries` | - | - | No | - | No | `3` | - | - | - | Retries on network errors and 429/5xx responses |
| Network | string | `--user-agent` | - | - | No | - | No | `Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/155.0.0.0 Safari/537.36` | - | - | - | User-Agent header |
| Logging | string | `--log-level` | - | - | No | `HEROESINFINITE_LOG_LEVEL` | No | `info` | - | - | - | Log level (trace, debug, info, warn, error) |
<!-- weavedoc:end -->

</details>

## Development

```sh
make build         # binary in bin/
make test
make generate      # update the options documentation
make distribution  # binaries for all platforms, in distribution/
```

To release:

1. Set `VERSION` and `VERSION_LABEL` (`SNAPSHOT` or `RELEASE`) in the `Makefile`, update `CHANGELOG.md`, and commit.
2. Push the branch and the matching tag:

```sh
git push github master
git tag "$(make -s get-version)"
git push github "$(make -s get-version)"
```

GitHub Actions then tests, builds and publishes the binaries with their checksums. A `SNAPSHOT` is published as a pre-release.
