package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	_ "modernc.org/sqlite"
)

const telegramAPI = "https://api.telegram.org/bot"

type TelegramResponse[T any] struct {
	OK     bool   `json:"ok"`
	Result T      `json:"result"`
	Desc   string `json:"description"`
}

type Update struct {
	UpdateID      int            `json:"update_id"`
	Message       *Message       `json:"message"`
	CallbackQuery *CallbackQuery `json:"callback_query"`
}

type Message struct {
	MessageID int  `json:"message_id"`
	From      User `json:"from"`
	Chat      Chat `json:"chat"`
	Text      string `json:"text"`
}

type User struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName string `json:"last_name"`
	Username  string `json:"username"`
}

type Chat struct {
	ID int64 `json:"id"`
}

type CallbackQuery struct {
	ID      string   `json:"id"`
	From    User     `json:"from"`
	Message *Message `json:"message"`
	Data    string   `json:"data"`
}

type InlineKeyboardButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data,omitempty"`
}

type ReplyMarkup struct {
	InlineKeyboard [][]InlineKeyboardButton `json:"inline_keyboard"`
}

type Bot struct {
	token string
	db    *sql.DB
	http  *http.Client
	mall  *MallClient
}

var languageNames = map[string]string{
	"zh-CN": "简体中文",
	"zh-TW": "繁體中文",
	"en-US": "English",
}

func main() {
	token := strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
	if token == "" {
		log.Fatal("TELEGRAM_BOT_TOKEN is required")
	}

	dbPath := os.Getenv("DATABASE_PATH")
	if dbPath == "" {
		dbPath = "./data/bot.db"
	}
	if err := os.MkdirAll("./data", 0700); err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS users (
		telegram_id INTEGER PRIMARY KEY,
		username TEXT NOT NULL DEFAULT '',
		first_name TEXT NOT NULL DEFAULT '',
		mall_token TEXT NOT NULL DEFAULT '',
		language TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)
	// Upgrade databases created by earlier bot versions. Ignore duplicate-column errors.
	_, _ = db.Exec("ALTER TABLE users ADD COLUMN mall_token TEXT NOT NULL DEFAULT ''")`); err != nil {
		log.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS user_stats (
		telegram_id INTEGER PRIMARY KEY,
		wallet_balance REAL NOT NULL DEFAULT 0,
		completed_orders INTEGER NOT NULL DEFAULT 0,
		total_spent REAL NOT NULL DEFAULT 0
	)`); err != nil {
		log.Fatal(err)
	}

	var mall *MallClient
	if baseURL := strings.TrimSpace(os.Getenv("MALL_BASE_URL")); baseURL != "" {
		mall, err = NewMallClient(baseURL)
		if err != nil {
			log.Fatalf("configure Dujiao-Next API: %v", err)
		}
	}
	bot := &Bot{token: token, db: db, http: &http.Client{Timeout: 40 * time.Second}, mall: mall}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Println("Dujiao-Next Telegram Bot starting (long polling)")
	if err := bot.poll(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}

func (b *Bot) api(ctx context.Context, method string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, telegramAPI+b.token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var result TelegramResponse[json.RawMessage]
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}
	if !result.OK {
		return fmt.Errorf("Telegram %s: %s", method, result.Desc)
	}
	if out != nil {
		return json.Unmarshal(result.Result, out)
	}
	return nil
}

func (b *Bot) poll(ctx context.Context) error {
	var offset int
	for {
		var updates []Update
		err := b.api(ctx, "getUpdates", map[string]any{
			"offset": offset, "timeout": 30,
			"allowed_updates": []string{"message", "callback_query"},
		}, &updates)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			log.Printf("poll error: %v", err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(3 * time.Second):
			}
			continue
		}
		for _, update := range updates {
			offset = update.UpdateID + 1
			if update.Message != nil {
				b.handleMessage(ctx, update.Message)
			}
			if update.CallbackQuery != nil {
				b.handleCallback(ctx, update.CallbackQuery)
			}
		}
	}
}

