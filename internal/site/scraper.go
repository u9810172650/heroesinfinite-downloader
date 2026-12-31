package site

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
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

	"github.com/rs/zerolog/log"
	"github.com/samber/lo"
	"golang.org/x/sync/errgroup"
)

const (
	LIBRARY_PATH = "/library"
	DIR_MODE     = 0o755
	FILE_MODE    = 0o644
	PART_SUFFIX  = ".part"
)

var reUnsafe = regexp.MustCompile(`[\x00-\x1f/\\:*?"<>|]+`)

type Scraper struct {
	Client         *Client
	Output         string
	Concurrency    int
	Force          bool
	FolderTemplate *template.Template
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
}

func (s *Scraper) Products(ctx context.Context) ([]Product, error) {
	body, err := s.Client.GetBytes(ctx, LIBRARY_PATH, "")
	if err != nil {
		return nil, fmt.Errorf("fetch library: %w", err)
	}
	return ParseProducts(body, s.Client.Base())
}

func (s *Scraper) ProductImage(product Product) (Download, error) {
	target, err := assetURL(s.Client.Base(), product.Image)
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
	body, err := s.Client.GetBytes(ctx, product.URL, s.Client.Base().JoinPath(LIBRARY_PATH).String())
	if err != nil {
		return nil, fmt.Errorf("fetch product %q: %w", product.Title, err)
	}
	return ParseItems(body, s.Client.Base())
}

func (s *Scraper) Files(ctx context.Context, product Product, item Item) (Item, []Download, error) {
	body, err := s.Client.GetBytes(ctx, item.URL, product.URL)
	if err != nil {
		return item, nil, fmt.Errorf("fetch item %q: %w", item.Title, err)
	}
	details, files, err := ParsePost(body, s.Client.Base())
	if err != nil {
		return item, nil, fmt.Errorf("parse item %q: %w", item.Title, err)
	}
	for i := range files {
		if files[i].WistiaID != "" {
			files[i], err = s.resolveWistia(ctx, files[i], item.URL)
			if err != nil {
				return item, nil, fmt.Errorf("resolve video for item %q: %w", item.Title, err)
			}
		}
	}
	if details.Title != "" {
		item.Title = details.Title
	}
	item.Category = details.Category
	return item, files, nil
}

func (s *Scraper) Download(ctx context.Context, planItem PlanItem) (bool, error) {
	productFolder, err := s.productFolder(planItem.Product.Title)
	if err != nil {
		return false, err
	}
	dir := filepath.Join(s.Output, productFolder)
	category := planItem.Item.Category
	if !planItem.ProductImage {
		if category == "" {
			category = "Uncategorized"
		}
		dir = filepath.Join(dir, sanitize(category))
		if !strings.EqualFold(category, "bases") {
			dir = filepath.Join(dir, sanitize(planItem.Item.Title))
		}
	}
	if err := os.MkdirAll(dir, DIR_MODE); err != nil {
		return false, err
	}
	if !s.Force && alreadyExists(dir, planItem.Download) {
		return false, nil
	}
	if !s.Force {
		originalDir := filepath.Join(s.Output, sanitize(planItem.Product.Title))
		var legacyDirs []string
		if !planItem.ProductImage {
			legacyDirs = append(legacyDirs, filepath.Join(s.Output, productFolder, sanitize(planItem.Item.Title)))
		}
		if originalDir != filepath.Join(s.Output, productFolder) {
			if planItem.ProductImage {
				legacyDirs = append(legacyDirs, originalDir)
			} else {
				originalCategoryDir := filepath.Join(originalDir, sanitize(category))
				if !strings.EqualFold(category, "bases") {
					originalCategoryDir = filepath.Join(originalCategoryDir, sanitize(planItem.Item.Title))
				}
				legacyDirs = append(legacyDirs, originalCategoryDir, filepath.Join(originalDir, sanitize(planItem.Item.Title)))
			}
		}
		for _, legacyDir := range legacyDirs {
			if legacyDir == dir {
				continue
			}
			moved, err := migrateExisting(legacyDir, dir, planItem.Download)
			if err != nil {
				return false, err
			}
			if moved {
				return false, nil
			}
		}
	}

	var response *http.Response
	if planItem.Download.Image {
		referer := planItem.Item.URL
		if planItem.ProductImage {
			referer = s.Client.Base().JoinPath(LIBRARY_PATH).String()
		}
		response, err = s.Client.DoImage(ctx, planItem.Download.URL, referer)
	} else if planItem.Download.Video {
		response, err = s.Client.DoVideo(ctx, planItem.Download.URL, planItem.Item.URL)
	} else {
		response, err = s.Client.Do(ctx, http.MethodGet, planItem.Download.URL, planItem.Item.URL)
	}
	if err != nil {
		return false, err
	}
	defer response.Body.Close()

	contentType, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if contentType == "text/html" || contentType == "application/xhtml+xml" {
		return false, errors.New("download endpoint returned an HTML page instead of a file")
	}
	if planItem.Download.Image && !strings.HasPrefix(contentType, "image/") {
		return false, fmt.Errorf("image URL returned unexpected content type %q", contentType)
	}
	if planItem.Download.Video && !strings.HasPrefix(contentType, "video/") && contentType != "application/octet-stream" {
		return false, fmt.Errorf("video URL returned unexpected content type %q", contentType)
	}
	name := responseFilename(planItem.Download, response, contentType)
	if planItem.Download.Video {
		name = sanitize(planItem.Download.Name)
	}
	if name == "." || name == "" {
		return false, errors.New("download response did not provide a usable filename")
	}

	tmp, err := os.CreateTemp(dir, sanitize(planItem.Download.Name)+"-*"+PART_SUFFIX)
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, response.Body); err != nil {
		_ = tmp.Close()
		return false, err
	}
	if err := tmp.Chmod(FILE_MODE); err != nil {
		_ = tmp.Close()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
		return false, err
	}
	return true, nil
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

