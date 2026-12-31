package site

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"text/template"
	"time"
	"unicode"

	"github.com/rs/zerolog/log"
	"github.com/samber/lo"
)

const (
	LIBRARY_PATH = "/library"
	DIR_MODE     = 0o755
	FILE_MODE    = 0o644
	PART_SUFFIX  = ".part"

	DEFAULT_CATEGORY = "Uncategorized"
)

var reUnsafe = regexp.MustCompile(`[\x00-\x1f/\\:*?"<>|]+`)
var reExtension = regexp.MustCompile(`(?i)\.(?:[a-z][a-z0-9]{1,4}|7z|3mf)$`)

type Scraper struct {
	Client         *Client
	Output         string
	Concurrency    int
	Force          bool
	FolderTemplate *template.Template

	manifestOnce sync.Once
	manifest     *manifest
}

type PlanItem struct {
	Product      Product
	Item         Item
	Download     Download
	ProductImage bool
}

type Result struct {
	Downloaded int
	Skipped    int
	Failures   []error
}

func (s *Scraper) Products(ctx context.Context) ([]Product, error) {
	body, err := s.Client.GetBytes(ctx, Request{URL: LIBRARY_PATH})
	if err != nil {
		return nil, fmt.Errorf("fetch library: %w", err)
	}
	return ParseProducts(body, s.Client.Base())
}

func (s *Scraper) ProductImage(product Product) (Download, error) {
	target, err := resolveURL(s.Client.Base(), product.Image, REQUEST_IMAGE)
	if err != nil {
		return Download{}, fmt.Errorf("product %q image: %w", product.Title, err)
	}
	name, err := imageFilename(target)
	if err != nil {
		return Download{}, fmt.Errorf("product %q image: %w", product.Title, err)
	}
	return Download{Name: name, URL: target, Image: true}, nil
}

func (s *Scraper) Items(ctx context.Context, product Product) ([]Item, error) {
	body, err := s.Client.GetBytes(ctx, Request{URL: product.URL, Referer: s.libraryURL()})
	if err != nil {
		return nil, fmt.Errorf("fetch product %q: %w", product.Title, err)
	}
	return ParseItems(body, s.Client.Base())
}

func (s *Scraper) libraryURL() string { return s.Client.Base().JoinPath(LIBRARY_PATH).String() }

// Files lists the files of an item. The usable files are returned even when the error is about some of the others.
func (s *Scraper) Files(ctx context.Context, product Product, item Item) (Item, []Download, error) {
	body, err := s.Client.GetBytes(ctx, Request{URL: item.URL, Referer: product.URL})
	if err != nil {
		return item, nil, fmt.Errorf("fetch item %q: %w", item.Title, err)
	}
	details, found, err := ParsePost(body, s.Client.Base())
	var failures []error
	if err != nil {
		failures = append(failures, fmt.Errorf("parse item %q: %w", item.Title, err))
	}
	var files []Download
	for _, file := range found {
		if file.WistiaID != "" {
			file, err = s.resolveWistia(ctx, file, item.URL)
			if err != nil {
				failures = append(failures, fmt.Errorf("resolve video for item %q: %w", item.Title, err))
				continue
			}
		}
		files = append(files, file)
	}
	item.Title = lo.CoalesceOrEmpty(details.Title, item.Title)
	item.Category = details.Category
	return item, files, errors.Join(failures...)
}

// targetDir returns the directory of a file, relative to the output directory and with slashes.
func (s *Scraper) targetDir(planItem PlanItem) (string, error) {
	dir, err := s.productFolder(planItem.Product.Title)
	if err != nil || planItem.ProductImage {
		return dir, err
	}
	category := lo.CoalesceOrEmpty(planItem.Item.Category, DEFAULT_CATEGORY)
	dir = path.Join(dir, sanitize(category))
	if !strings.EqualFold(category, "bases") {
		dir = path.Join(dir, sanitize(planItem.Item.Title))
	}
	return dir, nil
}

