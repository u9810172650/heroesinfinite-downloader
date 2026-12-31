package site

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/samber/lo"

	"heroesinfinite-downloader/internal/cookies"
)

const (
	BACKOFF_BASE      = 500 * time.Millisecond
	MAX_BACKOFF_SHIFT = 6
	MAX_RETRY_AFTER   = 5 * time.Minute
	MAX_REDIRECTS     = 10
	MAX_BODY          = 16 << 20
)

type requestKind int

const (
	REQUEST_DOCUMENT requestKind = iota
	REQUEST_IMAGE
	REQUEST_VIDEO
)

var errStalled = errors.New("no data received before the timeout")

// permanentError marks a failure that another attempt would not fix.
type permanentError struct{ error }

func (e permanentError) Unwrap() error { return e.error }

func permanent(err error) error { return permanentError{err} }

type statusError struct {
	url        string
	code       int
	retryAfter time.Duration
}

func (e *statusError) Error() string { return fmt.Sprintf("GET %s: HTTP %d", e.url, e.code) }

// Client centralizes cookies, rate limiting, retries, and trusted-host request checks.
type Client struct {
	http    *http.Client
	base    *url.URL
	delay   time.Duration
	jitter  time.Duration
	timeout time.Duration
	retries int
	agent   string

	mu   sync.Mutex
	next time.Time
}

type ClientOptions struct {
	BaseURL   string
	Cookies   []*http.Cookie // Only the ones applicable to the BaseURL host are used
	Delay     time.Duration
	Jitter    time.Duration
	Timeout   time.Duration // Longest wait without receiving any data, 0 for no limit
	Retries   int
	UserAgent string
}

// Request describes a GET request for Fetch.
type Request struct {
	Kind    requestKind
	URL     string
	Referer string
	// Prepare is optional, and called before each attempt with the error of the previous one, if any
	Prepare func(header http.Header, previous error)
}

func NewClient(opts ClientOptions) (*Client, error) {
	base, err := url.Parse(opts.BaseURL)
	if err != nil || base.Host == "" || (base.Scheme != "https" && base.Scheme != "http") {
		return nil, fmt.Errorf("invalid base URL %q", opts.BaseURL)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	jar.SetCookies(base, cookies.ForHost(opts.Cookies, base.Hostname()))

	return &Client{
		http:    &http.Client{Jar: jar, CheckRedirect: sameHostRedirect(base.Host)},
		base:    base,
		delay:   opts.Delay,
		jitter:  opts.Jitter,
		timeout: opts.Timeout,
		retries: opts.Retries,
		agent:   opts.UserAgent,
	}, nil
}

func sameHostRedirect(host string) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= MAX_REDIRECTS {
			return permanent(fmt.Errorf("stopped after %d redirects", MAX_REDIRECTS))
		}
		if req.URL.Host == host {
			return nil
		}
		if len(via) > 0 && req.URL.Scheme == "https" {
			original, target := via[0].URL, req.URL.Hostname()
			fromSite := original.Host == host
			if fromSite && (strings.HasPrefix(original.Path, "/courses/downloads/") || isImagePath(original.Path)) ||
				fromSite && isVideoPath(original.Path) && (isKajabiCDN(target) || isWistiaHost(target)) ||
				isKajabiCDN(original.Hostname()) && isKajabiCDN(target) ||
				isWistiaHost(original.Hostname()) && isWistiaHost(target) {
				return nil
			}
		}
		return permanent(fmt.Errorf("redirect to foreign host %q refused", req.URL.Host))
	}
}

// wait spaces the requests sent to the site.
func (c *Client) wait(ctx context.Context) error {
	spacing := c.delay
	if c.jitter > 0 {
		spacing += rand.N(c.jitter + 1)
	}
	c.mu.Lock()
	now := time.Now()
	at := lo.Ternary(c.next.After(now), c.next, now)
	c.next = at.Add(spacing)
	c.mu.Unlock()
	return sleep(ctx, at.Sub(now))
}

// hold postpones the next requests sent to the site, once it asked to slow down.
func (c *Client) hold(duration time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if until := time.Now().Add(duration); until.After(c.next) {
		c.next = until
	}
}

func sleep(ctx context.Context, duration time.Duration) error {
	if duration <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *Client) Base() *url.URL { return c.base }

