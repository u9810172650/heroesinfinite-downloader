package site

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"
)

func TestProductImageValidation(t *testing.T) {
	client, err := NewClient(ClientOptions{BaseURL: "https://www.heroesinfinite.com"})
	if err != nil {
		t.Fatal(err)
	}
	scraper := Scraper{Client: client}
	image, err := scraper.ProductImage(Product{Title: "Product", Image: "https://kajabi-cdn.com/assets/cover%20image.jpg"})
	if err != nil || image.Name != "cover image.jpg" || !image.Image {
		t.Fatalf("image %#v, err %v", image, err)
	}
	_, err = scraper.ProductImage(Product{Title: "Product", Image: "https://example.org/cover.jpg"})
	if err == nil || !strings.Contains(err.Error(), "Product") {
		t.Fatalf("expected untrusted image error, got %v", err)
	}
}

func TestProductFolderTemplate(t *testing.T) {
	tests := []struct {
		name    string
		format  string
		product string
		want    string
		wantErr bool
	}{
		{"default", "Heroes Infinite - {{if .YEAR_ISO}}{{.YEAR_ISO}} - {{end}}{{.TITLE}}", "October 2026 - Sovereign DAUGHTERS OF THE CRUCIBLE - Guns and Rosaries", "Heroes Infinite - 2026-10 - Sovereign DAUGHTERS OF THE CRUCIBLE - Guns and Rosaries", false},
		{"original date", "{{.DATE}} - {{.TITLE}}", "January 2025 - A - B", "January 2025 - A - B", false},
		{"original name", "{{.ORIGINAL}}", "Undated Product", "Undated Product", false},
		{"undated default", "Heroes Infinite - {{if .YEAR_ISO}}{{.YEAR_ISO}} - {{end}}{{.TITLE}}", "Undated Product", "Heroes Infinite - Undated Product", false},
		{"invalid month", "{{if .DATE}}{{.DATE}}{{else}}{{.TITLE}}{{end}}", "Notamonth 2026 - Product", "Notamonth 2026 - Product", false},
		{"safe folder", "{{.TITLE}}", "October 2026 - A/B", "A_B", false},
		{"unknown field", "{{.UNKNOWN}}", "Product", "", true},
		{"empty result", "{{.DATE}}", "Product", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl := template.Must(template.New("folder").Option("missingkey=error").Parse(tt.format))
			scraper := Scraper{FolderTemplate: tmpl}
			got, err := scraper.productFolder(tt.product)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Fatalf("got %q, err %v; want %q, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestDownloadMovesOriginalProductFolderWithoutRequest(t *testing.T) {
	output := t.TempDir()
	original := "October 2026 - Product"
	oldPath := filepath.Join(output, original, "Heroes", "Item", "Archive.zip")
	if err := os.MkdirAll(filepath.Dir(oldPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldPath, []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	tmpl := template.Must(template.New("folder").Option("missingkey=error").Parse("Heroes Infinite - {{.YEAR_ISO}} - {{.TITLE}}"))
	scraper := &Scraper{Output: output, FolderTemplate: tmpl}
	downloaded, err := scraper.Download(context.Background(), PlanItem{
		Product:  Product{Title: original},
		Item:     Item{Title: "Item", Category: "Heroes"},
		Download: Download{Name: "Archive"},
	})
	if err != nil || downloaded {
		t.Fatalf("got downloaded=%v, err=%v", downloaded, err)
	}
	content, err := os.ReadFile(filepath.Join(output, "Heroes Infinite - 2026-10 - Product", "Heroes", "Item", "Archive.zip"))
	if err != nil || string(content) != "existing" {
		t.Fatalf("moved file content %q, err %v", content, err)
	}
}

func TestDownloadMovesProductImageFromOriginalFolder(t *testing.T) {
	output := t.TempDir()
	original := "October 2026 - Product"
	oldPath := filepath.Join(output, original, "cover.jpg")
	if err := os.MkdirAll(filepath.Dir(oldPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldPath, []byte("cover"), 0o644); err != nil {
		t.Fatal(err)
	}
	tmpl := template.Must(template.New("folder").Parse("Heroes Infinite - {{.YEAR_ISO}} - {{.TITLE}}"))
	scraper := &Scraper{Output: output, FolderTemplate: tmpl}
	downloaded, err := scraper.Download(context.Background(), PlanItem{
		Product: Product{Title: original}, ProductImage: true,
		Download: Download{Name: "cover.jpg", Image: true},
	})
	if err != nil || downloaded {
		t.Fatalf("got downloaded=%v, err=%v", downloaded, err)
	}
	content, err := os.ReadFile(filepath.Join(output, "Heroes Infinite - 2026-10 - Product", "cover.jpg"))
	if err != nil || string(content) != "cover" {
		t.Fatalf("moved image content %q, err %v", content, err)
	}
}

func TestScraperBuildsPlanAndDownloadsFiles(t *testing.T) {
	var server *httptest.Server
	imageRequests := 0
	server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/library":
			_, _ = writer.Write([]byte(`<div class="products__list"><div class="product">
				<a href="/products/sample"><h4 class="product__title">Sample Product</h4></a>
			</div></div>`))
		case "/products/sample":
			_, _ = writer.Write([]byte(`<div class="syllabus__item"><a href="/products/sample/posts/1">
				<p class="syllabus__title">Sample Item</p></a></div>`))
		case "/products/sample/posts/1":
			_, _ = writer.Write([]byte(`<div id="section-post_player"><div class="player__video">
				<img class="thumb" src="/images/0d00_Reaper-CLOSE.jpg"></div></div>
				<div id="section-post_body"><div class="panel__block">
				<h1 class="panel__title">Sample Item</h1><h5 class="panel__sub-title">Heroes</h5>
				<p><img src="/images/hash_original-name.jpg"></p></div></div>
				<a class="downloads__download" href="/courses/downloads/1/archive">
				<div class="media-body">Sample Archive</div></a>`))
		case "/courses/downloads/1/archive":
			writer.Header().Set("Content-Type", "application/zip")
			writer.Header().Set("Content-Disposition", `attachment; filename="Sample-Archive.zip"`)
			_, _ = writer.Write([]byte("archive bytes"))
		case "/images/hash_original-name.jpg", "/images/0d00_Reaper-CLOSE.jpg":
			imageRequests++
			writer.Header().Set("Content-Type", "image/jpeg")
			_, _ = writer.Write([]byte("image bytes"))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client, err := NewClient(ClientOptions{BaseURL: server.URL, UserAgent: "test"})
	if err != nil {
		t.Fatal(err)
	}
	scraper := &Scraper{Client: client, Output: t.TempDir(), Concurrency: 1}
	ctx := context.Background()

	products, err := scraper.Products(ctx)
	if err != nil {
		t.Fatal(err)
	}
	items, err := scraper.Items(ctx, products[0])
	if err != nil {
		t.Fatal(err)
	}
	details, files, err := scraper.Files(ctx, products[0], items[0])
	if err != nil || len(files) != 3 || details.Category != "Heroes" || details.Title != "Sample Item" {
		t.Fatalf("downloads %#v, err %v", files, err)
	}

	for _, file := range files {
		downloaded, err := scraper.Download(ctx, PlanItem{Product: products[0], Item: details, Download: file})
		if err != nil || !downloaded {
			t.Fatalf("file %q: downloaded %v, err %v", file.Name, downloaded, err)
		}
	}
	dir := filepath.Join(scraper.Output, "Sample Product", "Heroes", "Sample Item")
	path := filepath.Join(dir, "Sample-Archive.zip")
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "archive bytes" {
		t.Fatalf("content %q, err %v", content, err)
	}
	content, err = os.ReadFile(filepath.Join(dir, "hash_original-name.jpg"))
	if err != nil || string(content) != "image bytes" {
		t.Fatalf("image content %q, err %v", content, err)
	}
	content, err = os.ReadFile(filepath.Join(dir, "0d00_Reaper-CLOSE.jpg"))
	if err != nil || string(content) != "image bytes" {
		t.Fatalf("player image content %q, err %v", content, err)
	}

	for _, file := range files {
		downloaded, err := scraper.Download(ctx, PlanItem{Product: products[0], Item: details, Download: file})
		if err != nil || downloaded {
			t.Fatalf("repeat %q got downloaded=%v, err=%v", file.Name, downloaded, err)
		}
	}
	if imageRequests != 2 {
		t.Fatalf("images were requested %d times, want 2", imageRequests)
	}
}

func TestBasesAreSavedDirectlyUnderCategory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/zip")
		_, _ = writer.Write([]byte("archive bytes"))
	}))
	defer server.Close()

	client, err := NewClient(ClientOptions{BaseURL: server.URL, UserAgent: "test"})
	if err != nil {
		t.Fatal(err)
	}
	scraper := &Scraper{Client: client, Output: t.TempDir(), Concurrency: 1}
	_, err = scraper.Download(context.Background(), PlanItem{
		Product: Product{Title: "Sample Product"},
		Item:    Item{Title: "Hybrid Bases", Category: "Bases", URL: server.URL + "/item"},
		Download: Download{
			Name: "STL_Hybrid_bases_Supported",
			URL:  server.URL + "/courses/downloads/1/archive",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(scraper.Output, "Sample Product", "Bases", "STL_Hybrid_bases_Supported.zip")); err != nil {
		t.Fatalf("base archive not saved directly under category: %v", err)
	}
}

func TestDownloadMovesLegacyFileWithoutRequestingItAgain(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		requests++
		writer.Header().Set("Content-Type", "application/zip")
		_, _ = writer.Write([]byte("unexpected redownload"))
	}))
	defer server.Close()

	client, err := NewClient(ClientOptions{BaseURL: server.URL, UserAgent: "test"})
	if err != nil {
		t.Fatal(err)
	}
	output := t.TempDir()
	legacyPath := filepath.Join(output, "Sample Product", "Sample Item", "STL_Sample_Item.zip")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyPath, []byte("existing archive"), 0o644); err != nil {
		t.Fatal(err)
	}

	scraper := &Scraper{Client: client, Output: output, Concurrency: 1}
	downloaded, err := scraper.Download(context.Background(), PlanItem{
		Product: Product{Title: "Sample Product"},
		Item:    Item{Title: "Sample Item", Category: "Heroes"},
		Download: Download{
			Name: "STL_Sample_Item",
			URL:  server.URL + "/courses/downloads/1/stl_sample_item",
		},
	})
	if err != nil || downloaded {
		t.Fatalf("got downloaded=%v, err=%v", downloaded, err)
	}
	if requests != 0 {
		t.Fatalf("made %d requests for an existing download", requests)
	}
	movedPath := filepath.Join(output, "Sample Product", "Heroes", "Sample Item", "STL_Sample_Item.zip")
	content, err := os.ReadFile(movedPath)
	if err != nil || string(content) != "existing archive" {
		t.Fatalf("moved file content %q, err %v", content, err)
	}
}

func TestDownloadRejectsHTMLInsteadOfFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/html")
		_, _ = writer.Write([]byte("<html>sign in</html>"))
	}))
	defer server.Close()

	client, err := NewClient(ClientOptions{BaseURL: server.URL, UserAgent: "test"})
	if err != nil {
		t.Fatal(err)
	}

	scraper := &Scraper{Client: client, Output: t.TempDir(), Concurrency: 1}
	_, err = scraper.Download(context.Background(), PlanItem{
		Product: Product{Title: "Product"},
		Item:    Item{Title: "Item", URL: server.URL + "/item"},
		Download: Download{
			Name: "Archive",
			URL:  server.URL + "/download",
		},
	})
	if err == nil || !strings.Contains(err.Error(), "HTML page") {
		t.Fatalf("expected HTML response rejection, got %v", err)
	}
}

func TestSameHostRedirectAllowsHTTPSFileCDNOnly(t *testing.T) {
	checkRedirect := sameHostRedirect("www.heroesinfinite.com")
	cdnURL, _ := url.Parse("https://files.example.org/archive.zip")
	fileRedirect := &http.Request{URL: cdnURL}
	downloadURL, _ := url.Parse("https://www.heroesinfinite.com/courses/downloads/42/archive")
	if err := checkRedirect(fileRedirect, []*http.Request{{URL: downloadURL}}); err != nil {
		t.Fatalf("expected HTTPS file redirect to be allowed, got %v", err)
	}

	pageURL, _ := url.Parse("https://www.heroesinfinite.com/products/example")
	if err := checkRedirect(fileRedirect, []*http.Request{{URL: pageURL}}); err == nil {
		t.Fatal("expected a foreign redirect from a page to be rejected")
	}

	imageURL, _ := url.Parse("https://www.heroesinfinite.com/images/original.jpg")
	if err := checkRedirect(fileRedirect, []*http.Request{{URL: imageURL}}); err != nil {
		t.Fatalf("expected HTTPS image redirect to be allowed, got %v", err)
	}

	insecureURL, _ := url.Parse("http://files.example.org/archive.zip")
	if err := checkRedirect(&http.Request{URL: insecureURL}, []*http.Request{{URL: downloadURL}}); err == nil {
		t.Fatal("expected an insecure file redirect to be rejected")
	}
}
