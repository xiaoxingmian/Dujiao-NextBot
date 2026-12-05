package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewMallClientRequiresAbsoluteHTTPURL(t *testing.T) {
	for _, input := range []string{"", "shop.example.com", "ftp://shop.example.com"} {
		if _, err := NewMallClient(input); err == nil {
			t.Fatalf("expected invalid URL error for %q", input)
		}
	}
	if _, err := NewMallClient("https://shop.example.com/"); err != nil {
		t.Fatal(err)
	}
}

func TestMallClientPublicEndpoints(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v1/public/") {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/public/config":
			_, _ = w.Write([]byte(`{"status_code":0,"data":{"site_name":"Demo","currency":"CNY"}}`))
		case "/api/v1/public/categories":
			_, _ = w.Write([]byte(`{"status_code":0,"data":[{"id":7,"name":{"zh-CN":"会员"}}]}`))
		case "/api/v1/public/products":
			if r.URL.Query().Get("category_id") != "7" || r.URL.Query().Get("page") != "2" {
				t.Errorf("query parameters missing: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"status_code":0,"data":[{"slug":"demo","title":{"zh-CN":"测试商品"}}],"pagination":{"page":2,"page_size":10,"total":11,"total_page":2}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewMallClient(server.URL)
	if err != nil { t.Fatal(err) }
	config, err := client.SiteConfig(context.Background())
	if err != nil || config.SiteName != "Demo" { t.Fatalf("config=%+v err=%v", config, err) }
	categories, err := client.Categories(context.Background())
	if err != nil || len(categories) != 1 || categories[0].ID != 7 { t.Fatalf("categories=%+v err=%v", categories, err) }
	products, page, err := client.Products(context.Background(), 2, 10, 7, "")
	if err != nil || len(products) != 1 || page.Total != 11 { t.Fatalf("products=%+v page=%+v err=%v", products, page, err) }
}

func TestLocalizedValueFallback(t *testing.T) {
	values := map[string]string{"zh-CN": "中文", "en-US": "English"}
	if got := localizedValue(values, "zh-TW"); got != "中文" { t.Fatalf("got %q", got) }
	if got := localizedValue(values, "en-US"); got != "English" { t.Fatalf("got %q", got) }
}
