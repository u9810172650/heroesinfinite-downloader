package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/SR-G/argweave"
	"github.com/SR-G/sul"
	"github.com/SR-G/sul/table"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/samber/lo"

	"heroesinfinite-downloader/internal/config"
	"heroesinfinite-downloader/internal/cookies"
	"heroesinfinite-downloader/internal/site"
)

const (
	APP_NAME   = "heroesinfinite-downloader"
	QUEUE_SIZE = 100
)

type planRow struct {
	Product  string
	Category string
	Item     string
	File     string
}

type productRow struct {
	Title string
	URL   string
}

func (row planRow) TableCells() []string {
	return []string{row.Product, row.Category, row.Item, row.File}
}

func (row productRow) TableCells() []string {
	return []string{row.Title, row.URL}
}

func main() {
	version := sul.NewVersion(APP_NAME)
	var cfg config.Config
	parser, err := argweave.New(&cfg, argweave.AppConfig{
		Name:        APP_NAME,
		Version:     version.GetVersion(),
		Description: "Downloads files from your Heroes Infinite library using browser-exported cookies.",
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	parser.ParseAndHandleExitIfNeeded(os.Args[1:])

	setupLogging(cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Info().Str("version", version.GetVersion()).Msg("starting")
	if redacted, err := parser.ConfigJSON(); err == nil {
		log.Debug().RawJSON("config", redacted).Msg("resolved configuration")
	}
	if err := run(ctx, &cfg); err != nil {
		log.Error().Err(err).Msg("failed")
		os.Exit(1)
	}
}

func setupLogging(level string) {
	parsed, err := zerolog.ParseLevel(strings.ToLower(level))
	if err != nil || level == "" {
		parsed = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(parsed)
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
}

func run(ctx context.Context, cfg *config.Config) error {
	folderTemplate, err := cfg.ParseFolderTemplate()
	if err != nil {
		return err
	}
	loadedCookies, err := cookies.Load(cfg.CookiesFile, cfg.Cookie)
	if err != nil {
		return err
	}
	client, err := site.NewClient(site.ClientOptions{
		BaseURL:   cfg.BaseURL,
		Cookies:   loadedCookies,
		Delay:     cfg.Delay,
		Jitter:    cfg.Jitter,
		Timeout:   cfg.Timeout,
		Retries:   cfg.Retries,
		UserAgent: cfg.UserAgent,
	})
	if err != nil {
		return err
	}
	scraper := &site.Scraper{
		Client: client, Output: cfg.Output, Concurrency: cfg.Concurrency, Force: cfg.Force, FolderTemplate: folderTemplate,
	}
	products, err := selectedProducts(ctx, scraper, cfg)
	if err != nil {
		return err
	}
	if cfg.List {
		printProducts(products)
		return nil
	}

	// Files are downloaded while the next pages are still being read
	queue := make(chan site.PlanItem, QUEUE_SIZE)
	var crawled crawlResult
	go func() {
		defer close(queue)
		crawled = crawl(ctx, scraper, products, cfg.Items, queue)
	}()
	result := site.DownloadPlan(ctx, scraper, queue) // Returns once the queue is closed, crawled is then complete
	failures := append(crawled.failures, result.Failures...)
	log.Info().Int("downloaded", result.Downloaded).Int("skipped", result.Skipped).Int("failed", len(failures)).Msg("download finished")
	if ctx.Err() != nil {
		return errors.New("interrupted")
	}
	if len(failures) > 0 {
		for _, failure := range failures {
			log.Error().Err(failure).Msg("not downloaded")
		}
		return fmt.Errorf("%d pages or files could not be downloaded", len(failures))
	}
	if crawled.files == 0 {
		return errors.New("no downloadable files match the selection")
	}
	return nil
}

type crawlResult struct {
	files    int
	failures []error
}

// crawl reads the pages of the products and queues their files. A page that fails does not stop the others.
func crawl(ctx context.Context, scraper *site.Scraper, products []site.Product, itemFilters []string, queue chan<- site.PlanItem) crawlResult {
	var result crawlResult
	fail := func(err error) {
		if ctx.Err() == nil {
			log.Warn().Err(err).Msg("page skipped or incomplete")
			result.failures = append(result.failures, err)
		}
	}
	for _, product := range products {
		var plan []site.PlanItem
		add := func(entry site.PlanItem) {
			select {
			case queue <- entry:
				plan = append(plan, entry)
			case <-ctx.Done():
			}
		}
		items, err := scraper.Items(ctx, product)
		if err != nil {
			fail(err)
		}
		matchedItem := false
		for _, item := range items {
			if ctx.Err() != nil {
				return result
			}
			if !matches(itemFilters, item.Title) {
				continue
			}
			matchedItem = true
			details, files, err := scraper.Files(ctx, product, item)
			if err != nil {
				fail(fmt.Errorf("%s: %w", product.Title, err))
			}
			for _, file := range files {
				add(site.PlanItem{Product: product, Item: details, Download: file})
			}
		}
		if product.Image != "" && (len(itemFilters) == 0 || matchedItem) {
			if image, err := scraper.ProductImage(product); err != nil {
				fail(err)
			} else {
				add(site.PlanItem{Product: product, Download: image, ProductImage: true})
			}
		}
		if ctx.Err() != nil {
			return result
		}
		result.files += len(plan)
		if len(plan) > 0 {
			printPlan(plan)
		}
	}
	return result
}

func selectedProducts(ctx context.Context, scraper *site.Scraper, cfg *config.Config) ([]site.Product, error) {
	products, err := scraper.Products(ctx)
	if err != nil {
		return nil, err
	}
	products = lo.Filter(products, func(product site.Product, _ int) bool {
		return matches(cfg.Products, product.Title, product.URL)
	})
	if len(products) == 0 {
		return nil, errors.New("no library products match the selection")
	}
	return products, nil
}

func matches(filters []string, values ...string) bool {
	if len(filters) == 0 {
		return true
	}
	for _, filter := range filters {
		needle := strings.ToLower(strings.TrimSpace(filter))
		if needle == "" {
			continue
		}
		for _, value := range values {
			if strings.Contains(strings.ToLower(value), needle) {
				return true
			}
		}
	}
	return false
}

func printPlan(plan []site.PlanItem) {
	tableView := table.NewTable[planRow]("Product", "Category", "Library item", "File")
	for _, entry := range plan {
		item := entry.Item.Title
		if entry.ProductImage {
			item = "Product image"
		}
		tableView.AddRows(planRow{
			Product:  entry.Product.Title,
			Category: entry.Item.Category,
			Item:     item,
			File:     entry.Download.Name,
		})
	}
	tableView.Print(os.Stdout)
}

func printProducts(products []site.Product) {
	tableView := table.NewTable[productRow]("Library product", "URL")
	for _, product := range products {
		tableView.AddRows(productRow{Title: product.Title, URL: product.URL})
	}
	tableView.Print(os.Stdout)
}