func (b *Bot) upsertUser(user User) error {
	_, err := b.db.Exec(`INSERT INTO users (telegram_id, username, first_name)
		VALUES (?, ?, ?)
		ON CONFLICT(telegram_id) DO UPDATE SET
		username=excluded.username, first_name=excluded.first_name,
		updated_at=CURRENT_TIMESTAMP`, user.ID, user.Username, user.FirstName)
	return err
}

func (b *Bot) saveMallToken(id int64, token string) error {
	_, err := b.db.Exec("UPDATE users SET mall_token=?, updated_at=CURRENT_TIMESTAMP WHERE telegram_id=?", token, id)
	return err
}

func (b *Bot) getMallToken(id int64) string {
	var token string
	_ = b.db.QueryRow("SELECT mall_token FROM users WHERE telegram_id=?", id).Scan(&token)
	return token
}

func (b *Bot) syncMallUser(ctx context.Context, user User) (MallUserProfile, int, bool) {
	if b.mall == nil { return MallUserProfile{}, 0, false }
	token := b.getMallToken(user.ID)
	if token == "" {
		login, err := b.mall.TelegramLogin(ctx, b.token, user)
		if err != nil { log.Printf("Dujiao-Next Telegram login: %v", err); return MallUserProfile{}, 0, false }
		token = login.Token
		if token == "" { return MallUserProfile{}, 0, false }
		if err := b.saveMallToken(user.ID, token); err != nil { log.Printf("save mall token: %v", err); return MallUserProfile{}, 0, false }
	}
	profile, err := b.mall.Me(ctx, token)
	if err != nil { log.Printf("Dujiao-Next user profile: %v", err); return MallUserProfile{}, 0, false }
	_, page, err := b.mall.Orders(ctx, token, "completed")
	if err != nil { log.Printf("Dujiao-Next completed orders: %v", err); return profile, 0, true }
	return profile, page.Total, true
}

func (b *Bot) getLanguage(id int64) string {
	var lang string
	if err := b.db.QueryRow("SELECT language FROM users WHERE telegram_id = ?", id).Scan(&lang); err != nil {
		return ""
	}
	return lang
}

func (b *Bot) setLanguage(user User, lang string) error {
	if _, ok := languageNames[lang]; !ok {
		return fmt.Errorf("unsupported language %q", lang)
	}
	if err := b.upsertUser(user); err != nil {
		return err
	}
	_, err := b.db.Exec("UPDATE users SET language=?, updated_at=CURRENT_TIMESTAMP WHERE telegram_id=?", lang, user.ID)
	return err
}

func (b *Bot) handleMessage(ctx context.Context, msg *Message) {
	if msg.From.ID == 0 || msg.Chat.ID == 0 {
		return
	}
	if err := b.upsertUser(msg.From); err != nil {
		log.Printf("save user: %v", err)
		return
	}
	parts := strings.Fields(msg.Text)
	if len(parts) == 0 {
		return
	}
	command := strings.ToLower(parts[0])
	switch command {
	case "/start":
		if lang := b.getLanguage(msg.From.ID); lang == "" {
			b.sendLanguagePicker(ctx, msg.Chat.ID)
		} else {
			b.sendHome(ctx, msg.Chat.ID, lang, msg.From)
		}
	case "/language":
		b.sendLanguagePicker(ctx, msg.Chat.ID)
	case "/help":
		lang := b.getLanguage(msg.From.ID)
		if lang == "" {
			b.sendLanguagePicker(ctx, msg.Chat.ID)
			return
		}
		b.sendText(ctx, msg.Chat.ID, localized(lang, "help"))
	default:
		if strings.TrimSpace(msg.Text) != "" {
			lang := b.getLanguage(msg.From.ID)
			if lang == "" {
				b.sendLanguagePicker(ctx, msg.Chat.ID)
			} else {
				b.sendText(ctx, msg.Chat.ID, localized(lang, "unknown"))
			}
		}
	}
}

