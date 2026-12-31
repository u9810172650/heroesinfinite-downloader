# Changelog

## 0.1.0

- First version: downloads the archives, artwork, thumbnails and videos of a Heroes Infinite library.
- Files are downloaded while pages are still being read, and `--delay` does not apply to the CDNs.
- `--timeout` is the longest wait without receiving data (1 minute by default), whatever the duration of a download.
- Interrupted downloads are retried and resumed, and `Retry-After` is respected.
- A page or a file that fails does not stop the others.
- Saved names are recorded in the output directory, so that files are neither downloaded again nor wrongly skipped.
- Files of the older folder layouts are no longer moved.
