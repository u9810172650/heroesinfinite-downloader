package cookies

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
)

const (
	NETSCAPE_FIELDS       = 7
	NETSCAPE_HTTPONLY_TAG = "#HttpOnly_"
	MAX_ERROR_VALUE       = 12
)

// Load reads a browser cookie file (JSON or Netscape format) and/or a raw Cookie header.
func Load(file, header string) ([]*http.Cookie, error) {
	var result []*http.Cookie
	if file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("read cookies file: %w", err)
		}
		parsed, err := Parse(string(data))
		if err != nil {
			return nil, fmt.Errorf("parse cookies file %q: %w", file, err)
		}
		result = append(result, parsed...)
	}
	if header != "" {
		parsed, err := parseHeader(header)
		if err != nil {
			return nil, err
		}
		result = append(result, parsed...)
	}
	if len(result) == 0 {
		return nil, errors.New("no cookie found")
	}
	return result, nil
}

// Parse detects JSON arrays, Netscape cookie files, and Cookie header values.
func Parse(content string) ([]*http.Cookie, error) {
	trimmed := strings.TrimSpace(content)
	switch {
	case strings.HasPrefix(trimmed, "["):
		return parseJSON(trimmed)
	case strings.Contains(trimmed, "\t"):
		return parseNetscape(trimmed)
	default:
		return parseHeader(trimmed)
	}
}

// ForHost returns cookies applicable to host, without widening their domain scope.
func ForHost(cookies []*http.Cookie, host string) []*http.Cookie {
	var out []*http.Cookie
	for _, cookie := range cookies {
		if cookie.Domain != "" {
			domain := strings.TrimPrefix(cookie.Domain, ".")
			if host != domain && !strings.HasSuffix(host, "."+domain) {
				continue
			}
		}
		out = append(out, &http.Cookie{
			Name: cookie.Name, Value: cookie.Value, Path: "/", Secure: cookie.Secure,
		})
	}
	return out
}

type jsonCookie struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Domain string `json:"domain"`
	Secure bool   `json:"secure"`
}

func parseJSON(content string) ([]*http.Cookie, error) {
	var raw []jsonCookie
	if err := json.Unmarshal([]byte(content), &raw); err != nil {
		return nil, err
	}
	out := make([]*http.Cookie, 0, len(raw))
	for _, cookie := range raw {
		if cookie.Name == "" {
			continue
		}
		out = append(out, &http.Cookie{
			Name: cookie.Name, Value: cookie.Value, Domain: cookie.Domain, Secure: cookie.Secure,
		})
	}
	return out, nil
}

func parseNetscape(content string) ([]*http.Cookie, error) {
	var out []*http.Cookie
	scanner := bufio.NewScanner(strings.NewReader(content))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		line = strings.TrimPrefix(line, NETSCAPE_HTTPONLY_TAG)
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) == NETSCAPE_FIELDS-1 {
			fields = append(fields, "")
		}
		if len(fields) != NETSCAPE_FIELDS {
			return nil, fmt.Errorf("invalid Netscape cookie line (%d fields)", len(fields))
		}
		out = append(out, &http.Cookie{
			Domain: fields[0],
			Secure: strings.EqualFold(fields[3], "TRUE"),
			Name:   fields[5],
			Value:  fields[6],
		})
	}
	return out, scanner.Err()
}

func parseHeader(content string) ([]*http.Cookie, error) {
	content = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(content), "Cookie:"))
	var out []*http.Cookie
	for _, part := range strings.Split(content, ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok || name == "" {
			if strings.TrimSpace(part) == "" {
				continue
			}
			return nil, fmt.Errorf("invalid cookie pair (%q)", truncate(part))
		}
		out = append(out, &http.Cookie{Name: name, Value: value})
	}
	return out, nil
}

func truncate(value string) string {
	if len(value) > MAX_ERROR_VALUE {
		return value[:MAX_ERROR_VALUE] + "..."
	}
	return value
}
