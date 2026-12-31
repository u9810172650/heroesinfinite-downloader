package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/template"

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

const APP_NAME = "heroesinfinite-downloader"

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
	folderTemplate, err := template.New("folder").Option("missingkey=error").Parse(cfg.FolderTemplate)
	if err != nil {
		return fmt.Errorf("invalid --folder-template: %w", err)
	}
	loadedCookies, err := cookies.Load(cfg.CookiesFile, cfg.Cookie)
	if err != nil {
		return err
	}
	probe, err := site.NewClient(site.ClientOptions{BaseURL: cfg.BaseURL})
	if err != nil {
		return err
	}
	client, err := site.NewClient(site.ClientOptions{
		BaseURL:   cfg.BaseURL,
		Cookies:   cookies.ForHost(loadedCookies, probe.Base().Hostname()),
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
	if cfg.List {
		products, err := selectedProducts(ctx, scraper, cfg)
		if err != nil {
			return err
		}
		printProducts(products)
		return nil
	}
	plan, err := buildPlan(ctx, scraper, cfg)
	if err != nil {
		return err
	}
	if len(plan) == 0 {
		return errors.New("no downloadable files match the selection")
	}
	printPlan(plan)
	result, err := site.DownloadPlan(ctx, scraper, plan)
	log.Info().Int("downloaded", result.Downloaded).Int("skipped", result.Skipped).Msg("download complete")
	return err
}

func buildPlan(ctx context.Context, scraper *site.Scraper, cfg *config.Config) ([]site.PlanItem, error) {
	products, err := selectedProducts(ctx, scraper, cfg)
	if err != nil {
		return nil, err
	}

	itemFilters := lo.Map(cfg.Items, func(item string, _ int) string {
		return strings.ToLower(strings.TrimSpace(item))
	})
	var plan []site.PlanItem
	for _, product := range products {
		items, err := scraper.Items(ctx, product)
		if err != nil {
			return nil, err
		}
		matchedItem := false
		for _, item := range items {
			if len(itemFilters) > 0 && !lo.SomeBy(itemFilters, func(filter string) bool {
				return strings.Contains(strings.ToLower(item.Title), filter)
			}) {
				continue
			}
			matchedItem = true
			details, files, err := scraper.Files(ctx, product, item)
			if err != nil {
				return nil, err
			}
			if details.Title == "" {
				details.Title = item.Title
			}
			for _, file := range files {
				plan = append(plan, site.PlanItem{Product: product, Item: details, Download: file})
			}
		}
		if product.Image != "" && (len(itemFilters) == 0 || matchedItem) {
			image, err := scraper.ProductImage(product)
			if err != nil {
				return nil, err
			}
			plan = append(plan, site.PlanItem{Product: product, Download: image, ProductImage: true})
		}
	}
	return plan, nil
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