// Download saves a file, and returns false if it was already there.
func (s *Scraper) Download(ctx context.Context, planItem PlanItem) (bool, error) {
	relativeDir, err := s.targetDir(planItem)
	if err != nil {
		return false, err
	}
	s.manifestOnce.Do(func() { s.manifest = loadManifest(s.Output) })
	file := planItem.Download
	key := s.manifestURL(file)
	if !s.Force && s.manifest.exists(relativeDir, key, file) {
		return false, nil
	}

	dir := filepath.Join(s.Output, filepath.FromSlash(relativeDir))
	if err := os.MkdirAll(dir, DIR_MODE); err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(dir, sanitize(file.Name)+"-*"+PART_SUFFIX)
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close() // Closed earlier on success, this is for the other cases

	partial := partialFile{file: tmp, download: file}
	request := Request{Kind: file.kind(), URL: file.URL, Referer: planItem.Item.URL, Prepare: partial.prepare}
	if planItem.ProductImage {
		request.Referer = s.libraryURL()
	}
	if err := s.Client.Fetch(ctx, request, partial.receive); err != nil {
		return false, err
	}
	if err := tmp.Chmod(FILE_MODE); err != nil {
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	if err := s.manifest.save(tmp.Name(), relativeDir, key, partial.name); err != nil {
		return false, err
	}
	return true, nil
}

// manifestURL identifies a file between runs: outside the site, the query may be a signature that changes.
func (s *Scraper) manifestURL(file Download) string {
	target, err := url.Parse(file.URL)
	if err != nil || s.Client != nil && target.Host == s.Client.Base().Host {
		return file.URL
	}
	target.RawQuery, target.Fragment = "", ""
	return target.String()
}

func (s *Scraper) productFolder(original string) (string, error) {
	if s.FolderTemplate == nil {
		return sanitize(original), nil
	}
	date, title, found := strings.Cut(original, " - ")
	dateISO := ""
	if parsed, err := time.Parse("January 2006", strings.TrimSpace(date)); found && err == nil && strings.TrimSpace(title) != "" {
		date = strings.TrimSpace(date)
		dateISO = parsed.Format("2006-01")
		title = strings.TrimSpace(title)
	} else {
		date = ""
		title = original
	}
	fields := map[string]string{
		"DATE": date, "YEAR_ISO": dateISO, "TITLE": title, "ORIGINAL": original,
	}
	var result bytes.Buffer
	if err := s.FolderTemplate.Execute(&result, fields); err != nil {
		return "", fmt.Errorf("render folder template for %q: %w", original, err)
	}
	name := strings.TrimSpace(result.String())
	if name == "" || name == "." || name == ".." {
		return "", fmt.Errorf("folder template produced an invalid name for %q", original)
	}
	return sanitize(name), nil
}

// DownloadPlan downloads the files as they are received, until the channel is closed. A failure does not stop the others.
func DownloadPlan(ctx context.Context, scraper *Scraper, plan <-chan PlanItem) Result {
	var (
		mu     sync.Mutex
		result Result
		group  sync.WaitGroup
	)
	for range max(1, scraper.Concurrency) {
		group.Go(func() {
			for entry := range plan {
				if ctx.Err() != nil {
					continue // Interrupted: only empty the channel
				}
				downloaded, err := scraper.Download(ctx, entry)
				if err != nil && ctx.Err() != nil {
					continue
				}
				logger := log.With().Str("product", entry.Product.Title).Str("item", entry.Item.Title).
					Str("file", entry.Download.Name).Logger()
				mu.Lock()
				switch {
				case err != nil:
					logger.Warn().Err(err).Msg("download failed")
					result.Failures = append(result.Failures,
						fmt.Errorf("%s / %s / %s: %w", entry.Product.Title, entry.Item.Title, entry.Download.Name, err))
				case downloaded:
					result.Downloaded++
					logger.Info().Msg("downloaded")
				default:
					result.Skipped++
					logger.Debug().Msg("already exists")
				}
				mu.Unlock()
			}
		})
	}
	group.Wait()
	return result
}

func extension(contentType string) string {
	if contentType == "" || contentType == "application/octet-stream" {
		return ".zip"
	}
	if contentType == "image/jpeg" {
		return ".jpg" // The first one known by the system is usually .jfif
	}
	extensions, err := mime.ExtensionsByType(contentType)
	if err == nil {
		for _, ext := range extensions {
			if ext == ".zip" {
				return ext
			}
		}
		if len(extensions) > 0 {
			return extensions[0]
		}
	}
	return ".zip"
}

func responseFilename(file Download, response *http.Response, contentType string) string {
	name := file.Name
	if disposition := response.Header.Get("Content-Disposition"); disposition != "" {
		_, params, err := mime.ParseMediaType(disposition)
		if err == nil {
			if original := params["filename"]; original != "" { // Also set from filename*
				name = original
			}
		}
	}
	name = sanitize(filepath.Base(name))
	if fileExtension(name) == "" {
		name += extension(contentType)
	}
	return name
}

func matchesDownloadName(entry os.DirEntry, file Download) bool {
	name := entry.Name()
	if entry.IsDir() || strings.HasSuffix(name, PART_SUFFIX) {
		return false
	}
	if ext := fileExtension(file.Name); ext != "" {
		if !strings.EqualFold(fileExtension(name), ext) {
			return false
		}
	} else if isImagePath(name) != file.Image || isVideoPath(name) != file.Video {
		return false // The page gives no extension: at least do not mix an archive with its picture
	}
	aliases := []string{file.Name}
	if parsed, err := url.Parse(file.URL); err == nil {
		aliases = append(aliases, path.Base(parsed.Path))
	}
	candidate := normalizeFilename(name)
	return candidate != "" && lo.SomeBy(aliases, func(alias string) bool {
		return candidate == normalizeFilename(alias)
	})
}

// fileExtension ignores the dots that belong to a title, as in "1. Reaper" or "Base v1.5".
func fileExtension(name string) string {
	return reExtension.FindString(name)
}

func normalizeFilename(name string) string {
	name = strings.TrimSuffix(name, fileExtension(name))
	return strings.Map(func(char rune) rune {
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			return unicode.ToLower(char)
		}
		return -1
	}, name)
}

func sanitize(name string) string {
	name = strings.TrimSpace(strings.Trim(reUnsafe.ReplaceAllString(name, "_"), ". "))
	if name == "" {
		return "_"
	}
	return name
}
