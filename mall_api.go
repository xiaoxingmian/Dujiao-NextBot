package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"sort"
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

type MallAffiliateDashboard struct {
	Opened bool `json:"opened"`
	AffiliateCode string `json:"affiliate_code"`
	Status string `json:"status"`
	PromotionPath string `json:"promotion_path"`
	ClickCount int `json:"click_count"`
	ValidOrderCount int `json:"valid_order_count"`
	ConversionRate float64 `json:"conversion_rate"`
	PendingCommission string `json:"pending_commission"`
	AvailableCommission string `json:"available_commission"`
	WithdrawnCommission string `json:"withdrawn_commission"`
}

type MallUserProfile struct {
	ID int64 `json:"id"`
	Email string `json:"email"`
	Nickname string `json:"nickname"`
	Locale string `json:"locale"`
	MemberLevelID int64 `json:"member_level_id"`
	TotalSpent string `json:"total_spent"`
	TotalRecharged string `json:"total_recharged"`
}

type MallPaymentChannel struct {
	ID uint `json:"id"`
	Name string `json:"name"`
	ProviderType string `json:"provider_type"`
	ChannelType string `json:"channel_type"`
	InteractionMode string `json:"interaction_mode"`
	Icon string `json:"icon"`
}

type MallRechargeResult struct {
	RechargeNo string `json:"recharge_no"`
	RechargeStatus string `json:"recharge_status"`
	PaymentID uint `json:"payment_id"`
	ProviderType string `json:"provider_type"`
	ChannelType string `json:"channel_type"`
	InteractionMode string `json:"interaction_mode"`
	PayURL string `json:"pay_url"`
	QRCode string `json:"qr_code"`
	WalletAddress string `json:"wallet_address"`
	ChainAmount string `json:"chain_amount"`
	Chain string `json:"chain"`
	TokenID string `json:"token_id"`
	ExpiresAt string `json:"expires_at"`
	Status string `json:"status"`
}


type MallOrderItemInput struct {
	ProductID uint `json:"product_id"`
	SKUID uint `json:"sku_id,omitempty"`
	Quantity int `json:"quantity"`
	FulfillmentType string `json:"fulfillment_type,omitempty"`
}
type MallOrderPreview struct {
	Currency string `json:"currency"`
	TotalAmount string `json:"total_amount"`
}
type MallCreateAndPayResult struct {
	OrderNo string `json:"order_no"`
	OrderPaid bool `json:"order_paid"`
	PaymentID uint `json:"payment_id"`
	ProviderType string `json:"provider_type"`
	ChannelType string `json:"channel_type"`
	InteractionMode string `json:"interaction_mode"`
	PayURL string `json:"pay_url"`
	QRCode string `json:"qr_code"`
	WalletAddress string `json:"wallet_address"`
	ChainAmount string `json:"chain_amount"`
	Chain string `json:"chain"`
	ExpiresAt string `json:"expires_at"`
	PaymentError string `json:"payment_error"`
	OnlinePayAmount string `json:"online_pay_amount"`
	WalletPaidAmount string `json:"wallet_paid_amount"`
}
type MallPaymentLaunch struct {
	PaymentID uint `json:"payment_id"`
	ProviderType string `json:"provider_type"`
	ChannelType string `json:"channel_type"`
	InteractionMode string `json:"interaction_mode"`
	PayURL string `json:"pay_url"`
	QRCode string `json:"qr_code"`
	WalletAddress string `json:"wallet_address"`
	ChainAmount string `json:"chain_amount"`
	Chain string `json:"chain"`
	ExpiresAt string `json:"expires_at"`
}

type MallFulfillment struct {
	Type         string          `json:"type"`
	Status       string          `json:"status"`
	Payload      string          `json:"payload"`
	DeliveryData json.RawMessage `json:"delivery_data"`
}