func (b *Bot) sendLanguagePicker(ctx context.Context, chatID int64) {
	text := "🌐 请选择您的语言 / Please select your language:"
	markup := ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{{
		{Text: "🇨🇳 简体中文", CallbackData: "lang:zh-CN"},
		{Text: "🇹🇼 繁體中文", CallbackData: "lang:zh-TW"},
		{Text: "🇺🇸 English", CallbackData: "lang:en-US"},
	}}}
	if err := b.send(ctx, chatID, text, markup); err != nil {
		log.Printf("send language picker: %v", err)
	}
}

func (b *Bot) handleCallback(ctx context.Context, q *CallbackQuery) {
	if q == nil {
		return
	}
	chatID := q.From.ID
	if q.Message != nil {
		chatID = q.Message.Chat.ID
	}
	if strings.HasPrefix(q.Data, "lang:") {
		lang := strings.TrimPrefix(q.Data, "lang:")
		if err := b.setLanguage(q.From, lang); err != nil {
			log.Printf("set language: %v", err)
			b.answerCallback(ctx, q.ID, "Language selection failed")
			return
		}
		b.answerCallback(ctx, q.ID, "OK")
		b.sendHome(ctx, chatID, lang, q.From)
		return
	}
	lang := b.getLanguage(q.From.ID)
	switch {
	case q.Data == "menu:language":
		b.answerCallback(ctx, q.ID, "")
		b.sendLanguagePicker(ctx, chatID)
	case q.Data == "menu:home":
		b.answerCallback(ctx, q.ID, "")
		b.sendHome(ctx, chatID, lang, q.From)
	case q.Data == "menu:help":
		b.answerCallback(ctx, q.ID, "")
		b.sendText(ctx, chatID, localized(lang, "help"))
	case q.Data == "menu:products" || q.Data == "products:categories":
		b.answerCallback(ctx, q.ID, "")
		b.sendCategories(ctx, chatID, lang)
	case strings.HasPrefix(q.Data, "products:category:"):
		b.answerCallback(ctx, q.ID, "")
		id, err := strconv.ParseInt(strings.TrimPrefix(q.Data, "products:category:"), 10, 64)
		if err != nil { b.sendText(ctx, chatID, localized(lang, "unknown")); return }
		b.sendProductList(ctx, chatID, lang, id, 1)
	case strings.HasPrefix(q.Data, "products:page:"):
		b.answerCallback(ctx, q.ID, "")
		parts := strings.Split(q.Data, ":")
		if len(parts) != 4 { return }
		categoryID, e1 := strconv.ParseInt(parts[2], 10, 64)
		page, e2 := strconv.Atoi(parts[3])
		if e1 != nil || e2 != nil || page < 1 { return }
		b.sendProductList(ctx, chatID, lang, categoryID, page)
	case strings.HasPrefix(q.Data, "products:item:"):
		b.answerCallback(ctx, q.ID, "")
		slug := strings.TrimPrefix(q.Data, "products:item:")
		b.sendProductDetail(ctx, chatID, lang, slug)
	case q.Data == "products:back":
		b.answerCallback(ctx, q.ID, "")
		b.sendCategories(ctx, chatID, lang)
	default:
		b.answerCallback(ctx, q.ID, "")
		b.sendText(ctx, chatID, localized(lang, "coming_soon"))
	}
}

