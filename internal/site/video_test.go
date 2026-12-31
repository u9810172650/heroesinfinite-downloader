package site

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type videoRoundTripper func(*http.Request) (*http.Response, error)

func (f videoRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestParsePostVideos(t *testing.T) {
	base, _ := url.Parse("https://www.heroesinfinite.com")
	_, files, err := ParsePost([]byte(`
		<div id="section-post_player"><div class="player__video">
		  <div class="wistia_embed wistia_async_20j9bhggzr">
		    <video src="blob:https://www.heroesinfinite.com/player"><source src="https://fast.wistia.com/embed/medias/20j9bhggzr.m3u8?start_position=12"></video>
		  </div>
		  <iframe src="https://fast.wistia.net/embed/iframe/20j9bhggzr"></iframe>
		</div></div>
		<div id="section-post_body"><div class="panel__block"><h1 class="panel__title">Line Up</h1>
		  <video><source src="/videos/stream.m3u8"><source src="/videos/example.mp4"></video>
		</div></div>`), base)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].WistiaID != "20j9bhggzr" || files[1].Name != "example.mp4" || !files[1].Video {
		t.Fatalf("unexpected videos: %#v", files)
	}
}

func TestDownloadDirectVideo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/item":
			_, _ = writer.Write([]byte(`<div id="section-post_body"><div class="panel__block"><h1 class="panel__title">Lesson</h1><h5 class="panel__sub-title">Heroes</h5><video src="/video/demo.mp4"></video></div></div>`))
		case "/video/demo.mp4":
			writer.Header().Set("Content-Type", "video/mp4")
			_, _ = writer.Write([]byte("direct video"))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	scraper := Scraper{Client: client, Output: t.TempDir()}
	product := Product{Title: "Product", URL: server.URL}
	item, files, err := scraper.Files(context.Background(), product, Item{Title: "Lesson", URL: server.URL + "/item"})
	if err != nil || len(files) != 1 {
		t.Fatalf("files %#v, err %v", files, err)
	}
	downloaded, err := scraper.Download(context.Background(), PlanItem{Product: product, Item: item, Download: files[0]})
	if err != nil || !downloaded {
		t.Fatalf("downloaded %v, err %v", downloaded, err)
	}
	data, err := os.ReadFile(filepath.Join(scraper.Output, "Product", "Heroes", "Lesson", "demo.mp4"))
	if err != nil || string(data) != "direct video" {
		t.Fatalf("video content %q, err %v", data, err)
	}
}

func TestParsePostRejectsUnsupportedVideo(t *testing.T) {
	base, _ := url.Parse("https://www.heroesinfinite.com")
	for _, source := range []string{"https://example.org/video.mp4", "/video/stream.m3u8"} {
		_, _, err := ParsePost([]byte(`<div id="section-post_body"><div class="panel__block"><h1 class="panel__title">Item</h1><video src="`+source+`"></video></div></div>`), base)
		if err == nil {
			t.Fatalf("expected error for %q", source)
		}
	}
	_, _, err := ParsePost([]byte(`<div id="section-post_player"><div class="player__video"><div class="wistia_async_invalid"></div></div></div>`), base)
	if err == nil {
		t.Fatal("expected an error for an invalid Wistia ID")
	}
}

func TestDownloadRejectsNonVideoContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"error":"unavailable"}`))
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	scraper := Scraper{Client: client, Output: t.TempDir()}
	_, err = scraper.Download(context.Background(), PlanItem{
		Product:  Product{Title: "Product"},
		Item:     Item{Title: "Lesson", Category: "Videos"},
		Download: Download{Name: "video.mp4", URL: server.URL + "/video.mp4", Video: true},
	})
	if err == nil || !strings.Contains(err.Error(), "unexpected content type") {
		t.Fatalf("expected video content type error, got %v", err)
	}
}

func TestVideoRedirectsStayOnTrustedHosts(t *testing.T) {
	check := sameHostRedirect("www.heroesinfinite.com")
	original, _ := url.Parse("https://www.heroesinfinite.com/videos/clip.mp4")
	for _, test := range []struct {
		target string
		allow  bool
	}{
		{"https://embed-ssl.wistia.com/deliveries/clip.bin", true},
		{"https://video.kajabi-cdn.com/clip.mp4", true},
		{"https://example.org/clip.mp4", false},
		{"http://embed-ssl.wistia.com/clip.mp4", false},
	} {
		target, _ := url.Parse(test.target)
		err := check(&http.Request{URL: target}, []*http.Request{{URL: original}})
		if (err == nil) != test.allow {
			t.Errorf("redirect to %s: %v", test.target, err)
		}
	}
}

func TestWistiaVideoDownload(t *testing.T) {
	client, err := NewClient(ClientOptions{BaseURL: "https://www.heroesinfinite.com", Cookies: []*http.Cookie{{Name: "session", Value: "test"}}})
	if err != nil {
		t.Fatal(err)
	}
	videoRequests := 0
	client.http.Transport = videoRoundTripper(func(request *http.Request) (*http.Response, error) {
		body, contentType := "", "text/html"
		switch request.URL.String() {
		case "https://www.heroesinfinite.com/products/example/posts/1":
			body = `<div id="section-post_player"><div class="player__video"><div class="wistia_embed wistia_async_20j9bhggzr"></div></div></div>
				<div id="section-post_body"><div class="panel__block"><h1 class="panel__title">Line Up</h1><h5 class="panel__sub-title">Videos</h5></div></div>`
		case "https://fast.wistia.com/embed/medias/20j9bhggzr.json":
			contentType = "application/json"
			body = `{"media":{"name":"file-uploads/sites/video/Line-Up.mp4","assets":[
				{"url":"https://embed-ssl.wistia.com/deliveries/low.bin","container":"mp4","height":360,"bitrate":800,"status":2},
				{"url":"https://embed-ssl.wistia.com/deliveries/high.bin","container":"mp4","height":1080,"bitrate":4000,"status":2},
				{"url":"https://embed-ssl.wistia.com/deliveries/unready.bin","container":"mp4","height":2160,"bitrate":8000,"status":1}
			]}}`
		case "https://embed-ssl.wistia.com/deliveries/high.bin":
			if request.Referer() != "https://www.heroesinfinite.com/products/example/posts/1" || request.Header.Get("Cookie") != "" {
				t.Errorf("unexpected video request headers: %v", request.Header)
			}
			videoRequests++
			contentType, body = "video/mp4", "video bytes"
		default:
			return nil, fmt.Errorf("unexpected request %s", request.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{contentType}}, Body: io.NopCloser(strings.NewReader(body)), Request: request}, nil
	})
	output := t.TempDir()
	scraper := &Scraper{Client: client, Output: output}
	product := Product{Title: "October 2026 - Product", URL: "https://www.heroesinfinite.com/products/example"}
	item, files, err := scraper.Files(context.Background(), product, Item{Title: "Line Up", URL: product.URL + "/posts/1"})
	if err != nil || len(files) != 1 || files[0].Name != "Line-Up.mp4" {
		t.Fatalf("files %#v, err %v", files, err)
	}
	dir := filepath.Join(output, product.Title, "Videos", "Line Up")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Line-Up.jpg"), []byte("image"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := PlanItem{Product: product, Item: item, Download: files[0]}
	downloaded, err := scraper.Download(context.Background(), plan)
	if err != nil || !downloaded {
		t.Fatalf("downloaded %v, err %v", downloaded, err)
	}
	content, err := os.ReadFile(filepath.Join(dir, "Line-Up.mp4"))
	if err != nil || string(content) != "video bytes" {
		t.Fatalf("video content %q, err %v", content, err)
	}
	downloaded, err = scraper.Download(context.Background(), plan)
	if err != nil || downloaded || videoRequests != 1 {
		t.Fatalf("repeat downloaded %v, err %v, requests %d", downloaded, err, videoRequests)
	}
}

func TestWistiaRejectsUnavailableOrUntrustedAssets(t *testing.T) {
	for _, body := range []string{
		`{"media":{"assets":[]}}`,
		`{"media":{"assets":[{"url":"https://example.org/video.mp4","container":"mp4","height":1080,"status":2}]}}`,
		`not json`,
	} {
		client, err := NewClient(ClientOptions{BaseURL: "https://www.heroesinfinite.com"})
		if err != nil {
			t.Fatal(err)
		}
		client.http.Transport = videoRoundTripper(func(request *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: request}, nil
		})
		scraper := Scraper{Client: client}
		_, err = scraper.resolveWistia(context.Background(), Download{WistiaID: "20j9bhggzr", URL: "https://fast.wistia.com/embed/medias/20j9bhggzr.json"}, "")
		if err == nil {
			t.Fatalf("expected error for metadata %q", body)
		}
	}
}
