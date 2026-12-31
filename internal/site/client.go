package site

import (
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/samber/lo"
)

const (
	BACKOFF_BASE = 500 * time.Millisecond
	MAX_BODY     = 16 << 20
)

type requestKind int

const (
	REQUEST_DOCUMENT requestKind = iota
	REQUEST_IMAGE
	REQUEST_VIDEO
)

// Client centralizes cookies, rate limiting, retries, and same-host request checks.
type Client struct {
	http    *http.Client
	base    *url.URL
	delay   time.Duration
	jitter  time.Duration
	retries int
	agent   string

	mu   sync.Mutex
	next time.Time
}

type ClientOptions struct {
	BaseURL   string
	Cookies   []*http.Cookie
	Delay     time.Duration
	Jitter    time.Duration
	Timeout   time.Duration
	Retries   int
	UserAgent string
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
	jar.SetCookies(base, opts.Cookies)

	return &Client{
		http:    &http.Client{Jar: jar, Timeout: opts.Timeout, CheckRedirect: sameHostRedirect(base.Host)},
		base:    base,
		delay:   opts.Delay,
		jitter:  opts.Jitter,
		retries: opts.Retries,
		agent:   opts.UserAgent,
	}, nil
}

func sameHostRedirect(host string) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return http.ErrUseLastResponse
		}
		if req.URL.Host != host {
			if len(via) > 0 {
				original := via[0].URL
				if req.URL.Scheme == "https" &&
					((original.Host == host && (strings.HasPrefix(original.Path, "/courses/downloads/") || isImagePath(original.Path) ||
						(isVideoPath(original.Path) && (isKajabiCDN(req.URL.Hostname()) || isWistiaHost(req.URL.Hostname()))))) ||
						(isKajabiCDN(original.Hostname()) && isKajabiCDN(req.URL.Hostname())) ||
						(isWistiaHost(original.Hostname()) && isWistiaHost(req.URL.Hostname()))) {
					return nil
				}
			}
			return fmt.Errorf("redirect to foreign host %q refused", req.URL.Host)
		}
		return nil
	}
}

func isVideoPath(pathname string) bool {
	switch strings.ToLower(path.Ext(pathname)) {
	case ".mp4", ".m4v", ".mov", ".webm":
		return true
	default:
		return false
	}
}

func isImagePath(pathname string) bool {
	switch strings.ToLower(path.Ext(pathname)) {
	case ".avif", ".gif", ".jpeg", ".jpg", ".png", ".svg", ".webp":
		return true
	default:
		return false
	}
}

func (c *Client) spacing(base time.Duration) time.Duration {
	if c.jitter <= 0 {
		return base
	}
	return base + rand.N(c.jitter+1)
}