func (b *Bot) sendCategories(ctx context.Context, chatID int64, lang string) {
	if b.mall == nil {
		b.sendText(ctx, chatID, localized(lang, "mall_not_configured"))
		return
	}
	categories, err := b.mall.Categories(ctx)
	if err != nil {
		log.Printf("load categories: %v", err)
		b.sendText(ctx, chatID, localized(lang, "api_error"))
		return
	}
	rows := make([][]InlineKeyboardButton, 0, len(categories)+1)
	for _, category := range categories {
		label := localizedValue(category.Name, lang)
		if label == "" { label = category.Slug }
		if category.Icon != "" { label = category.Icon + " " + label }
		rows = append(rows, []InlineKeyboardButton{{Text: label, CallbackData: fmt.Sprintf("products:category:%d", category.ID)}})
	}
	rows = append(rows, []InlineKeyboardButton{{Text: localized(lang, "back_home"), CallbackData: "menu:home"}})
	if len(categories) == 0 {
		b.sendText(ctx, chatID, localized(lang, "no_categories"))
		return
	}
	_ = b.send(ctx, chatID, localized(lang, "select_category"), ReplyMarkup{InlineKeyboard: rows})
}

func (b *Bot) sendProductList(ctx context.Context, chatID int64, lang string, categoryID int64, page int) {
	if b.mall == nil { b.sendText(ctx, chatID, localized(lang, "mall_not_configured")); return }
	products, pagination, err := b.mall.Products(ctx, page, 8, categoryID, "")
	if err != nil {
		log.Printf("load products: %v", err)
		b.sendText(ctx, chatID, localized(lang, "api_error"))
		return
	}
	if len(products) == 0 { b.sendText(ctx, chatID, localized(lang, "no_products")); return }
	rows := make([][]InlineKeyboardButton, 0, len(products)+2)
	for _, product := range products {
		title := localizedValue(product.Title, lang)
		if title == "" { title = product.Slug }
		price := product.PriceAmount
		label := title
		if price != "" { label += " · " + price }
		if product.IsSoldOut { label += " · " + localized(lang, "sold_out") }
		rows = append(rows, []InlineKeyboardButton{{Text: label, CallbackData: "products:item:" + product.Slug}})
	}
	nav := []InlineKeyboardButton{}
	if page > 1 { nav = append(nav, InlineKeyboardButton{Text: "‹", CallbackData: fmt.Sprintf("products:page:%d:%d", categoryID, page-1)}) }
	if pagination.TotalPage > page { nav = append(nav, InlineKeyboardButton{Text: "›", CallbackData: fmt.Sprintf("products:page:%d:%d", categoryID, page+1)}) }
	if len(nav)>0 { rows=append(rows,nav) }
	rows=append(rows,[]InlineKeyboardButton{{Text: localized(lang,"back_categories"),CallbackData:"products:back"},{Text:localized(lang,"back_home"),CallbackData:"menu:home"}})
	_ = b.send(ctx, chatID, localized(lang,"product_list_title"), ReplyMarkup{InlineKeyboard:rows})
}

func (b *Bot) sendProductDetail(ctx context.Context, chatID int64, lang, slug string) {
	if b.mall == nil { b.sendText(ctx, chatID, localized(lang, "mall_not_configured")); return }
	product, err := b.mall.Product(ctx, slug)
	if err != nil {
		log.Printf("load product detail: %v", err)
		b.sendText(ctx, chatID, localized(lang, "api_error"))
		return
	}
	title := localizedValue(product.Title, lang)
	description := localizedValue(product.Description, lang)
	if description == "" { description = localizedValue(product.Content, lang) }
	stock := localized(lang,"in_stock")
	if product.IsSoldOut { stock = localized(lang,"sold_out") }
	message := fmt.Sprintf("🛍 %s\n\n%s\n\n💰 %s: %s\n📦 %s: %s", title, description, localized(lang,"price"), product.PriceAmount, localized(lang,"stock"), stock)
	markup := ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{
		{{Text: localized(lang,"back_products"), CallbackData: fmt.Sprintf("products:category:%d",product.CategoryID)}},
		{{Text: localized(lang,"back_home"), CallbackData:"menu:home"}},
	}}
	_ = b.send(ctx,chatID,message,markup)
}