// Fetch sends a request and hands its successful response to consume. Errors returned by consume, for example an
// interrupted body, are retried like request errors unless they are permanent.
func (c *Client) Fetch(ctx context.Context, request Request, consume func(*http.Response) error) error {
	rawURL, err := resolveURL(c.base, request.URL, request.Kind)
	if err != nil {
		return err
	}
	target, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	onSite := target.Host == c.base.Host

	var previous error
	for attempt := 0; ; attempt++ {
		if onSite { // CDNs are only limited by the number of concurrent downloads
			if err := c.wait(ctx); err != nil {
				return err
			}
		}
		err := c.attempt(ctx, target.String(), request, previous, consume)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !retryable(err) {
			return err
		}
		if attempt >= c.retries {
			return fmt.Errorf("after %d retries: %w", c.retries, err)
		}
		wait := BACKOFF_BASE << min(attempt, MAX_BACKOFF_SHIFT)
		var status *statusError
		if errors.As(err, &status) && status.retryAfter > 0 {
			if status.retryAfter > MAX_RETRY_AFTER {
				return fmt.Errorf("server asked to retry only after %s: %w", status.retryAfter.Round(time.Second), err)
			}
			wait = max(wait, status.retryAfter)
			if onSite {
				c.hold(wait)
			}
		}
		log.Debug().Str("url", target.Redacted()).Int("attempt", attempt+1).Dur("wait", wait).Err(err).Msg("retrying")
		if err := sleep(ctx, wait); err != nil {
			return err
		}
		previous = err
	}
}

func retryable(err error) bool {
	var stop permanentError
	if errors.As(err, &stop) {
		return false
	}
	var status *statusError
	if errors.As(err, &status) {
		return status.code == http.StatusTooManyRequests || status.code >= http.StatusInternalServerError ||
			status.code == http.StatusRequestedRangeNotSatisfiable // Prepare then restarts from the beginning
	}
	return true
}

func (c *Client) attempt(ctx context.Context, target string, request Request, previous error, consume func(*http.Response) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return permanent(err)
	}
	c.setHeaders(httpRequest.Header, request)
	if request.Prepare != nil {
		request.Prepare(httpRequest.Header, previous)
	}

	var timer *time.Timer
	if c.timeout > 0 {
		timer = time.AfterFunc(c.timeout, func() { cancel(errStalled) })
		defer timer.Stop()
	}
	response, err := c.http.Do(httpRequest)
	if err != nil {
		return stallCause(ctx, err)
	}
	defer response.Body.Close()
	if timer != nil {
		timer.Stop()
		response.Body = &stallBody{ReadCloser: response.Body, timer: timer, timeout: c.timeout}
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusPartialContent {
		return &statusError{url: target, code: response.StatusCode, retryAfter: retryAfter(response.Header, time.Now())}
	}
	return stallCause(ctx, consume(response))
}

// stallBody only counts the time spent waiting for data, whatever the total duration of the transfer.
type stallBody struct {
	io.ReadCloser
	timer   *time.Timer
	timeout time.Duration
}

func (b *stallBody) Read(buffer []byte) (int, error) {
	b.timer.Reset(b.timeout)
	defer b.timer.Stop()
	return b.ReadCloser.Read(buffer)
}

func stallCause(ctx context.Context, err error) error {
	if err != nil && errors.Is(context.Cause(ctx), errStalled) {
		return errStalled
	}
	return err
}

// retryAfter reads the Retry-After header, in seconds or as a date.
func retryAfter(header http.Header, now time.Time) time.Duration {
	value := strings.TrimSpace(header.Get("Retry-After"))
	if seconds, err := strconv.ParseInt(value, 10, 32); err == nil {
		return max(0, time.Duration(seconds)*time.Second)
	}
	if date, err := http.ParseTime(value); err == nil {
		return max(0, date.Sub(now))
	}
	return 0
}

func (c *Client) setHeaders(header http.Header, request Request) {
	switch request.Kind {
	case REQUEST_IMAGE:
		header.Set("Accept", "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8")
		header.Set("Sec-Fetch-Dest", "image")
		header.Set("Sec-Fetch-Mode", "no-cors")
	case REQUEST_VIDEO:
		header.Set("Accept", "*/*")
		header.Set("Sec-Fetch-Dest", "video")
		header.Set("Sec-Fetch-Mode", "no-cors")
	default:
		header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
		header.Set("Sec-Fetch-Dest", "document")
		header.Set("Sec-Fetch-Mode", "navigate")
	}
	header.Set("Accept-Language", "en-US,en;q=0.5")
	header.Set("Cache-Control", "no-cache")
	header.Set("Pragma", "no-cache")
	header.Set("User-Agent", c.agent)
	header.Set("Sec-Fetch-Site", "same-origin")
	header.Set("Referer", lo.CoalesceOrEmpty(request.Referer, c.base.JoinPath("/").String()))
}

// GetBytes retrieves a bounded response, for pages and metadata.
func (c *Client) GetBytes(ctx context.Context, request Request) ([]byte, error) {
	var body []byte
	err := c.Fetch(ctx, request, func(response *http.Response) error {
		var err error
		body, err = io.ReadAll(io.LimitReader(response.Body, MAX_BODY+1))
		if err == nil && len(body) > MAX_BODY {
			err = permanent(fmt.Errorf("response from %q exceeds %d bytes", request.URL, MAX_BODY))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return body, nil
}
