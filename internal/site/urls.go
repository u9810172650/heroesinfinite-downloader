package site

import (
	"fmt"
	"net/url"
	"path"
	"strings"
)

// resolveURL makes a reference absolute, and refuses the hosts that are not trusted for this kind of request.
func resolveURL(base *url.URL, reference string, kind requestKind) (string, error) {
	target, err := base.Parse(strings.TrimSpace(reference))
	if err != nil {
		return "", err
	}
	if target.Host == base.Host && (target.Scheme == "http" || target.Scheme == "https") {
		if base.Scheme == "https" {
			target.Scheme = "https" // Never downgrade: these requests carry the session cookies
		}
		return target.String(), nil
	}
	host := target.Hostname()
	trusted := kind == REQUEST_IMAGE && isKajabiCDN(host) ||
		kind == REQUEST_VIDEO && (isKajabiCDN(host) || isWistiaHost(host))
	if target.Scheme != "https" || !trusted {
		return "", fmt.Errorf("URL %q is outside the site and its trusted hosts", target.Redacted())
	}
	return target.String(), nil
}

func isKajabiCDN(host string) bool {
	return isDomain(host, "kajabi-cdn.com")
}

func isWistiaHost(host string) bool {
	return isDomain(host, "wistia.com") || isDomain(host, "wistia.net")
}

func isDomain(host, domain string) bool {
	host = strings.ToLower(host)
	return host == domain || strings.HasSuffix(host, "."+domain)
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