type UserStats struct {
	WalletBalance float64
	CompletedOrders int
	TotalSpent float64
}

func (b *Bot) getUserStats(id int64) UserStats {
	var stats UserStats
	_ = b.db.QueryRow(`SELECT wallet_balance, completed_orders, total_spent FROM user_stats WHERE telegram_id = ?`, id).Scan(&stats.WalletBalance, &stats.CompletedOrders, &stats.TotalSpent)
	return stats
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" { return value }
	return fallback
}

func (b *Bot) sendHome(ctx context.Context, chatID int64, lang string, user User) {
	name := strings.TrimSpace(user.FirstName)
	if name == "" { name = user.Username }
	if name == "" { name = "用户" }
	stats := b.getUserStats(user.ID)
	profile, completedOrders, synced := b.syncMallUser(ctx, user)
	if synced {
		if amount, err := strconv.ParseFloat(profile.TotalSpent, 64); err == nil { stats.TotalSpent = amount }
		stats.CompletedOrders = completedOrders
	}
	currency := envOr("CURRENCY_SYMBOL", "¥")
	shopName := envOr("SHOP_NAME", "✨ Demo机器人")
	if b.mall != nil {
		if site, err := b.mall.SiteConfig(ctx); err == nil {
			if strings.TrimSpace(os.Getenv("SHOP_NAME")) == "" && site.SiteName != "" {
				shopName = "✨ " + site.SiteName
			}
			if strings.TrimSpace(os.Getenv("CURRENCY_SYMBOL")) == "" {
				switch strings.ToUpper(site.Currency) {
				case "USD":
					currency = "$"
				case "TWD":
					currency = "NT$"
				case "CNY":
					currency = "¥"
				case "EUR":
					currency = "€"
				}
			}
		} else {
			log.Printf("load Dujiao-Next site config: %v", err)
		}
	}
	text := fmt.Sprintf("%s\n\n%s\n\n👋 %s\n\n👤 ID: %d\n💰 %s: %s%.2f\n📦 %s: %d\n💳 %s: %s%.2f\n\n👇 %s",
		shopName, envOr("SHOP_DESCRIPTION", "Dujiao-Next 商城机器人"),
		localized(lang, "greeting"), user.ID, localized(lang, "balance"), currency, stats.WalletBalance,
		localized(lang, "completed_orders"), stats.CompletedOrders, localized(lang, "total_spent"), currency, stats.TotalSpent,
		localized(lang, "choose_action"))
	text = strings.ReplaceAll(text, "{name}", name)
	markup := ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{
		{{Text: localized(lang, "products"), CallbackData: "menu:products"}, {Text: localized(lang, "orders"), CallbackData: "menu:orders"}},
		{{Text: localized(lang, "wallet"), CallbackData: "menu:wallet"}, {Text: localized(lang, "affiliate"), CallbackData: "menu:affiliate"}},
		{{Text: localized(lang, "giftcard"), CallbackData: "menu:giftcard"}, {Text: localized(lang, "language"), CallbackData: "menu:language"}},
		{{Text: localized(lang, "help_button"), CallbackData: "menu:help"}, {Text: "Mini App", CallbackData: "menu:miniapp"}},
	}}
	if cover := strings.TrimSpace(os.Getenv("SHOP_COVER_URL")); cover != "" {
		if err := b.sendPhoto(ctx, chatID, cover); err != nil { log.Printf("send cover: %v", err) }
	}
	if err := b.send(ctx, chatID, text, markup); err != nil { log.Printf("send home: %v", err) }
}

func (b *Bot) sendPhoto(ctx context.Context, chatID int64, photo string) error {
	return b.api(ctx, "sendPhoto", map[string]any{"chat_id": chatID, "photo": photo}, nil)
}

func (b *Bot) sendText(ctx context.Context, chatID int64, text string) {
	if err := b.send(ctx, chatID, text, ReplyMarkup{}); err != nil {
		log.Printf("send message: %v", err)
	}
}