func DownloadPlan(ctx context.Context, scraper *Scraper, plan []PlanItem) (Result, error) {
	var (
		mu     sync.Mutex
		result Result
		group  errgroup.Group
	)
	group.SetLimit(scraper.Concurrency)
	for _, entry := range plan {
		entry := entry
		group.Go(func() error {
			downloaded, err := scraper.Download(ctx, entry)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				log.Error().Err(err).
					Str("product", entry.Product.Title).
					Str("item", entry.Item.Title).
					Str("file", entry.Download.Name).
					Msg("download failed")
				return fmt.Errorf("%s / %s / %s: %w", entry.Product.Title, entry.Item.Title, entry.Download.Name, err)
			}
			if downloaded {
				result.Downloaded++
				log.Info().Str("file", entry.Download.Name).Str("item", entry.Item.Title).Msg("downloaded")
			} else {
				result.Skipped++
				log.Debug().Str("file", entry.Download.Name).Str("item", entry.Item.Title).Msg("already exists")
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return result, err
	}
	return result, nil
}

func extension(contentType string) string {
	if contentType == "" || contentType == "application/octet-stream" {
		return ".zip"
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
			if original := lo.CoalesceOrEmpty(params["filename*"], params["filename"]); original != "" {
				name = original
			}
		}
	}
	name = sanitize(filepath.Base(name))
	if filepath.Ext(name) == "" {
		name += extension(contentType)
	}
	return name
}

func alreadyExists(dir string, file Download) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	return lo.SomeBy(entries, func(entry os.DirEntry) bool {
		return matchesDownloadName(entry, file)
	})
}

func migrateExisting(sourceDir, targetDir string, file Download) (bool, error) {
	entries, err := os.ReadDir(sourceDir)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if !matchesDownloadName(entry, file) {
			continue
		}
		source := filepath.Join(sourceDir, entry.Name())
		target := filepath.Join(targetDir, entry.Name())
		if _, err := os.Stat(target); err == nil {
			return false, fmt.Errorf("cannot preserve existing file %q: target already exists", target)
		} else if !os.IsNotExist(err) {
			return false, err
		}
		if err := os.Rename(source, target); err != nil {
			return false, fmt.Errorf("move existing download %q: %w", source, err)
		}
		log.Info().Str("file", entry.Name()).Msg("reused existing download")
		return true, nil
	}
	return false, nil
}

func matchesDownloadName(entry os.DirEntry, file Download) bool {
	if entry.IsDir() || strings.HasSuffix(entry.Name(), PART_SUFFIX) {
		return false
	}
	if file.Video && !strings.EqualFold(filepath.Ext(entry.Name()), filepath.Ext(file.Name)) {
		return false
	}
	aliases := []string{file.Name}
	if parsed, err := url.Parse(file.URL); err == nil {
		aliases = append(aliases, path.Base(parsed.Path))
	}
	candidate := normalizeFilename(entry.Name())
	if candidate == "" {
		return false
	}
	return lo.SomeBy(aliases, func(alias string) bool {
		return candidate == normalizeFilename(alias)
	})
}

func normalizeFilename(name string) string {
	name = strings.TrimSuffix(name, filepath.Ext(name))
	var normalized strings.Builder
	for _, char := range strings.ToLower(name) {
		if char >= 'a' && char <= 'z' || char >= '0' && char <= '9' {
			normalized.WriteRune(char)
		}
	}
	return normalized.String()
}

func sanitize(name string) string {
	name = strings.TrimSpace(strings.Trim(reUnsafe.ReplaceAllString(name, "_"), ". "))
	if name == "" {
		return "_"
	}
	return name
}