type MallOrderDetail struct {
	OrderNo     string             `json:"order_no"`
	Status      string             `json:"status"`
	Currency    string             `json:"currency"`
	TotalAmount string             `json:"total_amount"`
	Fulfillment *MallFulfillment   `json:"fulfillment"`
	Children    []MallOrderDetail  `json:"children"`
}
type MallWalletAccount struct {
	Balance string `json:"balance"`
}

type MallWalletTransaction struct {
	ID int64 `json:"id"`
	Type string `json:"type"`
	Direction string `json:"direction"`
	Amount string `json:"amount"`
	BalanceAfter string `json:"balance_after"`
	Remark string `json:"remark"`
	CreatedAt string `json:"created_at"`
}

type MallGiftCardRedeemResult struct {
	GiftCard struct {
		Code string `json:"code"`
		Amount string `json:"amount"`
		Currency string `json:"currency"`
		Status string `json:"status"`
	} `json:"gift_card"`
	Wallet MallWalletAccount `json:"wallet"`
	WalletDelta string `json:"wallet_delta"`
}

type MallLoginResult struct {
	User MallUserProfile `json:"user"`
	Token string `json:"token"`
	ExpiresAt string `json:"expires_at"`
	InviteRequired bool `json:"invite_required"`
	InviteTicket string `json:"invite_ticket"`
}

type MallOrderItem struct {
	Title map[string]string `json:"title"`
	Quantity int `json:"quantity"`
	TotalPrice string `json:"total_price"`
}

type MallOrder struct {
	OrderNo string `json:"order_no"`
	Status string `json:"status"`
	Currency string `json:"currency"`
	TotalAmount string `json:"total_amount"`
	Items []MallOrderItem `json:"items"`
}

