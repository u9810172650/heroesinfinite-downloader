package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

var wistiaID = regexp.MustCompile(`^[a-zA-Z0-9]{10}$`)

func parseVideos(doc *goquery.Document, base *url.URL) ([]Download, error) {
	sections := doc.Find("#section-post_player .player__video, #section-post_body .panel__block")
	var videos []Download
	var failures []error
	fail := func(err error) { failures = append(failures, err) }
	addWistia := func(id string) {
		if !wistiaID.MatchString(id) {
			fail(fmt.Errorf("invalid Wistia video ID %q", id))
			return
		}
		videos = append(videos, Download{
			Name: id + ".mp4", URL: "https://fast.wistia.com/embed/medias/" + id + ".json",
			Video: true, WistiaID: id,
		})
	}
	sections.Find("[class]").Each(func(_ int, element *goquery.Selection) {
		class, _ := element.Attr("class")
		for _, name := range strings.Fields(class) {
			if id, found := strings.CutPrefix(name, "wistia_async_"); found {
				addWistia(id)
			}
		}
	})
	sections.Find("wistia-player[media-id]").Each(func(_ int, element *goquery.Selection) {
		id, _ := element.Attr("media-id")
		addWistia(id)
	})
	sections.Find("iframe[src]").Each(func(_ int, element *goquery.Selection) {
		source, _ := element.Attr("src")
		target, err := url.Parse(source)
		if err == nil && isWistiaHost(target.Hostname()) && strings.HasPrefix(target.Path, "/embed/iframe/") {
			addWistia(strings.TrimPrefix(target.Path, "/embed/iframe/"))
		}
	})

	sections.Find("video").Each(func(_ int, element *goquery.Selection) {
		if element.ParentsFiltered(".wistia_embed, [class*='wistia_async_']").Length() > 0 {
			return
		}
		var sources []string
		if source, ok := element.Attr("src"); ok {
			sources = append(sources, source)
		}
		element.Find("source[src]").Each(func(_ int, source *goquery.Selection) {
			value, _ := source.Attr("src")
			sources = append(sources, value)
		})
		foundSource := false
		for _, source := range sources {
			source = strings.TrimSpace(source)
			if source == "" || strings.HasPrefix(strings.ToLower(source), "blob:") {
				continue
			}
			foundSource = true
			parsed, err := url.Parse(source)
			if err != nil {
				fail(fmt.Errorf("invalid video source: %w", err))
				return
			}
			if !isVideoPath(parsed.Path) {
				continue
			}
			target, err := resolveURL(base, source, REQUEST_VIDEO)
			if err != nil {
				fail(err)
				return
			}
			name, err := imageFilename(target)
			if err != nil {
				fail(err)
				return
			}
			videos = append(videos, Download{Name: name, URL: target, Video: true})
			return
		}
		if foundSource {
			fail(errors.New("video has no supported MP4, M4V, MOV, or WebM source"))
		} else {
			fail(errors.New("video has no downloadable source"))
		}
	})
	return videos, errors.Join(failures...)
}

func (s *Scraper) resolveWistia(ctx context.Context, video Download, referer string) (Download, error) {
	data, err := s.Client.GetBytes(ctx, Request{Kind: REQUEST_VIDEO, URL: video.URL, Referer: referer})
	if err != nil {
		return Download{}, err
	}
	var metadata struct {
		Media struct {
			Name   string `json:"name"`
			Assets []struct {
				URL       string `json:"url"`
				Container string `json:"container"`
				Height    int    `json:"height"`
				Bitrate   int    `json:"bitrate"`
				Status    int    `json:"status"`
			} `json:"assets"`
		} `json:"media"`
	}
	if err := json.Unmarshal(data, &metadata); err != nil {
		return Download{}, fmt.Errorf("parse Wistia metadata: %w", err)
	}
	bestHeight, bestBitrate := -1, -1
	bestURL := ""
	for _, asset := range metadata.Media.Assets {
		if asset.Container != "mp4" || asset.Status != 2 || asset.URL == "" {
			continue
		}
		if asset.Height > bestHeight || asset.Height == bestHeight && asset.Bitrate > bestBitrate {
			bestHeight, bestBitrate, bestURL = asset.Height, asset.Bitrate, asset.URL
		}
	}
	if bestURL == "" {
		return Download{}, fmt.Errorf("wistia video %s has no available MP4", video.WistiaID)
	}
	target, err := resolveURL(s.Client.Base(), bestURL, REQUEST_VIDEO)
	if err != nil {
		return Download{}, err
	}
	name := path.Base(metadata.Media.Name)
	if name == "." || name == "/" || name == "" {
		name = video.WistiaID
	}
	name = strings.TrimSuffix(name, path.Ext(name)) + ".mp4"
	return Download{Name: sanitize(name), URL: target, Video: true}, nil
}
