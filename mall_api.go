package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const mallAPIPrefix = "/api/v1"

// MallClient accesses documented Dujiao-Next public frontend endpoints.
// Authenticated commerce actions belong to the separate Channel API adapter.
type MallClient struct {
	baseURL string
	http    *http.Client
}

type APIEnvelope[T any] struct {
	StatusCode int    `json:"status_code"`
	Message    string `json:"msg"`
	Data       T      `json:"data"`
	Pagination *Pagination `json:"pagination,omitempty"`
}

type Pagination struct {
	Page      int `json:"page"`
	PageSize  int `json:"page_size"`
	Total     int `json:"total"`
	TotalPage int `json:"total_page"`
}

type MallSiteConfig struct {
	SiteName string `json:"site_name"`
	Currency string `json:"currency"`
	Languages []string `json:"languages"`
	Contact struct {
		Telegram string `json:"telegram"`
		WhatsApp string `json:"whatsapp"`
	} `json:"contact"`
}

type MallCategory struct {
	ID        int64             `json:"id"`
	ParentID  int64             `json:"parent_id"`
	Slug      string            `json:"slug"`
	Name      map[string]string `json:"name"`
	Icon      string            `json:"icon"`
	SortOrder int               `json:"sort_order"`
}

type MallProduct struct {
	CategoryID           int64             `json:"category_id"`
	Slug                 string            `json:"slug"`
	Title                map[string]string `json:"title"`
	Description          map[string]string `json:"description"`
	Content              map[string]string `json:"content"`
	PriceAmount          string            `json:"price_amount"`
	Images               []string          `json:"images"`
	Tags                 []string          `json:"tags"`
	PurchaseType         string            `json:"purchase_type"`
	MinPurchaseQuantity  int               `json:"min_purchase_quantity"`
	MaxPurchaseQuantity  int               `json:"max_purchase_quantity"`
	FulfillmentType      string            `json:"fulfillment_type"`
	ManualStockAvailable int               `json:"manual_stock_available"`
	AutoStockAvailable   int               `json:"auto_stock_available"`
	StockStatus          string            `json:"stock_status"`
	IsSoldOut            bool              `json:"is_sold_out"`
}

func NewMallClient(baseURL string) (*MallClient, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("mall base URL is empty")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("mall base URL must be an absolute http(s) URL")
	}
	return &MallClient{baseURL: baseURL, http: &http.Client{Timeout: 15 * time.Second}}, nil
}

func (c *MallClient) get(ctx context.Context, endpoint string, query url.Values, out any) error {
	if c == nil {
		return fmt.Errorf("mall API is not configured")
	}
	u, err := url.Parse(c.baseURL + mallAPIPrefix + endpoint)
	if err != nil {
		return err
	}
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("request Dujiao-Next API: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Dujiao-Next API returned HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode Dujiao-Next API response: %w", err)
	}
	return nil
}

func (c *MallClient) SiteConfig(ctx context.Context) (MallSiteConfig, error) {
	var response APIEnvelope[MallSiteConfig]
	err := c.get(ctx, "/public/config", nil, &response)
	if err == nil && response.StatusCode != 0 {
		err = fmt.Errorf("Dujiao-Next API: %s", response.Message)
	}
	return response.Data, err
}

func (c *MallClient) Categories(ctx context.Context) ([]MallCategory, error) {
	var response APIEnvelope[[]MallCategory]
	err := c.get(ctx, "/public/categories", nil, &response)
	if err == nil && response.StatusCode != 0 {
		err = fmt.Errorf("Dujiao-Next API: %s", response.Message)
	}
	return response.Data, err
}

func (c *MallClient) Products(ctx context.Context, page, pageSize int, categoryID int64, search string) ([]MallProduct, Pagination, error) {
	query := url.Values{}
	if page > 0 { query.Set("page", strconv.Itoa(page)) }
	if pageSize > 0 { query.Set("page_size", strconv.Itoa(pageSize)) }
	if categoryID > 0 { query.Set("category_id", strconv.FormatInt(categoryID, 10)) }
	if strings.TrimSpace(search) != "" { query.Set("search", strings.TrimSpace(search)) }
	var response APIEnvelope[[]MallProduct]
	err := c.get(ctx, "/public/products", query, &response)
	if err == nil && response.StatusCode != 0 {
		err = fmt.Errorf("Dujiao-Next API: %s", response.Message)
	}
	pagination := Pagination{}
	if response.Pagination != nil { pagination = *response.Pagination }
	return response.Data, pagination, err
}

func (c *MallClient) Product(ctx context.Context, slug string) (MallProduct, error) {
	var response APIEnvelope[MallProduct]
	err := c.get(ctx, "/public/products/"+url.PathEscape(slug), nil, &response)
	if err == nil && response.StatusCode != 0 {
		err = fmt.Errorf("Dujiao-Next API: %s", response.Message)
	}
	return response.Data, err
}

func localizedValue(values map[string]string, lang string) string {
	if value := strings.TrimSpace(values[lang]); value != "" { return value }
	if value := strings.TrimSpace(values["zh-CN"]); value != "" { return value }
	for _, value := range values {
		if strings.TrimSpace(value) != "" { return value }
	}
	return ""
}
