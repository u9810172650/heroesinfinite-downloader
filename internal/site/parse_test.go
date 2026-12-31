package site

import (
	"net/url"
	"testing"
)

func TestParseLibraryPages(t *testing.T) {
	base, err := url.Parse("https://www.heroesinfinite.com")
	if err != nil {
		t.Fatal(err)
	}

	products, err := ParseProducts([]byte(`
		<div class="products__list">
		  <div class="product">
		    <a href="/products/sovereign"><h4 class="product__title">Sovereign Collection</h4></a>
		  </div>
		</div>`), base)
	if err != nil || len(products) != 1 || products[0].Title != "Sovereign Collection" {
		t.Fatalf("products %#v, err %v", products, err)
	}

	items, err := ParseItems([]byte(`
		<div class="syllabus__item">
		  <a href="/products/sovereign/posts/123">
		    <p class="syllabus__title">Iron Wraith</p>
		  </a>
		</div>`), base)
	if err != nil || len(items) != 1 || items[0].Title != "Iron Wraith" {
		t.Fatalf("items %#v, err %v", items, err)
	}

	doc, err := document([]byte(`
		<div class="downloads">
		  <a class="downloads__download" href="/courses/downloads/42/model">
		    <div class="media-body">Model Pack</div>
		  </a>
		</div>`))
	if err != nil {
		t.Fatal(err)
	}
	files := parseDownloads(doc, base)
	if len(files) != 1 || files[0].Name != "Model Pack" {
		t.Fatalf("downloads %#v, err %v", files, err)
	}
}

func TestParseProductImage(t *testing.T) {
	base, _ := url.Parse("https://www.heroesinfinite.com")
	products, err := ParseProducts([]byte(`
		<div class="products__list">
		  <div class="product">
		    <a href="/products/october"><div class="product__image">
		      <img src="/placeholder.jpg" data-src="https://kajabi-cdn.com/assets/2f41cd2-0fac-c1c7-c625-3be5a0bf0b0_Sovereign-Tier.jpg">
		    </div></a>
		    <h4 class="product__title">October 2026 - Product</h4>
		  </div>
		</div>`), base)
	if err != nil || len(products) != 1 {
		t.Fatalf("products %#v, err %v", products, err)
	}
	if products[0].Image != "https://kajabi-cdn.com/assets/2f41cd2-0fac-c1c7-c625-3be5a0bf0b0_Sovereign-Tier.jpg" {
		t.Fatalf("unexpected product image %q", products[0].Image)
	}
}

func TestParseProductsRejectsForeignLinks(t *testing.T) {
	base, _ := url.Parse("https://www.heroesinfinite.com")
	_, err := ParseProducts([]byte(`
		<div class="products__list">
		  <div class="product">
		    <a href="https://example.org/stolen"><h4 class="product__title">External</h4></a>
		  </div>
		</div>`), base)
	if err == nil {
		t.Fatal("expected an error when the page contains no same-site products")
	}
}

func TestParseDownloadsAllowsNoFiles(t *testing.T) {
	base, _ := url.Parse("https://www.heroesinfinite.com")
	doc, err := document([]byte(`<html><body>No downloads</body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	files := parseDownloads(doc, base)
	if len(files) != 0 {
		t.Fatalf("downloads %#v, err %v", files, err)
	}
}

func TestParsePostIncludesOriginalImageNamesAndCategory(t *testing.T) {
	base, _ := url.Parse("https://www.heroesinfinite.com")
	item, files, err := ParsePost([]byte(`
		<div id="section-post_body">
		  <div class="panel__block">
		    <h1 class="panel__title">1. The Iron Wraith</h1>
		    <h5 class="panel__sub-title"><a href="/categories/1">Heroes</a></h5>
		    <p><img src="https://kajabi-storefronts-production.kajabi-cdn.com/site/abc_Iron-Wraith-FULL.jpg"></p>
		  </div>
		</div>
		<div class="track"><img src="https://kajabi-storefronts-production.kajabi-cdn.com/site/thumbnail.jpg"></div>
		<a class="downloads__download" href="/courses/downloads/42/stl_iron_wraith">
		  <div class="media-body">STL_Iron_Wraith</div>
		</a>`), base)
	if err != nil {
		t.Fatal(err)
	}
	if item.Title != "1. The Iron Wraith" || item.Category != "Heroes" {
		t.Fatalf("unexpected item details: %+v", item)
	}
	if len(files) != 2 {
		t.Fatalf("got %d files, want one archive and one post image: %#v", len(files), files)
	}
	if files[0].Name != "STL_Iron_Wraith" || files[0].Image {
		t.Fatalf("unexpected archive: %+v", files[0])
	}
	if files[1].Name != "abc_Iron-Wraith-FULL.jpg" || !files[1].Image {
		t.Fatalf("unexpected image: %+v", files[1])
	}
}

func TestResolveURLRejectsUntrustedHosts(t *testing.T) {
	base, _ := url.Parse("https://www.heroesinfinite.com")
	for _, test := range []struct {
		reference string
		kind      requestKind
		want      string
	}{
		{"/library", REQUEST_DOCUMENT, "https://www.heroesinfinite.com/library"},
		{"http://www.heroesinfinite.com/library", REQUEST_DOCUMENT, "https://www.heroesinfinite.com/library"},
		{"https://a.kajabi-cdn.com/image.jpg", REQUEST_IMAGE, "https://a.kajabi-cdn.com/image.jpg"},
		{"https://fast.wistia.com/a.mp4", REQUEST_VIDEO, "https://fast.wistia.com/a.mp4"},
		{"https://a.kajabi-cdn.com/page", REQUEST_DOCUMENT, ""},
		{"https://fast.wistia.com/image.jpg", REQUEST_IMAGE, ""},
		{"http://a.kajabi-cdn.com/image.jpg", REQUEST_IMAGE, ""},
		{"https://notkajabi-cdn.com/image.jpg", REQUEST_IMAGE, ""},
		{"https://example.org/image.jpg", REQUEST_IMAGE, ""},
		{"ftp://www.heroesinfinite.com/a", REQUEST_DOCUMENT, ""},
	} {
		got, err := resolveURL(base, test.reference, test.kind)
		if got != test.want || (err != nil) != (test.want == "") {
			t.Errorf("%s: got %q, err %v, want %q", test.reference, got, err, test.want)
		}
	}
}

func TestParsePostIncludesPlayerImageWithoutPlaylistImages(t *testing.T) {
	base, _ := url.Parse("https://www.heroesinfinite.com")
	_, files, err := ParsePost([]byte(`
			<div id="section-post_player">
			  <div class="player__video"><img class="thumb" data-src="https://kajabi-cdn.com/0d00_Reaper-CLOSE.jpg"></div>
			  <div class="playlist">
			    <a class="track track--active"><img class="track__thumb" src="https://kajabi-cdn.com/0d00_Reaper-CLOSE.jpg"></a>
			    <a class="track"><img class="track__thumb" src="https://kajabi-cdn.com/other.jpg"></a>
			  </div>
			</div>
			<div id="section-post_body"><div class="panel__block">
			  <h1 class="panel__title">Reaper</h1>
			  <img src="https://kajabi-cdn.com/reaper-FULL.jpg">
			  <img src="https://kajabi-cdn.com/0d00_Reaper-CLOSE.jpg">
			</div></div>`), base)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Name != "reaper-FULL.jpg" || files[1].Name != "0d00_Reaper-CLOSE.jpg" || !files[1].Image {
		t.Fatalf("unexpected images: %#v", files)
	}
}
