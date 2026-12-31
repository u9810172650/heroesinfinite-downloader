package site

import (
	"bytes"
	"errors"
	"net/url"
	"path"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/samber/lo"
)

type Product struct {
	Title string
	URL   string
	Image string
}

type Item struct {
	Title    string
	Category string
	URL      string
}

type Download struct {
	Name     string
	URL      string
	Image    bool
	Video    bool
	WistiaID string
}

func (d Download) kind() requestKind {
	switch {
	case d.Image:
		return REQUEST_IMAGE
	case d.Video:
		return REQUEST_VIDEO
	default:
		return REQUEST_DOCUMENT
	}
}

func document(html []byte) (*goquery.Document, error) {
	return goquery.NewDocumentFromReader(bytes.NewReader(html))
}

func clean(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func ParseProducts(html []byte, base *url.URL) ([]Product, error) {
	doc, err := document(html)
	if err != nil {
		return nil, err
	}
	var products []Product
	doc.Find(".products__list .product").Each(func(_ int, selection *goquery.Selection) {
		link := selection.Find("a[href]").First()
		href, ok := link.Attr("href")
		if !ok {
			return
		}
		target, err := resolveURL(base, href, REQUEST_DOCUMENT)
		if err != nil {
			return
		}
		title := clean(selection.Find(".product__title").First().Text())
		if title == "" {
			title = clean(link.Text())
		}
		if title != "" {
			products = append(products, Product{
				Title: title, URL: target,
				Image: imageSource(selection.Find(".product__image img").First()),
			})
		}
	})
	products = lo.UniqBy(products, func(product Product) string { return product.URL })
	if len(products) == 0 {
		return nil, errors.New("no library products found: markup changed or session is not authenticated")
	}
	return products, nil
}

func ParseItems(html []byte, base *url.URL) ([]Item, error) {
	doc, err := document(html)
	if err != nil {
		return nil, err
	}
	var items []Item
	doc.Find(".syllabus__item > a[href]").Each(func(_ int, selection *goquery.Selection) {
		href, ok := selection.Attr("href")
		if !ok {
			return
		}
		target, err := resolveURL(base, href, REQUEST_DOCUMENT)
		if err != nil {
			return
		}
		title := clean(selection.Find(".syllabus__title").First().Text())
		if title == "" {
			title = clean(selection.Text())
		}
		if title != "" {
			items = append(items, Item{Title: title, URL: target})
		}
	})
	items = lo.UniqBy(items, func(item Item) string { return item.URL })
	if len(items) == 0 {
		return nil, errors.New("no lesson items found: markup changed or product is empty")
	}
	return items, nil
}

func parseDownloads(doc *goquery.Document, base *url.URL) []Download {
	var downloads []Download
	doc.Find("a.downloads__download[href]").Each(func(_ int, selection *goquery.Selection) {
		href, ok := selection.Attr("href")
		if !ok {
			return
		}
		target, err := resolveURL(base, href, REQUEST_DOCUMENT)
		if err != nil {
			return
		}
		name := clean(selection.Find(".media-body").First().Text())
		if name == "" {
			name = clean(selection.Text())
		}
		if name != "" {
			downloads = append(downloads, Download{Name: name, URL: target})
		}
	})
	return downloads
}

// ParsePost returns the details and files of a lesson. The other files are returned even when a video is not usable.
func ParsePost(html []byte, base *url.URL) (Item, []Download, error) {
	doc, err := document(html)
	if err != nil {
		return Item{}, nil, err
	}

	body := doc.Find("#section-post_body .panel__block").First()
	item := Item{
		Title:    clean(body.Find(".panel__title").First().Text()),
		Category: clean(body.Find(".panel__sub-title").First().Text()),
	}

	files := parseDownloads(doc, base)
	body.Find("img").AddSelection(doc.Find("#section-post_player .player__video img.thumb")).Each(func(_ int, image *goquery.Selection) {
		source := imageSource(image)
		if source == "" {
			return
		}
		target, err := resolveURL(base, source, REQUEST_IMAGE)
		if err != nil {
			return
		}
		name, err := imageFilename(target)
		if err != nil || name == "" {
			return
		}
		files = append(files, Download{Name: name, URL: target, Image: true})
	})
	videos, videoErr := parseVideos(doc, base)
	files = append(files, videos...)
	files = lo.UniqBy(files, func(file Download) string { return file.URL })
	if videoErr == nil && item.Title == "" && len(files) == 0 {
		return Item{}, nil, errors.New("post content not found: markup changed or session is not authenticated")
	}
	if item.Category == "" {
		item.Category = DEFAULT_CATEGORY
	}
	return item, files, videoErr
}

func imageSource(image *goquery.Selection) string {
	for _, attribute := range []string{"data-src", "data-original", "src"} {
		if source, ok := image.Attr(attribute); ok && strings.TrimSpace(source) != "" {
			return source
		}
	}
	return ""
}

func imageFilename(rawURL string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	filename, err := url.PathUnescape(path.Base(parsed.EscapedPath()))
	if err != nil {
		return "", err
	}
	if filename == "." || filename == "/" {
		return "", errors.New("image URL has no filename")
	}
	return filename, nil
}