func (c *Client) wait(ctx context.Context) error {
	c.mu.Lock()
	now := time.Now()
	at := lo.Ternary(c.next.After(now), c.next, now)
	c.next = at.Add(c.spacing(c.delay))
	c.mu.Unlock()
	return sleep(ctx, at.Sub(now))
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

func (c *Client) Resolve(reference string) (string, error) {
	target, err := c.base.Parse(strings.TrimSpace(reference))
	if err != nil {
		return "", err
	}
	if target.Host != c.base.Host {
		return "", fmt.Errorf("URL %q is outside %q", target.Redacted(), c.base.Host)
	}
	return target.String(), nil
}

func (c *Client) ResolveAsset(reference string) (string, error) {
	target, err := c.base.Parse(strings.TrimSpace(reference))
	if err != nil {
		return "", err
	}
	if target.Host == c.base.Host && (target.Scheme == c.base.Scheme || target.Scheme == "https") {
		return target.String(), nil
	}
	if target.Scheme != "https" || !isKajabiCDN(target.Hostname()) {
		return "", fmt.Errorf("asset URL %q is outside the site and Kajabi CDN", target.Redacted())
	}
	return target.String(), nil
}

func isKajabiCDN(host string) bool {
	host = strings.ToLower(host)
	return host == "kajabi-cdn.com" || strings.HasSuffix(host, ".kajabi-cdn.com")
}

func isWistiaHost(host string) bool {
	host = strings.ToLower(host)
	return host == "wistia.com" || strings.HasSuffix(host, ".wistia.com") ||
		host == "wistia.net" || strings.HasSuffix(host, ".wistia.net")
}

func (c *Client) ResolveVideo(reference string) (string, error) {
	return videoURL(c.base, reference)
}

func videoURL(base *url.URL, reference string) (string, error) {
	target, err := base.Parse(strings.TrimSpace(reference))
	if err != nil {
		return "", err
	}
	if target.Host == base.Host && (target.Scheme == base.Scheme || target.Scheme == "https") {
		return target.String(), nil
	}
	if target.Scheme != "https" || (!isKajabiCDN(target.Hostname()) && !isWistiaHost(target.Hostname())) {
		return "", fmt.Errorf("video URL %q is outside the site and trusted video hosts", target.Redacted())
	}
	return target.String(), nil
}

func (c *Client) Do(ctx context.Context, method, rawURL, referer string) (*http.Response, error) {
	return c.do(ctx, method, rawURL, referer, REQUEST_DOCUMENT)
}

func (c *Client) DoImage(ctx context.Context, rawURL, referer string) (*http.Response, error) {
	return c.do(ctx, http.MethodGet, rawURL, referer, REQUEST_IMAGE)
}

func (c *Client) DoVideo(ctx context.Context, rawURL, referer string) (*http.Response, error) {
	return c.do(ctx, http.MethodGet, rawURL, referer, REQUEST_VIDEO)
}

func (c *Client) do(ctx context.Context, method, rawURL, referer string, kind requestKind) (*http.Response, error) {
	var (
		target string
		err    error
	)
	if kind == REQUEST_IMAGE {
		target, err = c.ResolveAsset(rawURL)
	} else if kind == REQUEST_VIDEO {
		target, err = c.ResolveVideo(rawURL)
	} else {
		target, err = c.Resolve(rawURL)
	}
	if err != nil {
		return nil, err
	}
	var lastErr error
	for attempt := 0; attempt <= c.retries; attempt++ {
		if attempt > 0 {
			wait := BACKOFF_BASE << (attempt - 1)
			log.Debug().Str("url", target).Int("attempt", attempt).Dur("wait", wait).Err(lastErr).Msg("retrying")
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
		}
		if err := c.wait(ctx); err != nil {
			return nil, err
		}
		response, err := c.once(ctx, method, target, referer, kind)
		if err == nil && response.StatusCode < http.StatusBadRequest {
			return response, nil
		}
		if err == nil {
			lastErr = fmt.Errorf("%s %s: HTTP %d", method, target, response.StatusCode)
			retryable := response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= http.StatusInternalServerError
			_ = response.Body.Close()
			if !retryable {
				return nil, lastErr
			}
			continue
		}
		lastErr = err
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, fmt.Errorf("after %d retries: %w", c.retries, lastErr)
}

func (c *Client) once(ctx context.Context, method, target, referer string, kind requestKind) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return nil, err
	}
	if kind == REQUEST_IMAGE {
		request.Header.Set("Accept", "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8")
		request.Header.Set("Sec-Fetch-Dest", "image")
		request.Header.Set("Sec-Fetch-Mode", "no-cors")
	} else if kind == REQUEST_VIDEO {
		request.Header.Set("Accept", "*/*")
		request.Header.Set("Sec-Fetch-Dest", "video")
		request.Header.Set("Sec-Fetch-Mode", "no-cors")
	} else {
		request.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
		request.Header.Set("Sec-Fetch-Dest", "document")
		request.Header.Set("Sec-Fetch-Mode", "navigate")
	}
	request.Header.Set("Accept-Language", "en-US,en;q=0.5")
	request.Header.Set("Cache-Control", "no-cache")
	request.Header.Set("Pragma", "no-cache")
	request.Header.Set("User-Agent", c.agent)
	request.Header.Set("Sec-Fetch-Site", "same-origin")
	request.Header.Set("Referer", lo.CoalesceOrEmpty(referer, c.base.JoinPath("/").String()))
	return c.http.Do(request)
}

// GetBytes retrieves a bounded HTML response.
func (c *Client) GetBytes(ctx context.Context, rawURL, referer string) ([]byte, error) {
	response, err := c.Do(ctx, http.MethodGet, rawURL, referer)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, MAX_BODY+1))
	if err != nil {
		return nil, err
	}
	if len(body) > MAX_BODY {
		return nil, fmt.Errorf("response from %q exceeds %d bytes", rawURL, MAX_BODY)
	}
	return body, nil
}
