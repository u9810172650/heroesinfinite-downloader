# Configuration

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
| Network | time.Duration | `--delay` | - | - | No | - | No | `1s` | - | - | - | Minimum delay between requests to the site; not applied to its CDNs |
| Network | time.Duration | `--jitter` | - | - | No | - | No | `250ms` | - | - | - | Random extra delay up to this duration |
| Network | time.Duration | `--timeout` | - | - | No | - | No | `1m` | - | - | - | Longest wait without receiving any data; 0 for no limit |
| Network | int | `--retries` | - | - | No | - | No | `3` | - | - | - | Retries on network errors and 429/5xx responses |
| Network | string | `--user-agent` | - | - | No | - | No | `Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/155.0.0.0 Safari/537.36` | - | - | - | User-Agent header |
| Logging | string | `--log-level` | - | - | No | `HEROESINFINITE_LOG_LEVEL` | No | `info` | - | - | - | Log level (trace, debug, info, warn, error) |