type MallSiteConfig struct {
	SiteName string `json:"site_name"`
	Currency string `json:"currency"`
	Languages []string `json:"languages"`
	Affiliate struct {
		Enabled bool `json:"enabled"`
		MinWithdrawAmount *float64 `json:"min_withdraw_amount"`
		WithdrawChannels []string `json:"withdraw_channels"`
	} `json:"affiliate"`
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

type MallSKU struct {
	ID uint `json:"id"`
	SKUCode string `json:"sku_code"`
	SpecValues map[string]any `json:"spec_values"`
	PriceAmount string `json:"price_amount"`
	PromotionPriceAmount string `json:"promotion_price_amount"`
	MemberPriceAmount string `json:"member_price_amount"`
	ManualStockTotal int `json:"manual_stock_total"`
	ManualStockSold int `json:"manual_stock_sold"`
	AutoStockAvailable int `json:"auto_stock_available"`
	UpstreamStock int `json:"upstream_stock"`
	StockStatus string `json:"stock_status"`
	StockDisplayMode string `json:"stock_display_mode"`
	StockDisplay string `json:"stock_display"`
	StockRangeMin *int `json:"stock_range_min"`
	StockRangeMax *int `json:"stock_range_max"`
	StockQuantityHidden bool `json:"stock_quantity_hidden"`
	IsSoldOut bool `json:"is_sold_out"`
	IsActive bool `json:"is_active"`
}

type MallMemberLevelPrice struct {
	MemberLevelID int64 `json:"member_level_id"`
	SKUID uint `json:"sku_id"`
	PriceAmount string `json:"price_amount"`
}
type MallProduct struct {
	ID uint `json:"id"`
	ManualFormSchema map[string]any `json:"manual_form_schema"`
	SKUs []MallSKU `json:"skus"`
	MemberPrices []MallMemberLevelPrice `json:"member_prices"`
	PromotionPriceAmount string `json:"promotion_price_amount"`
	StockDisplayMode string `json:"stock_display_mode"`
	StockDisplay string `json:"stock_display"`
	StockRangeMin *int `json:"stock_range_min"`
	StockRangeMax *int `json:"stock_range_max"`
	StockQuantityHidden bool `json:"stock_quantity_hidden"`
	PaymentChannelIDs []uint `json:"payment_channel_ids"`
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

func (c *MallClient) request(ctx context.Context, method, endpoint string, query url.Values, token string, payload any, out any) error {
	if c == nil {
		return fmt.Errorf("mall API is not configured")
	}
	u, err := url.Parse(c.baseURL + mallAPIPrefix + endpoint)
	if err != nil {
		return err
	}
	u.RawQuery = query.Encode()
	var requestBody io.Reader
	if payload != nil {
		encoded, marshalErr := json.Marshal(payload)
		if marshalErr != nil { return marshalErr }
		requestBody = strings.NewReader(string(encoded))
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), requestBody)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil { req.Header.Set("Content-Type", "application/json") }
	if token != "" { req.Header.Set("Authorization", "Bearer "+token) }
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

func (c *MallClient) get(ctx context.Context, endpoint string, query url.Values, out any) error {
	return c.request(ctx, http.MethodGet, endpoint, query, "", nil, out)
}

func (c *MallClient) post(ctx context.Context, endpoint, token string, payload any, out any) error {
	return c.request(ctx, http.MethodPost, endpoint, nil, token, payload, out)
}

func (c *MallClient) TelegramLogin(ctx context.Context, botToken string, user User) (MallLoginResult, error) {
	authDate := time.Now().Unix()
	fields := map[string]string{"auth_date": strconv.FormatInt(authDate, 10), "id": strconv.FormatInt(user.ID, 10)}
	if user.FirstName != "" { fields["first_name"] = user.FirstName }
	if user.LastName != "" { fields["last_name"] = user.LastName }
	if user.Username != "" { fields["username"] = user.Username }
	keys := make([]string, 0, len(fields))
	for key := range fields { keys = append(keys, key) }
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, key := range keys { lines = append(lines, key+"="+fields[key]) }
	secret := sha256.Sum256([]byte(botToken))
	mac := hmac.New(sha256.New, secret[:])
	_, _ = mac.Write([]byte(strings.Join(lines, "\n")))
	payload := map[string]any{"id": user.ID, "auth_date": authDate, "hash": hex.EncodeToString(mac.Sum(nil))}
	if user.FirstName != "" { payload["first_name"] = user.FirstName }
	if user.LastName != "" { payload["last_name"] = user.LastName }
	if user.Username != "" { payload["username"] = user.Username }
	var response APIEnvelope[MallLoginResult]
	err := c.post(ctx, "/auth/telegram/login", "", payload, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}

func (c *MallClient) CompleteInviteRegistration(ctx context.Context, ticket, inviteCode string) (MallLoginResult, error) {
	var response APIEnvelope[MallLoginResult]
	err := c.post(ctx, "/auth/invite/complete", "", map[string]string{"invite_ticket": strings.TrimSpace(ticket), "invite_code": strings.TrimSpace(inviteCode)}, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}

func (c *MallClient) Me(ctx context.Context, token string) (MallUserProfile, error) {
	var response APIEnvelope[MallUserProfile]
	err := c.request(ctx, http.MethodGet, "/me", nil, token, nil, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}

func (c *MallClient) Orders(ctx context.Context, token, status string) ([]MallOrder, Pagination, error) {
	query := url.Values{"page": {"1"}, "page_size": {"1"}}
	if status != "" { query.Set("status", status) }
	var response APIEnvelope[[]MallOrder]
	err := c.request(ctx, http.MethodGet, "/orders", query, token, nil, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	page := Pagination{}
	if response.Pagination != nil { page = *response.Pagination }
	return response.Data, page, err
}

func (c *MallClient) OrdersPage(ctx context.Context, token, status string, page, pageSize int) ([]MallOrder, Pagination, error) {
	query := url.Values{"page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(pageSize)}}
	if status != "" { query.Set("status", status) }
	var response APIEnvelope[[]MallOrder]
	err := c.request(ctx, http.MethodGet, "/orders", query, token, nil, &response)
	if err == nil && response.StatusCode != 0 {
		err = fmt.Errorf("Dujiao-Next API: %s", response.Message)
	}
	pagination := Pagination{}
	if response.Pagination != nil { pagination = *response.Pagination }
	return response.Data, pagination, err
}


func (c *MallClient) PreviewOrder(ctx context.Context, token string, items []MallOrderItemInput, formData map[string]map[string]any, affiliateCodes ...string) (MallOrderPreview, error) {
	var response APIEnvelope[MallOrderPreview]
	payload := map[string]any{"items": items}
	if len(formData) > 0 { payload["manual_form_data"] = formData }
	if len(affiliateCodes) > 0 && strings.TrimSpace(affiliateCodes[0]) != "" { payload["affiliate_code"] = strings.TrimSpace(affiliateCodes[0]) }
	err := c.post(ctx, "/orders/preview", token, payload, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}
func (c *MallClient) OrderPaymentChannels(ctx context.Context, token, amount string, items []MallOrderItemInput) ([]MallPaymentChannel, error) {
	var response APIEnvelope[[]MallPaymentChannel]
	err := c.post(ctx, "/order/payment-channels", token, map[string]any{"amount": amount, "items": items}, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}
func (c *MallClient) CreateOrderAndPay(ctx context.Context, token string, items []MallOrderItemInput, channelID uint, useBalance bool, formData map[string]map[string]any, affiliateCodes ...string) (MallCreateAndPayResult, error) {
	var response APIEnvelope[MallCreateAndPayResult]
	payload := map[string]any{"items": items, "channel_id": channelID, "use_balance": useBalance}
	if len(formData) > 0 { payload["manual_form_data"] = formData }
	if len(affiliateCodes) > 0 && strings.TrimSpace(affiliateCodes[0]) != "" { payload["affiliate_code"] = strings.TrimSpace(affiliateCodes[0]) }
	err := c.post(ctx, "/orders/create-and-pay", token, payload, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}
func (c *MallClient) CreatePayment(ctx context.Context, token, orderNo string, channelID uint) (MallPaymentLaunch, error) {
	var response APIEnvelope[MallPaymentLaunch]
	err := c.post(ctx, "/payments", token, map[string]any{"order_no": orderNo, "channel_id": channelID}, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}

func (c *MallClient) CaptureOrderPayment(ctx context.Context, token string, paymentID uint) error {
	var response APIEnvelope[map[string]any]
	err := c.post(ctx, fmt.Sprintf("/payments/%d/capture", paymentID), token, map[string]any{}, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return err
}
func (c *MallClient) CancelOrder(ctx context.Context, token, orderNo string) (MallOrderDetail, error) {
	var response APIEnvelope[MallOrderDetail]
	err := c.post(ctx, "/orders/"+url.PathEscape(orderNo)+"/cancel", token, map[string]any{}, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}

func (c *MallClient) OrderDetail(ctx context.Context, token, orderNo string) (MallOrderDetail, error) {
	var response APIEnvelope[MallOrderDetail]
	err := c.request(ctx, http.MethodGet, "/orders/"+url.PathEscape(orderNo), nil, token, nil, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}

func (c *MallClient) Wallet(ctx context.Context, token string) (MallWalletAccount, error) {
	var response APIEnvelope[MallWalletAccount]
	err := c.request(ctx, http.MethodGet, "/wallet", nil, token, nil, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}

func (c *MallClient) WalletTransactions(ctx context.Context, token string, page, pageSize int) ([]MallWalletTransaction, Pagination, error) {
	query := url.Values{"page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(pageSize)}}
	var response APIEnvelope[[]MallWalletTransaction]
	err := c.request(ctx, http.MethodGet, "/wallet/transactions", query, token, nil, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	pagination := Pagination{}
	if response.Pagination != nil { pagination = *response.Pagination }
	return response.Data, pagination, err
}

func (c *MallClient) WalletPaymentChannels(ctx context.Context, token, amount string) ([]MallPaymentChannel, error) {
	var response APIEnvelope[[]MallPaymentChannel]
	err := c.post(ctx, "/wallet/payment-channels", token, map[string]string{"amount": strings.TrimSpace(amount)}, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}

func (c *MallClient) WalletRecharge(ctx context.Context, token, amount string, channelID uint) (MallRechargeResult, error) {
	var response APIEnvelope[MallRechargeResult]
	payload := map[string]any{"amount": strings.TrimSpace(amount), "channel_id": channelID}
	err := c.post(ctx, "/wallet/recharge", token, payload, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}

func (c *MallClient) CaptureRechargePayment(ctx context.Context, token string, paymentID uint) (MallRechargeResult, error) {
	var response APIEnvelope[MallRechargeResult]
	err := c.post(ctx, fmt.Sprintf("/wallet/recharge/payments/%d/capture", paymentID), token, map[string]any{}, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}

func (c *MallClient) RedeemGiftCard(ctx context.Context, token, code string) (MallGiftCardRedeemResult, error) {
	var response APIEnvelope[MallGiftCardRedeemResult]
	err := c.post(ctx, "/gift-cards/redeem", token, map[string]string{"code": strings.TrimSpace(code)}, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}

func (c *MallClient) AffiliateDashboard(ctx context.Context, token string) (MallAffiliateDashboard, error) {
	var response APIEnvelope[MallAffiliateDashboard]
	err := c.request(ctx, http.MethodGet, "/affiliate/dashboard", nil, token, nil, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return response.Data, err
}

func (c *MallClient) OpenAffiliate(ctx context.Context, token string) error {
	var response APIEnvelope[json.RawMessage]
	err := c.post(ctx, "/affiliate/open", token, map[string]any{}, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return err
}

func (c *MallClient) AffiliateRecords(ctx context.Context, token, kind string, page, pageSize int) ([]map[string]any, Pagination, error) {
	endpoint := "/affiliate/commissions"
	if kind == "withdraws" { endpoint = "/affiliate/withdraws" }
	query := url.Values{"page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(pageSize)}}
	var response APIEnvelope[[]map[string]any]
	err := c.request(ctx, http.MethodGet, endpoint, query, token, nil, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	pagination := Pagination{}
	if response.Pagination != nil { pagination = *response.Pagination }
	return response.Data, pagination, err
}

func (c *MallClient) ApplyAffiliateWithdraw(ctx context.Context, token, amount, channel, account string) error {
	var response APIEnvelope[json.RawMessage]
	err := c.post(ctx, "/affiliate/withdraws", token, map[string]string{
		"amount": strings.TrimSpace(amount), "channel": strings.TrimSpace(channel), "account": strings.TrimSpace(account),
	}, &response)
	if err == nil && response.StatusCode != 0 { err = fmt.Errorf("Dujiao-Next API: %s", response.Message) }
	return err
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

func (c *MallClient) Products(ctx context.Context, page, pageSize int, categoryID int64, search string, tokens ...string) ([]MallProduct, Pagination, error) {
	query := url.Values{}
	if page > 0 { query.Set("page", strconv.Itoa(page)) }
	if pageSize > 0 { query.Set("page_size", strconv.Itoa(pageSize)) }
	if categoryID > 0 { query.Set("category_id", strconv.FormatInt(categoryID, 10)) }
	if strings.TrimSpace(search) != "" { query.Set("search", strings.TrimSpace(search)) }
	var response APIEnvelope[[]MallProduct]
	token := ""
	if len(tokens)>0 { token = strings.TrimSpace(tokens[0]) }
	err := c.request(ctx, http.MethodGet, "/public/products", query, token, nil, &response)
	if err == nil && response.StatusCode != 0 {
		err = fmt.Errorf("Dujiao-Next API: %s", response.Message)
	}
	pagination := Pagination{}
	if response.Pagination != nil { pagination = *response.Pagination }
	return response.Data, pagination, err
}

func (c *MallClient) Product(ctx context.Context, slug string, tokens ...string) (MallProduct, error) {
	var response APIEnvelope[MallProduct]
	token := ""
	if len(tokens) > 0 { token = strings.TrimSpace(tokens[0]) }
	err := c.request(ctx, http.MethodGet, "/public/products/"+url.PathEscape(slug), nil, token, nil, &response)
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