func (b *Bot) send(ctx context.Context, chatID int64, text string, markup ReplyMarkup) error {
	payload := map[string]any{"chat_id": chatID, "text": text}
	if len(markup.InlineKeyboard) > 0 {
		payload["reply_markup"] = markup
	}
	return b.api(ctx, "sendMessage", payload, nil)
}

func (b *Bot) answerCallback(ctx context.Context, id, text string) {
	_ = b.api(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": id, "text": text}, nil)
}

func localized(lang, key string) string {
	dict := map[string]map[string]string{
		"zh-CN": {"greeting":"你好呀，{name}！","mall_not_configured":"商城尚未配置，请稍后再试。","api_error":"暂时无法连接商城，请稍后重试。","no_categories":"暂无商品分类。","no_products":"该分类暂无商品。","select_category":"请选择商品分类：","product_list_title":"🛍 商品列表","price":"价格","stock":"库存","in_stock":"有库存","sold_out":"已售罄","back_home":"🏠 返回首页","back_categories":"‹ 分类","back_products":"‹ 商品列表","mall_not_configured":"商城尚未配置，请稍后再试。","api_error":"暂时无法连接商城，请稍后重试。","no_categories":"暂无商品分类。","no_products":"该分类暂无商品。","select_category":"请选择商品分类：","product_list_title":"🛍 商品列表","price":"价格","stock":"库存","in_stock":"有库存","sold_out":"已售罄","back_home":"🏠 返回首页","back_categories":"‹ 分类","back_products":"‹ 商品列表","balance":"余额","completed_orders":"已完成订单","total_spent":"总消费","choose_action":"请选择操作","products":"🛍 开始购物","orders":"📦 我的订单","wallet":"💰 我的钱包","affiliate":"📣 推广返利","giftcard":"🎁 礼品卡兑换","language":"🌐 切换语言","help_button":"❓ 帮助中心","help":"使用下方菜单浏览商城。\n/start 返回首页\n/language 切换语言\n/help 查看帮助","unknown":"暂不支持此操作，请使用下方菜单。","coming_soon":"该功能正在开发中。"},
		"zh-TW": {"greeting":"你好呀，{name}！","balance":"餘額","completed_orders":"已完成訂單","total_spent":"總消費","choose_action":"請選擇操作","products":"🛍 開始購物","orders":"📦 我的訂單","wallet":"💰 我的錢包","affiliate":"📣 推廣返利","giftcard":"🎁 禮品卡兌換","language":"🌐 切換語言","help_button":"❓ 幫助中心","help":"使用下方選單瀏覽商城。\n/start 返回首頁\n/language 切換語言\n/help 查看幫助","unknown":"暫不支援此操作，請使用下方選單。","coming_soon":"此功能正在開發中。"},
		"en-US": {"greeting":"Hello, {name}!","mall_not_configured":"The store is not configured yet.","api_error":"Unable to reach the store. Please try again later.","no_categories":"No categories found.","no_products":"No products in this category.","select_category":"Choose a category:","product_list_title":"🛍 Products","price":"Price","stock":"Stock","in_stock":"In stock","sold_out":"Sold out","back_home":"🏠 Home","back_categories":"‹ Categories","back_products":"‹ Products","balance":"Balance","completed_orders":"Completed orders","total_spent":"Total spent","choose_action":"Please choose an action","products":"🛍 Shop","orders":"📦 My orders","wallet":"💰 My wallet","affiliate":"📣 Affiliate","giftcard":"🎁 Gift card","language":"🌐 Language","help_button":"❓ Help center","help":"Use the menu below to browse the store.\n/start Home\n/language Change language\n/help Help","unknown":"This action is not available yet. Please use the menu.","coming_soon":"This feature is under development."},
	}
	if messages, ok := dict[lang]; ok { if value, ok := messages[key]; ok { return value } }
	return dict["zh-CN"][key]
}
