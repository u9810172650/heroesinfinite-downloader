package site

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testScraper(t *testing.T, options ClientOptions, handler http.HandlerFunc) (*Scraper, string) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	options.BaseURL = server.URL
	client, err := NewClient(options)
	if err != nil {
		t.Fatal(err)
	}
	return &Scraper{Client: client, Output: t.TempDir(), Concurrency: 2}, server.URL
}

func archive(name, url string) PlanItem {
	return PlanItem{Product: Product{Title: "P"}, Item: Item{Title: "I", Category: "C"}, Download: Download{Name: name, URL: url}}
}

func mustDownload(t *testing.T, scraper *Scraper, entry PlanItem, want bool) {
	t.Helper()
	got, err := scraper.Download(context.Background(), entry)
	if err != nil || got != want {
		t.Fatalf("%s: downloaded=%v, err=%v, want %v", entry.Download.Name, got, err, want)
	}
}

func assertFile(t *testing.T, scraper *Scraper, name, want string) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(scraper.Output, "P", "C", "I", name))
	if err != nil || string(content) != want {
		t.Fatalf("%s: content %q, err %v, want %q", name, content, err, want)
	}
}

func TestInterruptedDownload(t *testing.T) {
	content := strings.Repeat("0123456789", 1000)
	for _, test := range []struct {
		name       string
		etag       string // Of the first response, then of the next ones
		nextETag   string
		wantRange  string
		wantStatus int
	}{
		{"resumed", `"a"`, `"a"`, "bytes=4000-", http.StatusPartialContent},
		{"changed file restarts", `"a"`, `"b"`, "bytes=4000-", http.StatusOK},
		{"no validator restarts", "", "", "", http.StatusOK},
	} {
		t.Run(test.name, func(t *testing.T) {
			requests := 0
			scraper, url := testScraper(t, ClientOptions{Retries: 1}, func(w http.ResponseWriter, r *http.Request) {
				requests++
				w.Header().Set("Content-Type", "application/zip")
				if requests == 1 {
					w.Header().Set("Content-Disposition", `attachment; filename="server.zip"`)
					if test.etag != "" {
						w.Header().Set("ETag", test.etag)
					}
					w.Header().Set("Content-Length", fmt.Sprint(len(content)))
					_, _ = w.Write([]byte(strings.Repeat("0123456789", 400)))
					w.(http.Flusher).Flush()
					panic(http.ErrAbortHandler)
				}
				if got := r.Header.Get("Range"); got != test.wantRange {
					t.Errorf("range %q, want %q", got, test.wantRange)
				}
				if test.nextETag != "" {
					w.Header().Set("ETag", test.nextETag)
				}
				w.Header().Set("Content-Disposition", `attachment; filename="server.zip"`)
				recorder := &statusRecorder{ResponseWriter: w}
				http.ServeContent(recorder, r, "", time.Time{}, bytes.NewReader([]byte(content)))
				if recorder.status != test.wantStatus {
					t.Errorf("status %d, want %d", recorder.status, test.wantStatus)
				}
			})
			mustDownload(t, scraper, archive("A", url+"/courses/downloads/1/a"), true)
			assertFile(t, scraper, "server.zip", content)
			if requests != 2 {
				t.Fatalf("%d requests, want 2", requests)
			}
			if parts, _ := filepath.Glob(filepath.Join(scraper.Output, "P", "C", "I", "*"+PART_SUFFIX)); len(parts) != 0 {
				t.Fatalf("partial files left: %v", parts)
			}
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func TestTimeoutOnlyAppliesToStalledTransfers(t *testing.T) {
	scraper, url := testScraper(t, ClientOptions{Timeout: 400 * time.Millisecond}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		for range 12 { // Longer than the timeout as a whole
			_, _ = w.Write([]byte("x"))
			w.(http.Flusher).Flush()
			time.Sleep(50 * time.Millisecond)
		}
		if strings.HasSuffix(r.URL.Path, "stalled") {
			<-r.Context().Done()
		}
	})
	mustDownload(t, scraper, archive("slow", url+"/slow"), true)
	if _, err := scraper.Download(context.Background(), archive("other", url+"/stalled")); !errors.Is(err, errStalled) {
		t.Fatalf("expected a stalled transfer, got %v", err)
	}
}

func TestServerNamesAreRemembered(t *testing.T) {
	requests := 0
	scraper, url := testScraper(t, ClientOptions{}, func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="server.zip"`)
		_, _ = w.Write([]byte(r.URL.Path))
	})
	first, second := archive("First", url+"/1"), archive("Second", url+"/2")
	mustDownload(t, scraper, first, true)
	mustDownload(t, scraper, second, true)
	assertFile(t, scraper, "server.zip", "/1")
	assertFile(t, scraper, "server (2).zip", "/2")

	// An interrupted write must not prevent the next records from being read
	manifestPath := filepath.Join(scraper.Output, MANIFEST_NAME)
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, append(data, `{"dir":"P`...), 0o644); err != nil {
		t.Fatal(err)
	}
	next := func() *Scraper { return &Scraper{Client: scraper.Client, Output: scraper.Output} }
	third := archive("Third", url+"/3")
	mustDownload(t, next(), third, true)
	again := next()
	for _, entry := range []PlanItem{first, second, third} {
		mustDownload(t, again, entry, false)
	}
	if requests != 3 {
		t.Fatalf("%d requests, want 3", requests)
	}
	if err := os.Remove(filepath.Join(scraper.Output, "P", "C", "I", "server.zip")); err != nil {
		t.Fatal(err)
	}
	mustDownload(t, again, first, true)
	assertFile(t, scraper, "server.zip", "/1")
}

func TestMatchesDownloadName(t *testing.T) {
	for _, test := range []struct {
		entry string
		file  Download
		want  bool
	}{
		{"Lazarus.zip", Download{Name: "Lazarus.zip"}, true},
		{"Lazarus.jpg", Download{Name: "Lazarus.zip"}, false},
		{"Lazarus.jpg", Download{Name: "Lazarus"}, false},
		{"Lazarus.mp4", Download{Name: "Lazarus"}, false},
		{"STL-Lazarus.zip", Download{Name: "STL Lazarus"}, true},
		{"Base v1.5.zip", Download{Name: "Base v1.5"}, true},
		{"Base v1.6.zip", Download{Name: "Base v1.5"}, false},
		{"Épée.zip", Download{Name: "épée"}, true},
		{"Lazarus.zip.part", Download{Name: "Lazarus"}, false},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, test.entry), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := matchesDownloadName(entries[0], test.file); got != test.want {
			t.Errorf("%q for %q: %v, want %v", test.entry, test.file.Name, got, test.want)
		}
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for value, want := range map[string]time.Duration{
		"": 0, "junk": 0, "-3": 0, "7": 7 * time.Second,
		now.Add(time.Minute).Format(http.TimeFormat): time.Minute,
	} {
		if got := retryAfter(http.Header{"Retry-After": {value}}, now); got != want {
			t.Errorf("%q: %s, want %s", value, got, want)
		}
	}

	requests := 0
	var first time.Time
	scraper, _ := testScraper(t, ClientOptions{Retries: 1}, func(w http.ResponseWriter, _ *http.Request) {
		requests++
		if requests == 1 {
			first = time.Now()
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
		} else if elapsed := time.Since(first); elapsed < 900*time.Millisecond {
			t.Errorf("retried after %s", elapsed)
		}
	})
	if _, err := scraper.Client.GetBytes(context.Background(), Request{URL: "/"}); err != nil || requests != 2 {
		t.Fatalf("err %v, %d requests", err, requests)
	}
}

func TestDelayOnlyAppliesToSite(t *testing.T) {
	client, err := NewClient(ClientOptions{BaseURL: "https://www.heroesinfinite.com", Delay: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	client.http.Transport = videoRoundTripper(func(request *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody, Request: request}, nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	for range 3 {
		if _, err := client.GetBytes(ctx, Request{Kind: REQUEST_IMAGE, URL: "https://kajabi-cdn.com/a.jpg"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := client.GetBytes(ctx, Request{URL: "/1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.GetBytes(ctx, Request{URL: "/2"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected the second page to wait, got %v", err)
	}
}

func TestInterruptionIsNotReportedForEachFile(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var requests atomic.Int32
	scraper, url := testScraper(t, ClientOptions{}, func(_ http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		cancel()
		<-r.Context().Done()
	})
	scraper.Concurrency = 1
	queue := make(chan PlanItem, 10)
	for i := range 10 {
		queue <- archive(fmt.Sprint("file", i), fmt.Sprint(url, "/", i))
	}
	close(queue)
	result := DownloadPlan(ctx, scraper, queue)
	if len(result.Failures) != 0 || result.Downloaded != 0 || requests.Load() != 1 {
		t.Fatalf("result %+v, %d requests", result, requests.Load())
	}
}
