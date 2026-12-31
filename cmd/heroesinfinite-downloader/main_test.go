package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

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
