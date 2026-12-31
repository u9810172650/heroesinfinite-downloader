package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"heroesinfinite-downloader/internal/config"
	"heroesinfinite-downloader/internal/site"
)

func TestRunUsesConfiguredProductFolderTemplate(t *testing.T) {
	imageRequests := 0
	imageReferer := ""
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/library":
			_, _ = writer.Write([]byte(`<div class="products__list"><div class="product"><a href="/products/test"><div class="product__image"><img src="/images/2f41cd2-0fac-c1c7-c625-3be5a0bf0b0_Sovereign-Tier.jpg"></div><h4 class="product__title">October 2026 - Product</h4></a></div></div>`))
		case "/products/test":
			_, _ = writer.Write([]byte(`<div class="syllabus__item"><a href="/products/test/posts/1"><p class="syllabus__title">Item</p></a></div>`))
		case "/products/test/posts/1":
			_, _ = writer.Write([]byte(`<div id="section-post_body"><div class="panel__block"><h1 class="panel__title">Item</h1><h5 class="panel__sub-title">Heroes</h5></div></div><a class="downloads__download" href="/courses/downloads/1/archive"><div class="media-body">Archive</div></a>`))
		case "/courses/downloads/1/archive":
			writer.Header().Set("Content-Type", "application/zip")
			_, _ = writer.Write([]byte("archive"))
		case "/images/2f41cd2-0fac-c1c7-c625-3be5a0bf0b0_Sovereign-Tier.jpg":
			imageRequests++
			imageReferer = request.Referer()
			writer.Header().Set("Content-Type", "image/jpeg")
			_, _ = writer.Write([]byte("cover"))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	output := t.TempDir()
	cfg := &config.Config{
		BaseURL: server.URL, Cookie: "session=test", Output: output, Concurrency: 1,
		FolderTemplate: "{{.DATE}} / {{.TITLE}}", Items: []string{"Item"},
	}
	err := run(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(output, "October 2026 _ Product", "Heroes", "Item", "Archive.zip"))
	if err != nil || string(content) != "archive" {
		t.Fatalf("downloaded content %q, err %v", content, err)
	}
	content, err = os.ReadFile(filepath.Join(output, "October 2026 _ Product", "2f41cd2-0fac-c1c7-c625-3be5a0bf0b0_Sovereign-Tier.jpg"))
	if err != nil || string(content) != "cover" || imageReferer != server.URL+"/library" {
		t.Fatalf("cover content %q, err %v, referer %q", content, err, imageReferer)
	}
	if err := run(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if imageRequests != 1 {
		t.Fatalf("cover requested %d times, want 1", imageRequests)
	}
	cfg.Items = []string{"nonmatching"}
	if err := run(context.Background(), cfg); err == nil {
		t.Fatal("expected an error for an unmatched lesson selection")
	}
	if imageRequests != 1 {
		t.Fatalf("cover requested for an unmatched lesson: %d requests", imageRequests)
	}
}

func TestSelectedProductsOnlyFetchesLibraryPage(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		if request.URL.Path != "/library" {
			http.NotFound(writer, request)
			return
		}
		_, _ = writer.Write([]byte(`
			<div class="products__list">
			  <div class="product"><a href="/products/november">
			    <h4 class="product__title">November Collection</h4>
			  </a></div>
			  <div class="product"><a href="/products/october">
			    <h4 class="product__title">October Collection</h4>
			  </a></div>
			</div>`))
	}))
	defer server.Close()

	client, err := site.NewClient(site.ClientOptions{BaseURL: server.URL, UserAgent: "test"})
	if err != nil {
		t.Fatal(err)
	}
	scraper := &site.Scraper{Client: client}
	products, err := selectedProducts(context.Background(), scraper, &config.Config{
		Products: []string{"November"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if requests != 1 || len(products) != 1 || products[0].Title != "November Collection" {
		t.Fatalf("requests=%d, products=%#v", requests, products)
	}
}

func TestRunContinuesAfterFailuresAndDownloadsWhileReadingPages(t *testing.T) {
	archiveRequested := make(chan struct{})
	var once sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		post := func(title, content string) {
			_, _ = fmt.Fprintf(writer, `<div id="section-post_body"><div class="panel__block"><h1 class="panel__title">%s</h1>%s</div></div>
				<a class="downloads__download" href="/courses/downloads/%s"><div class="media-body">%s</div></a>`, title, content, title, title)
		}
		switch request.URL.Path {
		case "/library":
			_, _ = writer.Write([]byte(`<div class="products__list">
				<div class="product"><a href="/products/broken"><h4 class="product__title">Broken</h4></a></div>
				<div class="product"><a href="/products/good"><h4 class="product__title">Good</h4></a></div></div>`))
		case "/products/good":
			for _, item := range []string{"video", "missing", "last"} {
				_, _ = fmt.Fprintf(writer, `<div class="syllabus__item"><a href="/posts/%s"><p class="syllabus__title">%s</p></a></div>`, item, item)
			}
		case "/posts/video":
			post("video", `<video src="/stream.m3u8"></video>`)
		case "/posts/last":
			select {
			case <-archiveRequested:
			case <-time.After(5 * time.Second):
				t.Error("no download was started before the last page")
			}
			post("last", "")
		case "/courses/downloads/video", "/courses/downloads/last":
			once.Do(func() { close(archiveRequested) })
			writer.Header().Set("Content-Type", "application/zip")
			_, _ = writer.Write([]byte("archive"))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	output := t.TempDir()
	err := run(context.Background(), &config.Config{
		BaseURL: server.URL, Cookie: "session=test", Output: output, Concurrency: 1, FolderTemplate: "{{.TITLE}}",
	})
	if err == nil || !strings.Contains(err.Error(), "3 pages or files") {
		t.Fatalf("expected 3 failures, got %v", err)
	}
	for _, name := range []string{"video", "last"} {
		if _, err := os.Stat(filepath.Join(output, "Good", "Uncategorized", name, name+".zip")); err != nil {
			t.Error(err)
		}
	}
}
