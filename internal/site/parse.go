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

func document(html []byte) (*goquery.Document, error) {
	return goquery.NewDocumentFromReader(bytes.NewReader(html))
}

func clean(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func absoluteURL(base *url.URL, reference string) (string, error) {
	target, err := base.Parse(strings.TrimSpace(reference))
	if err != nil {
		return "", err
	}
	if target.Host != base.Host {
		return "", errors.New("link points outside the site")
	}
	return target.String(), nil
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
		target, err := absoluteURL(base, href)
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
		target, err := absoluteURL(base, href)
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

func ParseDownloads(html []byte, base *url.URL) ([]Download, error) {
	doc, err := document(html)
	if err != nil {
		return nil, err
	}
	var downloads []Download
	doc.Find("a.downloads__download[href]").Each(func(_ int, selection *goquery.Selection) {
		href, ok := selection.Attr("href")
		if !ok {
			return
		}
		target, err := absoluteURL(base, href)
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
	downloads = lo.UniqBy(downloads, func(file Download) string { return file.URL })
	return downloads, nil
}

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

	downloads, err := ParseDownloads(html, base)
	if err != nil {
		return Item{}, nil, err
	}
	files := append([]Download(nil), downloads...)
	body.Find("img").AddSelection(doc.Find("#section-post_player .player__video img.thumb")).Each(func(_ int, image *goquery.Selection) {
		source := imageSource(image)
		if source == "" {
			return
		}
		target, err := assetURL(base, source)
		if err != nil {
			return
		}
		name, err := imageFilename(target)
		if err != nil || name == "" {
			return
		}
		files = append(files, Download{Name: name, URL: target, Image: true})
	})
	videos, err := parseVideos(doc, base)
	if err != nil {
		return Item{}, nil, err
	}
	files = append(files, videos...)
	files = lo.UniqBy(files, func(file Download) string { return file.URL })
	if item.Title == "" && len(files) == 0 {
		return Item{}, nil, errors.New("post content not found: markup changed or session is not authenticated")
	}
	if item.Category == "" {
		item.Category = "Uncategorized"
	}
	return item, files, nil
}

func imageSource(image *goquery.Selection) string {
	for _, attribute := range []string{"data-src", "data-original", "src"} {
		if source, ok := image.Attr(attribute); ok && strings.TrimSpace(source) != "" {
			return source
		}
	}
	return ""
}

func assetURL(base *url.URL, reference string) (string, error) {
	target, err := base.Parse(strings.TrimSpace(reference))
	if err != nil {
		return "", err
	}
	if target.Host == base.Host && (target.Scheme == base.Scheme || target.Scheme == "https") {
		return target.String(), nil
	}
	host := strings.ToLower(target.Hostname())
	if target.Scheme != "https" || (host != "kajabi-cdn.com" && !strings.HasSuffix(host, ".kajabi-cdn.com")) {
		return "", errors.New("image URL points outside the site or its Kajabi CDN")
	}
	return target.String(), nil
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
