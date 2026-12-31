package cookies

import "testing"

func TestParseFormats(t *testing.T) {
	cases := map[string]string{
		"json":     `[{"name":"sid","value":"abc","domain":".heroesinfinite.com"}]`,
		"netscape": "# Netscape HTTP Cookie File\n#HttpOnly_.heroesinfinite.com\tTRUE\t/\tTRUE\t0\tsid\tabc\n",
		"header":   "Cookie: sid=abc; other=1",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Parse(content)
			if err != nil || len(got) == 0 || got[0].Name != "sid" || got[0].Value != "abc" {
				t.Fatalf("got %#v, err %v", got, err)
			}
		})
	}
}

func TestNetscapeEmptyValue(t *testing.T) {
	got, err := Parse("# Netscape HTTP Cookie File\n.example.com\tTRUE\t/\tFALSE\t0\tempty\t\n.example.com\tTRUE\t/\tFALSE\t0\tlast\t")
	if err != nil || len(got) != 2 || got[0].Name != "empty" || got[0].Value != "" || got[1].Name != "last" {
		t.Fatalf("got %#v, err %v", got, err)
	}
}

func TestForHostFiltersForeignDomains(t *testing.T) {
	all, err := Parse(`[{"name":"a","value":"1","domain":".heroesinfinite.com"},{"name":"b","value":"2","domain":"example.org"}]`)
	if err != nil {
		t.Fatal(err)
	}
	got := ForHost(all, "www.heroesinfinite.com")
	if len(got) != 1 || got[0].Name != "a" {
		t.Fatalf("unexpected cookies: %#v", got)
	}
}
