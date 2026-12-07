package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime/multipart"
	"log"
	"net/http"
	"net/url"
	"net/mail"
	"regexp"
	"runtime"
	"unicode/utf8"
	"os"
	"os/signal"
	"strconv"
	"sort"
	"strings"
	"syscall"
	"time"

	qrcode "github.com/skip2/go-qrcode"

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
	Text         string       `json:"text"`
	CallbackData string       `json:"callback_data,omitempty"`
	URL          string       `json:"url,omitempty"`
	WebApp       *WebAppInfo  `json:"web_app,omitempty"`
}

type WebAppInfo struct {
	URL string `json:"url"`
}

type ReplyMarkup struct {
	InlineKeyboard [][]InlineKeyboardButton `json:"inline_keyboard"`
}

type Bot struct {
	token string
	username string
	db    *sql.DB
	http  *http.Client
	mall  *MallClient
	channel *ChannelClient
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
	)`); err != nil {
		log.Fatal(err)
	}
	if _, err := db.Exec("ALTER TABLE users ADD COLUMN affiliate_code TEXT NOT NULL DEFAULT ''"); err != nil && !strings.Contains(strings.ToLower(err.Error()), "duplicate column") { log.Printf("users affiliate_code migration: %v", err) }
	for _, migration := range []string{"ALTER TABLE users ADD COLUMN invite_ticket TEXT NOT NULL DEFAULT ''","ALTER TABLE users ADD COLUMN pending_invite_code TEXT NOT NULL DEFAULT ''"} {
		if _, err := db.Exec(migration); err != nil && !strings.Contains(strings.ToLower(err.Error()), "duplicate column") { log.Printf("users invite migration: %v",err) }
	}

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS user_stats (
		telegram_id INTEGER PRIMARY KEY,
		wallet_balance REAL NOT NULL DEFAULT 0,
		completed_orders INTEGER NOT NULL DEFAULT 0,
		total_spent REAL NOT NULL DEFAULT 0
	)`); err != nil {
		log.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS recharge_sessions (
		telegram_id INTEGER PRIMARY KEY,
		amount TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		log.Fatal(err)
	}

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS gift_card_sessions (
		telegram_id INTEGER PRIMARY KEY,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		log.Fatal(err)
	}

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS affiliate_withdraw_sessions (
		telegram_id INTEGER PRIMARY KEY,
		stage TEXT NOT NULL DEFAULT 'amount',
		amount TEXT NOT NULL DEFAULT '',
		channel TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil { log.Fatal(err) }

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS purchase_sessions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		telegram_id INTEGER NOT NULL,
		product_slug TEXT NOT NULL,
		category_id INTEGER NOT NULL DEFAULT 0,
		quantity INTEGER NOT NULL DEFAULT 1,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		log.Fatal(err)
	}

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS purchase_quantity_input (
		telegram_id INTEGER PRIMARY KEY,
		session_id INTEGER NOT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil { log.Fatal(err) }

	for _, migration := range []string{
		"ALTER TABLE purchase_sessions ADD COLUMN sku_id INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE purchase_sessions ADD COLUMN order_no TEXT NOT NULL DEFAULT ''",
		"ALTER TABLE purchase_sessions ADD COLUMN payment_id INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE purchase_sessions ADD COLUMN order_created INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE purchase_sessions ADD COLUMN manual_form_json TEXT NOT NULL DEFAULT '{}'",
		"ALTER TABLE purchase_sessions ADD COLUMN manual_form_index INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE purchase_sessions ADD COLUMN manual_form_active INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE purchase_sessions ADD COLUMN payment_expires_at TEXT NOT NULL DEFAULT ''",
		"ALTER TABLE purchase_sessions ADD COLUMN payment_chat_id INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE purchase_sessions ADD COLUMN payment_reminder_stage INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE purchase_sessions ADD COLUMN payment_last_status TEXT NOT NULL DEFAULT ''",
		"ALTER TABLE purchase_sessions ADD COLUMN payment_next_check_at INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE purchase_sessions ADD COLUMN manual_delivery INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE purchase_sessions ADD COLUMN delivery_notified INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE purchase_sessions ADD COLUMN payment_message_id INTEGER NOT NULL DEFAULT 0",
	} {
		if _, err := db.Exec(migration); err != nil && !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			log.Printf("purchase session migration: %v", err)
		}
	}

	// Recover manual-delivery tracking for sessions created before these columns existed.
	if _, err := db.Exec("UPDATE purchase_sessions SET manual_delivery=1 WHERE manual_form_json NOT IN ('', '{}')"); err != nil { log.Printf("manual delivery migration backfill: %v", err) }

	var mall *MallClient
	if baseURL := strings.TrimSpace(os.Getenv("MALL_BASE_URL")); baseURL != "" {
		mall, err = NewMallClient(baseURL)
		if err != nil {
			log.Fatalf("configure Dujiao-Next API: %v", err)
		}
	}
	channel := NewChannelClient()
	bot := &Bot{token: token, db: db, http: &http.Client{Timeout: 40 * time.Second}, mall: mall, channel: channel}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var botInfo User
	if err := bot.api(ctx, "getMe", map[string]any{}, &botInfo); err != nil {
		log.Printf("Telegram getMe failed: %v", err)
	} else if botInfo.Username != "" {
		bot.username = botInfo.Username
	}
	if bot.username == "" {
		log.Println("Telegram bot username unavailable; referral links will use storefront URLs")
	} else {
		log.Printf("Telegram bot username: @%s", bot.username)
	}
	log.Println("Dujiao-Next Telegram Bot starting (long polling)")
	go runMemoryMonitor(ctx)
	if channel != nil {
		log.Println("Dujiao-Next Channel client enabled")
		go channel.run(ctx)
	} else {
		log.Println("Dujiao-Next Channel client disabled: MALL_CHANNEL_KEY/SECRET or MALL_BASE_URL missing")
	}
	go bot.runPaymentReminders(ctx)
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


// runMemoryMonitor reports Go-managed memory so container RSS spikes can be
// distinguished from heap growth, goroutine growth, and non-Go memory.
func runMemoryMonitor(ctx context.Context) {
	logMemoryStats("startup")
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			logMemoryStats("periodic")
		}
	}
}

func logMemoryStats(label string) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	log.Printf("Go memory [%s]: heap_alloc=%dMiB heap_inuse=%dMiB heap_sys=%dMiB sys=%dMiB stack_inuse=%dMiB gc_cycles=%d goroutines=%d",
		label, m.HeapAlloc>>20, m.HeapInuse>>20, m.HeapSys>>20,
		m.Sys>>20, m.StackInuse>>20, m.NumGC, runtime.NumGoroutine())
}

type paymentReminderCandidate struct {
	sessionID int64
	userID int64
	chatID int64
	orderNo string
	paymentID uint
	expiresAt string
	stage int
	lastStatus string
	manualDelivery int
	deliveryNotified int
}

const (
	paymentWorkerInterval = 15 * time.Second
	paymentCheckInterval = time.Minute
	paymentCheckBatchSize = 20
)

func parsePaymentExpiry(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" { return time.Time{}, false }
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z07:00"} {
		if parsed, err := time.Parse(layout, value); err == nil { return parsed, true }
	}
	return time.Time{}, false
}

// runPaymentReminders stores reminder progress in SQLite so restarts do not
// reset reminders. Only orders still pending in the mall are notified.
func (b *Bot) runPaymentReminders(ctx context.Context) {
	ticker := time.NewTicker(paymentWorkerInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.processPaymentReminders(ctx)
		}
	}
}

func (b *Bot) processPaymentReminders(ctx context.Context) {
	if b.mall == nil { return }
	now := time.Now()
	rows, err := b.db.Query(`SELECT id,telegram_id,payment_chat_id,order_no,payment_id,payment_expires_at,payment_reminder_stage,payment_last_status,manual_delivery,delivery_notified
		FROM purchase_sessions
		WHERE order_no<>'' AND payment_chat_id<>0 AND payment_last_status<>'canceled'
		AND (payment_last_status NOT IN ('completed','canceled') OR (manual_delivery=1 AND delivery_notified=0))
		AND (payment_next_check_at=0 OR payment_next_check_at<=?)
		ORDER BY payment_next_check_at ASC,id ASC LIMIT ?`, now.Unix(), paymentCheckBatchSize)
	if err != nil { log.Printf("load payment reminders: %v", err); return }
	candidates := []paymentReminderCandidate{}
	for rows.Next() {
		var item paymentReminderCandidate
		if err := rows.Scan(&item.sessionID,&item.userID,&item.chatID,&item.orderNo,&item.paymentID,&item.expiresAt,&item.stage,&item.lastStatus,&item.manualDelivery,&item.deliveryNotified); err != nil {
			log.Printf("scan payment reminder: %v", err)
			continue
		}
		candidates = append(candidates,item)
	}
	rows.Close()

	for _, item := range candidates {
		// Persist the next check before network calls so slow or failing API requests
		// cannot cause the same order to monopolize every worker tick.
		if _, err := b.db.Exec("UPDATE purchase_sessions SET payment_next_check_at=? WHERE id=?", time.Now().Add(paymentCheckInterval).Unix(), item.sessionID); err != nil {
			log.Printf("schedule next order check for %s: %v", item.orderNo, err)
		}
		expires, expiryOK := parsePaymentExpiry(item.expiresAt)
		token := b.getMallToken(item.userID)
		if token == "" { continue }
		if item.paymentID > 0 && expiryOK && item.stage < 2 && !now.Before(expires.Add(-10*time.Minute)) {
			if err := b.mall.CaptureOrderPayment(ctx,token,item.paymentID); err != nil {
				log.Printf("capture payment before reminder for %s: %v",item.orderNo,err)
			}
		}
		order, err := b.mall.OrderDetail(ctx,token,item.orderNo)
		if err != nil { log.Printf("check order before reminder %s: %v",item.orderNo,err); continue }
		lang := b.getLanguage(item.userID)
		if order.Status != "pending_payment" {
			var paymentMessageID int
			_ = b.db.QueryRow("SELECT payment_message_id FROM purchase_sessions WHERE id=?",item.sessionID).Scan(&paymentMessageID)
			b.deleteMessage(ctx,item.chatID,paymentMessageID)
			_,_ = b.db.Exec("UPDATE purchase_sessions SET payment_message_id=0,payment_reminder_stage=2 WHERE id=?",item.sessionID)
			if item.lastStatus != order.Status {
				message := fmt.Sprintf("%s\n\n%s: %s\n%s: %s\n%s: %s %s",localized(lang,"order_status_updated"),localized(lang,"order_number"),order.OrderNo,localized(lang,"order_status"),order.Status,localized(lang,"total_amount"),order.TotalAmount,order.Currency)
				markup := ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{{{Text:localized(lang,"order_details"),CallbackData:fmt.Sprintf("purchase:check:%d",item.sessionID)}}}}
				if err := b.send(ctx,item.chatID,message,markup); err != nil { log.Printf("send order status notification for %s: %v",item.orderNo,err); continue }
				_,_ = b.db.Exec("UPDATE purchase_sessions SET payment_last_status=? WHERE id=?",order.Status,item.sessionID)
			}
			// Manual orders may become completed before the administrator attaches
			// fulfillment data. Keep polling until the result is actually delivered.
			if item.deliveryNotified == 0 {
				sections := collectOrderDeliveries(order, lang)
				if item.manualDelivery == 1 && !manualDeliveryResultReady(order) { sections = nil }
				if len(sections) > 0 {
					markup := ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{{{Text:localized(lang,"order_details"),CallbackData:fmt.Sprintf("purchase:check:%d",item.sessionID)}}}}
					if err := b.sendDeliveryResult(ctx,item.chatID,lang,order.OrderNo,sections,markup); err != nil { log.Printf("send fulfillment result for %s: %v",item.orderNo,err); continue }
					_,_ = b.db.Exec("UPDATE purchase_sessions SET delivery_notified=1 WHERE id=?",item.sessionID)
				}
			}
			continue
		}
		if !expiryOK || now.Before(expires.Add(-10*time.Minute)) || item.stage >= 2 { continue }
		message := localized(lang,"payment_reminder")
		nextStage := 1
		if !now.Before(expires) {
			message = localized(lang,"payment_deadline_passed")
			nextStage = 2
		} else if item.stage >= 1 {
			continue
		}
		markup := ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{
			{{Text:localized(lang,"check_payment"),CallbackData:fmt.Sprintf("purchase:check:%d",item.sessionID)}},
		}}
		if err := b.send(ctx,item.chatID,message,markup); err != nil {
			log.Printf("send payment reminder for %s: %v",item.orderNo,err)
			continue
		}
		_,_ = b.db.Exec("UPDATE purchase_sessions SET payment_reminder_stage=? WHERE id=?",nextStage,item.sessionID)
	}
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

func (b *Bot) hasInviteTicket(id int64) bool {
	var ticket string
	return b.db.QueryRow("SELECT invite_ticket FROM users WHERE telegram_id=?",id).Scan(&ticket)==nil && strings.TrimSpace(ticket)!=""
}
func (b *Bot) completeInviteRegistration(ctx context.Context, chatID,userID int64,lang,code string) {
	var ticket string
	if err:=b.db.QueryRow("SELECT invite_ticket FROM users WHERE telegram_id=?",userID).Scan(&ticket);err!=nil||strings.TrimSpace(ticket)=="" { b.sendText(ctx,chatID,localized(lang,"invite_expired"));return }
	result,err:=b.mall.CompleteInviteRegistration(ctx,ticket,strings.TrimSpace(code))
	if err!=nil { log.Printf("complete invite registration: %v",err); b.sendText(ctx,chatID,localized(lang,"invite_invalid"));return }
	if result.Token=="" { b.sendText(ctx,chatID,localized(lang,"api_error"));return }
	if err:=b.saveMallToken(userID,result.Token);err!=nil { b.sendText(ctx,chatID,localized(lang,"api_error"));return }
	_,_=b.db.Exec("UPDATE users SET invite_ticket='',pending_invite_code='' WHERE telegram_id=?",userID)
	b.sendHome(ctx,chatID,lang,User{ID:userID})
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
		var existingTicket string
		_ = b.db.QueryRow("SELECT invite_ticket FROM users WHERE telegram_id=?",user.ID).Scan(&existingTicket)
		if strings.TrimSpace(existingTicket)!="" { return MallUserProfile{},0,false }
		login, err := b.mall.TelegramLogin(ctx, b.token, user)
		if err != nil { log.Printf("Dujiao-Next Telegram login: %v", err); return MallUserProfile{}, 0, false }
		if login.InviteRequired {
			_,_=b.db.Exec("UPDATE users SET invite_ticket=? WHERE telegram_id=?",login.InviteTicket,user.ID)
			var inviteCode string
			_ = b.db.QueryRow("SELECT pending_invite_code FROM users WHERE telegram_id=?",user.ID).Scan(&inviteCode)
			if strings.TrimSpace(inviteCode)!="" {
				completed, completeErr := b.mall.CompleteInviteRegistration(ctx,login.InviteTicket,inviteCode)
				if completeErr != nil { log.Printf("complete Telegram invite registration: %v",completeErr); return MallUserProfile{},0,false }
				login=completed
				_,_=b.db.Exec("UPDATE users SET pending_invite_code='',invite_ticket='' WHERE telegram_id=?",user.ID)
			} else { return MallUserProfile{},0,false }
		}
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
		if len(parts) > 1 && strings.HasPrefix(parts[1], "aff_") {
			code := strings.TrimSpace(strings.TrimPrefix(parts[1], "aff_"))
			if len(code) >= 4 && len(code) <= 32 { _, _ = b.db.Exec("UPDATE users SET affiliate_code=? WHERE telegram_id=?", code, msg.From.ID) }
		}
		if len(parts) > 1 && strings.HasPrefix(parts[1], "inv_") {
			code := strings.TrimSpace(strings.TrimPrefix(parts[1], "inv_"))
			if len(code) >= 4 && len(code) <= 32 { _, _ = b.db.Exec("UPDATE users SET pending_invite_code=? WHERE telegram_id=?", code, msg.From.ID) }
		}
		if lang := b.getLanguage(msg.From.ID); lang == "" {
			b.sendLanguagePicker(ctx, msg.Chat.ID, b.getLanguage(msg.From.ID))
		} else {
			b.sendHome(ctx, msg.Chat.ID, lang, msg.From)
		}
	case "/language":
		b.sendLanguagePicker(ctx, msg.Chat.ID, b.getLanguage(msg.From.ID))
	case "/help":
		lang := b.getLanguage(msg.From.ID)
		if lang == "" {
			b.sendLanguagePicker(ctx, msg.Chat.ID, lang)
			return
		}
		b.sendHelpCenter(ctx, msg.Chat.ID, lang)
	case "/cancel":
		b.cancelManualForm(msg.From.ID)
		_, _ = b.db.Exec("UPDATE users SET invite_ticket='',pending_invite_code='' WHERE telegram_id=?",msg.From.ID)
		b.sendText(ctx, msg.Chat.ID, localized(b.getLanguage(msg.From.ID), "manual_form_cancelled"))
	default:
		if text := strings.TrimSpace(msg.Text); text != "" && !strings.HasPrefix(text, "/") && b.hasInviteTicket(msg.From.ID) {
			b.completeInviteRegistration(ctx,msg.Chat.ID,msg.From.ID,b.getLanguage(msg.From.ID),text)
			return
		}
		if text := strings.TrimSpace(msg.Text); text != "" && !strings.HasPrefix(text, "/") {
			var sessionID int64
			err := b.db.QueryRow("SELECT session_id FROM purchase_quantity_input WHERE telegram_id=?", msg.From.ID).Scan(&sessionID)
			if err == nil {
				_, _ = b.db.Exec("DELETE FROM purchase_quantity_input WHERE telegram_id=?", msg.From.ID)
				lang := b.getLanguage(msg.From.ID)
				qty, parseErr := strconv.Atoi(text)
				session, sessionErr := b.getPurchaseSession(msg.From.ID, sessionID)
				if parseErr != nil || qty < 1 || sessionErr != nil {
					b.sendText(ctx, msg.Chat.ID, "数量格式不正确，请输入正整数。")
					return
				}
				product, productErr := b.mall.Product(ctx, session.ProductSlug, b.getMallToken(msg.From.ID))
				if productErr != nil { b.sendText(ctx, msg.Chat.ID, localized(lang, "api_error")); return }
				minQty, maxQty := product.MinPurchaseQuantity, product.MaxPurchaseQuantity
				if minQty < 1 { minQty = 1 }; if maxQty < 1 { maxQty = 999999 }
				stock:=productAvailableStock(product,nil)
				if len(product.SKUs)>0 { if sku,ok:=selectedSKU(product,session.SKUID);ok { stock=productAvailableStock(product,&sku) } }
				if stock==0 || (stock>0 && stock<minQty) || (stock>0 && maxQty>stock) { if stock>0 { maxQty=stock } }
				if qty < minQty || qty > maxQty || stock==0 || (stock>0 && qty>stock) {
					b.sendText(ctx, msg.Chat.ID, fmt.Sprintf("购买数量需在 %d 至 %d 之间，请重新输入。", minQty, maxQty))
					return
				}
				_, _ = b.db.Exec("UPDATE purchase_sessions SET quantity=? WHERE id=? AND telegram_id=?", qty, sessionID, msg.From.ID)
				b.showPurchaseQuantity(ctx, msg.Chat.ID, lang, msg.From.ID, sessionID)
				return
			}
		}
		if text := strings.TrimSpace(msg.Text); text != "" && !strings.HasPrefix(text, "/") && b.hasAffiliateWithdrawSession(msg.From.ID) {
			b.receiveAffiliateWithdrawInput(ctx, msg.Chat.ID, msg.From.ID, b.getLanguage(msg.From.ID), text)
			return
		}
		if strings.TrimSpace(msg.Text) != "" && !strings.HasPrefix(strings.TrimSpace(msg.Text), "/") && b.hasActiveManualForm(msg.From.ID) {
			lang := b.getLanguage(msg.From.ID)
			b.receiveManualFormAnswer(ctx, msg.Chat.ID, msg.From.ID, lang, strings.TrimSpace(msg.Text))
			return
		}
		if strings.TrimSpace(msg.Text) != "" && !strings.HasPrefix(strings.TrimSpace(msg.Text), "/") && b.hasRechargeSession(msg.From.ID) {
			lang := b.getLanguage(msg.From.ID)
			b.setRechargeAmount(msg.From.ID, strings.TrimSpace(msg.Text))
			b.showRechargeChannels(ctx, msg.Chat.ID, msg.From.ID, lang)
			return
		}
		if strings.TrimSpace(msg.Text) != "" && !strings.HasPrefix(strings.TrimSpace(msg.Text), "/") && b.hasGiftCardSession(msg.From.ID) {
			lang := b.getLanguage(msg.From.ID)
			b.clearGiftCardSession(msg.From.ID)
			b.redeemGiftCard(ctx, msg.Chat.ID, msg.From.ID, lang, strings.TrimSpace(msg.Text))
			return
		}
		if strings.TrimSpace(msg.Text) != "" {
			lang := b.getLanguage(msg.From.ID)
			if lang == "" {
				b.sendLanguagePicker(ctx, msg.Chat.ID, lang)
			} else {
				b.sendText(ctx, msg.Chat.ID, localized(lang, "unknown"))
			}
		}
	}
}

func (b *Bot) sendLanguagePicker(ctx context.Context, chatID int64, lang string) {
	text := "🌐 请选择您的语言 / Please select your language:"
	markup := ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{
		{
			{Text: "🇨🇳简体中文", CallbackData: "lang:zh-CN"},
			{Text: "🇭🇰繁體中文", CallbackData: "lang:zh-TW"},
			{Text: "🇺🇸English", CallbackData: "lang:en-US"},
		},
		{{Text: buttonText(lang, "back_home"), CallbackData: "help:home"}},
	}}
	if err := b.send(ctx, chatID, text, markup); err != nil {
		log.Printf("send language picker: %v", err)
	}
}

type callbackMessageIDKey struct{}

func callbackMessageID(ctx context.Context) int {
	id, _ := ctx.Value(callbackMessageIDKey{}).(int)
	return id
}

func (b *Bot) handleCallback(ctx context.Context, q *CallbackQuery) {
	if q == nil {
		return
	}
	chatID := q.From.ID
	if q.Message != nil {
		chatID = q.Message.Chat.ID
		ctx = context.WithValue(ctx, callbackMessageIDKey{}, q.Message.MessageID)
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
		b.sendLanguagePicker(ctx, chatID, lang)
	case q.Data == "menu:home":
		b.answerCallback(ctx, q.ID, "")
		b.sendHome(ctx, chatID, lang, q.From)
	case q.Data == "menu:help":
		b.answerCallback(ctx, q.ID, "")
		b.sendHelpCenter(ctx, chatID, lang)
	case strings.HasPrefix(q.Data, "help:item:"):
		b.answerCallback(ctx, q.ID, "")
		b.sendHelpItem(ctx, chatID, lang, strings.TrimPrefix(q.Data, "help:item:"))
	case q.Data == "help:home":
		b.answerCallback(ctx, q.ID, "")
		b.sendHome(ctx, chatID, lang, q.From)
	case q.Data == "menu:affiliate":
		b.answerCallback(ctx, q.ID, "")
		b.sendAffiliate(ctx, chatID, lang, q.From.ID)
	case q.Data == "affiliate:open":
		b.answerCallback(ctx, q.ID, "")
		if b.mall == nil { b.sendText(ctx, chatID, localized(lang, "mall_not_configured")); return }
		site, configErr := b.mall.SiteConfig(ctx)
		if configErr != nil { log.Printf("check affiliate availability: %v", configErr); b.sendText(ctx, chatID, localized(lang, "api_error")); return }
		if !site.Affiliate.Enabled {
			payload := map[string]any{"chat_id": chatID, "text": "无权限访问"}
			if err := b.api(ctx, "sendMessage", payload, nil); err != nil { log.Printf("send affiliate disabled notice: %v", err) }
			return
		}
		token := b.getMallToken(q.From.ID)
		if token == "" { b.sendText(ctx, chatID, localized(lang, "orders_login_required")); return }
		if err := b.mall.OpenAffiliate(ctx, token); err != nil { log.Printf("open affiliate: %v", err); b.sendText(ctx, chatID, localized(lang, "affiliate_open_failed")); return }
		b.sendAffiliate(ctx, chatID, lang, q.From.ID)
	case q.Data == "affiliate:commissions":
		b.answerCallback(ctx, q.ID, "")
		b.sendAffiliateRecords(ctx, chatID, lang, q.From.ID, "commissions")
	case q.Data == "affiliate:withdraws":
		b.answerCallback(ctx, q.ID, "")
		b.sendAffiliateRecords(ctx, chatID, lang, q.From.ID, "withdraws")
	case q.Data == "affiliate:share":
		b.answerCallback(ctx, q.ID, "")
		b.shareAffiliateLink(ctx, chatID, lang, q.From.ID)
	case q.Data == "affiliate:withdraw":
		b.answerCallback(ctx, q.ID, "")
		b.beginAffiliateWithdraw(ctx, chatID, q.From.ID, lang)
	case strings.HasPrefix(q.Data, "affiliate:withdraw-channel:"):
		b.answerCallback(ctx, q.ID, "")
		channel := strings.TrimPrefix(q.Data, "affiliate:withdraw-channel:")
		b.setAffiliateWithdrawChannel(ctx, chatID, q.From.ID, lang, channel)
	case q.Data == "affiliate:cancel-withdraw":
		b.answerCallback(ctx, q.ID, "")
		b.clearAffiliateWithdrawSession(q.From.ID)
		b.sendAffiliate(ctx, chatID, lang, q.From.ID)
	case q.Data == "menu:recharge":
		b.answerCallback(ctx, q.ID, "")
		b.beginWalletRecharge(ctx, chatID, q.From.ID, lang)
	case q.Data == "wallet:transactions":
		b.answerCallback(ctx, q.ID, "")
		b.sendWalletTransactions(ctx, chatID, q.From.ID, lang, 1)
	case strings.HasPrefix(q.Data, "wallet:transactions:"):
		b.answerCallback(ctx, q.ID, "")
		page, err := strconv.Atoi(strings.TrimPrefix(q.Data, "wallet:transactions:"))
		if err == nil && page > 0 { b.sendWalletTransactions(ctx, chatID, q.From.ID, lang, page) }
	case strings.HasPrefix(q.Data, "recharge:amount:"):
		b.answerCallback(ctx, q.ID, "")
		amount := strings.TrimPrefix(q.Data, "recharge:amount:")
		if _, err := strconv.ParseFloat(amount, 64); err == nil { b.setRechargeAmount(q.From.ID, amount); b.showRechargeChannels(ctx, chatID, q.From.ID, lang) }
	case q.Data == "recharge:custom":
		b.answerCallback(ctx, q.ID, "")
		if !b.hasRechargeSession(q.From.ID) { _, _ = b.db.Exec("INSERT INTO recharge_sessions (telegram_id, amount) VALUES (?, '') ON CONFLICT(telegram_id) DO UPDATE SET amount=''", q.From.ID) } else { b.setRechargeAmount(q.From.ID, "") }
		_ = b.send(ctx, chatID, "请输入充值金额（例如 50.00）：", ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{{{Text: buttonText(lang, "back_wallet"), CallbackData:"recharge:cancel"}}}})
	case q.Data == "recharge:wallet":
		b.answerCallback(ctx, q.ID, "")
		b.clearRechargeSession(q.From.ID)
		b.sendWallet(ctx, chatID, lang, q.From)
	case q.Data == "recharge:cancel":
		b.answerCallback(ctx, q.ID, "")
		b.clearRechargeSession(q.From.ID)
		b.sendWallet(ctx, chatID, lang, q.From)
	case strings.HasPrefix(q.Data, "recharge:channel:"):
		b.answerCallback(ctx, q.ID, "")
		channelID, err := strconv.ParseUint(strings.TrimPrefix(q.Data, "recharge:channel:"), 10, 32)
		if err == nil { b.createWalletRecharge(ctx, chatID, q.From.ID, lang, uint(channelID)) }
	case strings.HasPrefix(q.Data, "recharge:capture:"):
		b.answerCallback(ctx, q.ID, "")
		paymentID, err := strconv.ParseUint(strings.TrimPrefix(q.Data, "recharge:capture:"), 10, 32)
		if err == nil { b.captureWalletRecharge(ctx, chatID, q.From.ID, lang, uint(paymentID)) }
	case q.Data == "menu:giftcard":
		b.answerCallback(ctx, q.ID, "")
		b.beginGiftCardRedemption(ctx, chatID, q.From.ID, lang)
	case q.Data == "giftcard:cancel":
		b.answerCallback(ctx, q.ID, "")
		b.clearGiftCardSession(q.From.ID)
		b.sendHome(ctx, chatID, lang, q.From)
	case q.Data == "menu:wallet":
		b.answerCallback(ctx, q.ID, "")
		b.sendWallet(ctx, chatID, lang, q.From)
	case q.Data == "menu:orders":
		b.answerCallback(ctx, q.ID, "")
		b.sendOrders(ctx, chatID, lang, q.From.ID, "", 1)
	case strings.HasPrefix(q.Data, "orders:view:"):
		b.answerCallback(ctx, q.ID, "")
		orderNo := strings.TrimPrefix(q.Data, "orders:view:")
		if orderNo != "" { b.sendOrderDetail(ctx, chatID, lang, q.From.ID, orderNo) }
	case strings.HasPrefix(q.Data, "orders:refresh:"):
		b.answerCallback(ctx, q.ID, "正在查询最新订单状态")
		orderNo := strings.TrimPrefix(q.Data, "orders:refresh:")
		if orderNo != "" { b.sendOrderDetail(ctx, chatID, lang, q.From.ID, orderNo) }
	case strings.HasPrefix(q.Data, "orders:filter:"):
		b.answerCallback(ctx, q.ID, "")
		parts := strings.Split(q.Data, ":")
		if len(parts) == 4 {
			status := parts[2]
			if status == "all" { status = "" }
			page, err := strconv.Atoi(parts[3])
			if err == nil && page > 0 { b.sendOrders(ctx, chatID, lang, q.From.ID, status, page) }
		}
	case strings.HasPrefix(q.Data, "orders:page:"):
		b.answerCallback(ctx, q.ID, "")
		parts := strings.Split(q.Data, ":")
		if len(parts) == 4 {
			status := parts[2]
			if status == "all" { status = "" }
			page, err := strconv.Atoi(parts[3])
			if err == nil && page > 0 { b.sendOrders(ctx, chatID, lang, q.From.ID, status, page) }
		}
	case q.Data == "menu:products" || q.Data == "products:categories":
		b.answerCallback(ctx, q.ID, "")
		b.sendCategories(ctx, chatID, lang)
	case strings.HasPrefix(q.Data, "products:category:"):
		b.answerCallback(ctx, q.ID, "")
		id, err := strconv.ParseInt(strings.TrimPrefix(q.Data, "products:category:"), 10, 64)
		if err != nil { b.sendText(ctx, chatID, localized(lang, "unknown")); return }
		b.sendProductList(ctx, chatID, lang, q.From.ID, id, 1, 0)
	case q.Data == "products:pageinfo":
		b.answerCallback(ctx, q.ID, "")
	case strings.HasPrefix(q.Data, "products:page:"):
		b.answerCallback(ctx, q.ID, "")
		parts := strings.Split(q.Data, ":")
		if len(parts) != 4 { return }
		categoryID, e1 := strconv.ParseInt(parts[2], 10, 64)
		page, e2 := strconv.Atoi(parts[3])
		if e1 != nil || e2 != nil || page < 1 { return }
		messageID := 0
		if q.Message != nil { messageID = q.Message.MessageID }
		b.sendProductList(ctx, chatID, lang, q.From.ID, categoryID, page, messageID)
	case strings.HasPrefix(q.Data, "products:item:"):
		b.answerCallback(ctx, q.ID, "")
		slug := strings.TrimPrefix(q.Data, "products:item:")
		b.sendProductDetail(ctx, chatID, lang, q.From.ID, slug)
	case q.Data == "products:back":
		b.answerCallback(ctx, q.ID, "")
		b.sendCategories(ctx, chatID, lang)
	case strings.HasPrefix(q.Data, "buy:"):
		b.answerCallback(ctx, q.ID, "")
		sessionID, err := strconv.ParseInt(strings.TrimPrefix(q.Data, "buy:"), 10, 64)
		if err == nil { b.showPurchaseQuantity(ctx, chatID, lang, q.From.ID, sessionID) }
	case q.Data == "purchase:noop":
		b.answerCallback(ctx, q.ID, "")
	case strings.HasPrefix(q.Data, "purchase:choose:"):
		b.answerCallback(ctx, q.ID, "")
		sid, err := strconv.ParseInt(strings.TrimPrefix(q.Data, "purchase:choose:"), 10, 64)
		if err == nil { if session, e := b.getPurchaseSession(q.From.ID, sid); e == nil { if product, e := b.mall.Product(ctx, session.ProductSlug); e == nil { b.sendSKUChoices(ctx, chatID, lang, q.From.ID, sid, product) } } }
	case strings.HasPrefix(q.Data, "purchase:sku:"):
		b.answerCallback(ctx, q.ID, "")
		parts := strings.Split(q.Data, ":")
		if len(parts) == 4 { sid, e1 := strconv.ParseInt(parts[2], 10, 64); sku, e2 := strconv.ParseUint(parts[3], 10, 32); if e1 == nil && e2 == nil { b.selectPurchaseSKU(ctx, chatID, lang, q.From.ID, sid, uint(sku)) } }
	case strings.HasPrefix(q.Data, "purchase:channel:"):
		b.answerCallback(ctx, q.ID, "")
		parts := strings.Split(q.Data, ":")
		if len(parts) == 4 { sid, e1 := strconv.ParseInt(parts[2], 10, 64); channel, e2 := strconv.ParseUint(parts[3], 10, 32); if e1 == nil && e2 == nil { b.createProductOrder(ctx, chatID, lang, q.From.ID, sid, uint(channel)) } }
	case strings.HasPrefix(q.Data, "purchase:wallet:"):
		b.answerCallback(ctx, q.ID, "")
		sid, err := strconv.ParseInt(strings.TrimPrefix(q.Data, "purchase:wallet:"), 10, 64)
		if err == nil { b.createProductOrder(ctx, chatID, lang, q.From.ID, sid, 0) }
	case strings.HasPrefix(q.Data, "purchase:check:"):
		b.answerCallback(ctx, q.ID, "")
		sid, err := strconv.ParseInt(strings.TrimPrefix(q.Data, "purchase:check:"), 10, 64)
		if err == nil { b.checkProductOrder(ctx, chatID, lang, q.From.ID, sid) }
	case strings.HasPrefix(q.Data, "purchase:cancel:"):
		b.answerCallback(ctx, q.ID, "")
		sid, err := strconv.ParseInt(strings.TrimPrefix(q.Data, "purchase:cancel:"), 10, 64)
		if err == nil { b.cancelProductOrder(ctx,chatID,lang,q.From.ID,sid) }
	case strings.HasPrefix(q.Data, "purchase:retry:"):
		b.answerCallback(ctx, q.ID, "")
		sid, err := strconv.ParseInt(strings.TrimPrefix(q.Data, "purchase:retry:"), 10, 64)
		if err == nil { b.showOrderRetryChannels(ctx, chatID, lang, q.From.ID, sid) }
	case strings.HasPrefix(q.Data, "purchase:retrychannel:"):
		b.answerCallback(ctx, q.ID, "")
		parts := strings.Split(q.Data, ":")
		if len(parts) == 4 {
			sid, e1 := strconv.ParseInt(parts[2], 10, 64)
			channel, e2 := strconv.ParseUint(parts[3], 10, 32)
			if e1 == nil && e2 == nil { b.retryProductPayment(ctx, chatID, lang, q.From.ID, sid, uint(channel)) }
		}
	case strings.HasPrefix(q.Data, "manual:select:") || strings.HasPrefix(q.Data, "manual:toggle:") || strings.HasPrefix(q.Data, "manual:submit:") || strings.HasPrefix(q.Data, "manual:back:") || strings.HasPrefix(q.Data, "manual:edit:"):
		b.answerCallback(ctx, q.ID, "")
		parts := strings.Split(q.Data, ":")
		if len(parts) >= 3 {
			sid, err := strconv.ParseInt(parts[2], 10, 64)
			if err == nil {
				switch parts[1] {
				case "submit": b.submitManualMultiChoice(ctx, chatID, lang, q.From.ID, sid)
				case "back": b.goBackManualForm(ctx, chatID, lang, q.From.ID, sid)
				case "edit": b.editManualForm(ctx, chatID, lang, q.From.ID, sid)
				default:
					if len(parts) == 4 {
						optionIndex, e := strconv.Atoi(parts[3])
						if e == nil && optionIndex >= 0 { b.handleManualOption(ctx, chatID, lang, q.From.ID, sid, optionIndex, parts[1] == "toggle") }
					}
				}
			}
		}
	case strings.HasPrefix(q.Data, "purchase:"):
		b.answerCallback(ctx, q.ID, "")
		parts := strings.Split(q.Data, ":")
		if len(parts) != 3 { return }
		sessionID, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil { return }
		switch parts[1] {
		case "inputqty":
			_, _ = b.db.Exec("INSERT INTO purchase_quantity_input(telegram_id,session_id) VALUES(?,?) ON CONFLICT(telegram_id) DO UPDATE SET session_id=excluded.session_id,created_at=CURRENT_TIMESTAMP", q.From.ID, sessionID)
			b.sendText(ctx, chatID, "✏️ 请输入购买数量：")
		case "inc": b.changePurchaseQuantity(ctx, chatID, lang, q.From.ID, sessionID, 1)
		case "dec": b.changePurchaseQuantity(ctx, chatID, lang, q.From.ID, sessionID, -1)
		case "confirm": b.confirmPurchasePreview(ctx, chatID, lang, q.From.ID, sessionID)
		}
	default:
		b.answerCallback(ctx, q.ID, "")
		b.sendText(ctx, chatID, localized(lang, "coming_soon"))
	}
}

func (b *Bot) affiliateURL(d MallAffiliateDashboard) string {
	path := strings.TrimSpace(d.PromotionPath)
	if path == "" && d.AffiliateCode != "" { path = "/?aff=" + url.QueryEscape(d.AffiliateCode) }
	if path == "" { return "" }
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") { return path }
	return strings.TrimRight(b.mall.baseURL, "/") + "/" + strings.TrimLeft(path, "/")
}

func (b *Bot) getAffiliateAttribution(userID int64) string {
	var code string
	_ = b.db.QueryRow("SELECT affiliate_code FROM users WHERE telegram_id=?", userID).Scan(&code)
	return strings.TrimSpace(code)
}

func pageText(lang, key string) string {
	dict := map[string]map[string]string{
		"zh-CN": {
			"orders_title":"📦 我的订单","orders_empty":"暂无订单记录","orders_all":"全部","orders_pending":"代支付","orders_completed":"已完成",
			"wallet_title":"💰 我的钱包","wallet_balance":"余额","wallet_recharge":"💳充值","wallet_transactions":"📝查看交易记录",
			"affiliate_title":"📣 推广返利","affiliate_not_open":"你还没有开通推广返利，开通后可获得专属邀请链接和订单返利。\n开通后，你的朋友通过你的 Bot 邀请链接下单，订单会自动归因到你。",
			"affiliate_open":"🚀立即开通","affiliate_id":"联盟ID","affiliate_link":"邀请链接","affiliate_clicks":"👆 点击数","affiliate_orders":"📦 有效订单","affiliate_conversion":"📈 转化率","affiliate_pending":"⏳ 待确认佣金","affiliate_available":"💰 可提现佣金","affiliate_withdrawn":"✅ 已提现佣金","affiliate_min":"提现门槛","affiliate_channels":"可用渠道","affiliate_share_tip":"把上面的链接转发给好友，对方通过这个 Bot 下单后，你会获得对应订单返利。",
			"affiliate_commissions":"🧾佣金记录","affiliate_withdraws":"🏦提现记录","affiliate_share":"📨分享邀请链接","affiliate_withdraw":"💸申请提现",
			"back_home":"≪返回主菜单","switch_language":"🌐切换语言",
		},
		"zh-TW": {
			"orders_title":"📦 我的訂單","orders_empty":"暫無訂單記錄","orders_all":"全部","orders_pending":"待付款","orders_completed":"已完成",
			"wallet_title":"💰 我的錢包","wallet_balance":"餘額","wallet_recharge":"💳儲值","wallet_transactions":"📝查看交易紀錄",
			"affiliate_title":"📣 推廣返利","affiliate_not_open":"你尚未開通推廣返利，開通後即可獲得專屬邀請連結及訂單返利。\n朋友透過你的 Bot 邀請連結下單後，訂單會自動歸因於你。",
			"affiliate_open":"🚀立即開通","affiliate_id":"聯盟 ID","affiliate_link":"邀請連結","affiliate_clicks":"👆 點擊數","affiliate_orders":"📦 有效訂單","affiliate_conversion":"📈 轉換率","affiliate_pending":"⏳ 待確認佣金","affiliate_available":"💰 可提現佣金","affiliate_withdrawn":"✅ 已提現佣金","affiliate_min":"提現門檻","affiliate_channels":"可用渠道","affiliate_share_tip":"將上方連結分享給好友，對方透過此 Bot 下單後，你即可獲得相應訂單返利。",
			"affiliate_commissions":"🧾佣金紀錄","affiliate_withdraws":"🏦提現紀錄","affiliate_share":"📨分享邀請連結","affiliate_withdraw":"💸申請提現",
			"back_home":"≪返回主選單","switch_language":"🌐切換語言",
		},
		"en-US": {
			"orders_title":"📦 My orders","orders_empty":"No orders yet","orders_all":"All","orders_pending":"Pending payment","orders_completed":"Completed",
			"wallet_title":"💰 My wallet","wallet_balance":"Balance","wallet_recharge":"💳Recharge","wallet_transactions":"📝Transaction history",
			"affiliate_title":"📣 Affiliate rewards","affiliate_not_open":"You have not enabled affiliate rewards yet. Enable it to get your personal referral link and earn order commissions.\nWhen friends place orders through your Bot referral link, their orders will be attributed to you.",
			"affiliate_open":"🚀Enable now","affiliate_id":"Affiliate ID","affiliate_link":"Referral link","affiliate_clicks":"👆 Clicks","affiliate_orders":"📦 Valid orders","affiliate_conversion":"📈 Conversion rate","affiliate_pending":"⏳ Pending commission","affiliate_available":"💰 Available commission","affiliate_withdrawn":"✅ Withdrawn commission","affiliate_min":"Minimum withdrawal","affiliate_channels":"Available channels","affiliate_share_tip":"Share the link above with friends. You will earn commissions when they place orders through this Bot.",
			"affiliate_commissions":"🧾Commission history","affiliate_withdraws":"🏦Withdrawal history","affiliate_share":"📨Share referral link","affiliate_withdraw":"💸Request withdrawal",
			"back_home":"≪Back to main menu","switch_language":"🌐Change language",
		},
	}
	if m, ok := dict[lang]; ok { if v, ok := m[key]; ok { return v } }
	if v, ok := dict["zh-CN"][key]; ok { return v }
	return key
}


// buttonText keeps navigation and action labels consistent with each user's selected language.
func buttonText(lang, key string) string {
	dict := map[string]map[string]string{
		"zh-CN": {"back_home": "≪返回主菜单", "back_wallet": "↩️返回钱包", "back_affiliate": "↩️返回返利中心", "withdraw_records": "🏦提现记录", "withdraw_apply": "💸申请提现", "cancel": "取消", "next_page": "下一页 ▶️", "previous_page": "◀️ 上一页", "back_categories": "≪ 返回分类", "back_products": "≪ 返回列表", "input_quantity": "✏️ 输入数量", "confirm_order": "✅ 确认下单", "cancel_order": "❌取消订单", "refresh_order": "🔄🔍查看订单状态", "custom_amount": "✏️自定义金额", "contact_support": "💬 联系客服", "back_help": "◀️返回帮助", "back_product": "↩️ 返回商品", "buy_now": "🛒 立即购买"},
		"zh-TW": {"back_home": "≪返回主選單", "back_wallet": "↩️返回錢包", "back_affiliate": "↩️返回推廣返利", "withdraw_records": "🏦提現紀錄", "withdraw_apply": "💸申請提現", "cancel": "取消", "next_page": "下一頁 ▶️", "previous_page": "◀️ 上一頁", "back_categories": "≪ 返回分類", "back_products": "≪ 返回列表", "input_quantity": "✏️ 輸入數量", "confirm_order": "✅ 確認下單", "cancel_order": "❌取消訂單", "refresh_order": "🔄🔍查看訂單狀態", "custom_amount": "✏️自訂金額", "contact_support": "💬 聯絡客服", "back_help": "◀️返回幫助", "back_product": "↩️ 返回商品", "buy_now": "🛒 立即購買"},
		"en-US": {"back_home": "≪ Back to main menu", "back_wallet": "↩️ Back to wallet", "back_affiliate": "↩️ Back to affiliate center", "withdraw_records": "🏦 Withdrawal history", "withdraw_apply": "💸 Request withdrawal", "cancel": "Cancel", "next_page": "Next ▶️", "previous_page": "◀️ Previous", "back_categories": "≪ Back to categories", "back_products": "≪ Back to products", "input_quantity": "✏️ Enter quantity", "confirm_order": "✅ Confirm order", "cancel_order": "❌ Cancel order", "refresh_order": "🔄🔍 Refresh order status", "custom_amount": "✏️ Custom amount", "contact_support": "💬 Contact support", "back_help": "◀️ Back to help", "back_product": "↩️ Back to product", "buy_now": "🛒 Buy now"},
	}
	if values, ok := dict[lang]; ok { if value, ok := values[key]; ok { return value } }
	if values, ok := dict["zh-CN"]; ok { if value, ok := values[key]; ok { return value } }
	return key
}

func (b *Bot) sendAffiliate(ctx context.Context, chatID int64, lang string, userID int64) {
	if b.mall == nil { b.sendText(ctx, chatID, localized(lang, "mall_not_configured")); return }
	token := b.getMallToken(userID)
	if token == "" { b.sendText(ctx, chatID, localized(lang, "orders_login_required")); return }
	d, err := b.mall.AffiliateDashboard(ctx, token)
	if err != nil { log.Printf("load affiliate dashboard: %v", err); b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	if !d.Opened {
		message := pageText(lang, "affiliate_title") + "\n\n" + pageText(lang, "affiliate_not_open")
		markup := ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{
			{{Text: pageText(lang, "affiliate_open"), CallbackData: "affiliate:open"}},
			{{Text: buttonText(lang, "back_home"), CallbackData: "menu:home"}},
		}}
		_ = b.send(ctx, chatID, message, markup)
		return
	}
	link := b.affiliateURL(d)
	if b.username != "" && d.AffiliateCode != "" { link = fmt.Sprintf("https://t.me/%s?start=aff_%s", b.username, d.AffiliateCode) }
	configLine := fmt.Sprintf("\n\n%s: -, %s: -", pageText(lang, "affiliate_min"), pageText(lang, "affiliate_channels"))
	if site, configErr := b.mall.SiteConfig(ctx); configErr == nil {
		channels := normalizeAffiliateChannels(site.Affiliate.WithdrawChannels)
		channelText := strings.Join(channels, " / ")
		if channelText == "" { channelText = "-" }
		minText := "-"
		if site.Affiliate.MinWithdrawAmount != nil && *site.Affiliate.MinWithdrawAmount > 0 { minText = fmt.Sprintf("%.2f", *site.Affiliate.MinWithdrawAmount) }
		configLine = fmt.Sprintf("\n\n%s: %s, %s: %s", pageText(lang, "affiliate_min"), minText, pageText(lang, "affiliate_channels"), channelText)
		log.Printf("affiliate public config loaded: min_withdraw_amount=%s withdraw_channels=%q", minText, channelText)
	} else {
		log.Printf("load public affiliate config: %v", configErr)
	}
	message := fmt.Sprintf("%s\n\n%s: %s\n\n%s: %s\n\n%s: %d\n%s: %d\n%s: %.2f%%\n%s: ¥%s\n%s: ¥%s\n%s: ¥%s%s\n\n%s",
		pageText(lang,"affiliate_title"), pageText(lang,"affiliate_id"), d.AffiliateCode, pageText(lang,"affiliate_link"), link,
		pageText(lang,"affiliate_clicks"), d.ClickCount, pageText(lang,"affiliate_orders"), d.ValidOrderCount, pageText(lang,"affiliate_conversion"), d.ConversionRate,
		pageText(lang,"affiliate_pending"), d.PendingCommission, pageText(lang,"affiliate_available"), d.AvailableCommission, pageText(lang,"affiliate_withdrawn"), d.WithdrawnCommission,
		configLine, pageText(lang,"affiliate_share_tip"))
	shareText := "这是我的专属邀请链接，欢迎通过这个 Bot 下单。"
	switch lang {
	case "zh-TW":
		shareText = "這是我的專屬邀請連結，歡迎透過這個 Bot 下單。"
	case "en-US":
		shareText = "This is my personal invitation link. Feel free to place an order through this bot."
	}
	shareURL := "https://t.me/share/url?url=" + url.QueryEscape(link) + "&text=" + url.QueryEscape(shareText)
	rows := [][]InlineKeyboardButton{
		{{Text: pageText(lang, "affiliate_commissions"), CallbackData: "affiliate:commissions"}, {Text: pageText(lang, "affiliate_withdraws"), CallbackData: "affiliate:withdraws"}},
		{{Text: pageText(lang, "affiliate_share"), URL: shareURL}},
		{{Text: pageText(lang, "affiliate_withdraw"), CallbackData: "affiliate:withdraw"}},
		{{Text: buttonText(lang, "back_home"), CallbackData: "menu:home"}},
	}
	_ = b.send(ctx, chatID, message, ReplyMarkup{InlineKeyboard: rows})
}

func (b *Bot) sendAffiliateRecords(ctx context.Context, chatID int64, lang string, userID int64, kind string) {
	token := b.getMallToken(userID)
	if b.mall == nil || token == "" { b.sendText(ctx, chatID, localized(lang, "orders_login_required")); return }
	records, _, err := b.mall.AffiliateRecords(ctx, token, kind, 1, 10)
	if err != nil { log.Printf("load affiliate records: %v", err); b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	title, empty := "🧾 佣金记录", "暂无佣金记录"
	if kind == "withdraws" { title, empty = "🏦 提现记录", "暂无提现记录" }
	var out strings.Builder
	out.WriteString(title)
	if len(records) == 0 { out.WriteString("\n\n" + empty) } else {
		for i, record := range records {
			out.WriteString(fmt.Sprintf("\n\n%d. ", i+1))
			keys := []string{"amount", "commission_amount", "status", "channel", "account", "created_at", "order_no"}
			written := false
			for _, key := range keys { if v, ok := record[key]; ok && v != nil && fmt.Sprint(v) != "" { if written { out.WriteString(" | ") }; out.WriteString(key+": "+fmt.Sprint(v)); written = true } }
			if !written { raw, _ := json.Marshal(record); out.WriteString(string(raw)) }
		}
	}
	rows := [][]InlineKeyboardButton{}
	if kind == "withdraws" { rows = append(rows, []InlineKeyboardButton{{Text: buttonText(lang, "withdraw_apply"), CallbackData:"affiliate:withdraw"}}) }
	rows = append(rows, []InlineKeyboardButton{{Text: buttonText(lang, "back_affiliate"), CallbackData:"menu:affiliate"}}, []InlineKeyboardButton{{Text: buttonText(lang, "back_home"), CallbackData:"menu:home"}})
	_ = b.send(ctx, chatID, out.String(), ReplyMarkup{InlineKeyboard: rows})
}

func (b *Bot) shareAffiliateLink(ctx context.Context, chatID int64, lang string, userID int64) {
	token := b.getMallToken(userID)
	if b.mall == nil || token == "" { b.sendText(ctx, chatID, localized(lang, "orders_login_required")); return }
	d, err := b.mall.AffiliateDashboard(ctx, token)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	link := b.affiliateURL(d)
	if b.username != "" && d.AffiliateCode != "" { link = fmt.Sprintf("https://t.me/%s?start=aff_%s", b.username, d.AffiliateCode) }
	if link == "" { b.sendText(ctx, chatID, localized(lang, "api_error")); return }

	shareText := "这是我的专属邀请链接，欢迎通过这个 Bot 下单。"
	prompt := "点击下方按钮，选择 Telegram 好友或群组发送邀请链接。"
	backText := "↩️返回返利中心"
	switch lang {
	case "zh-TW":
		shareText = "這是我的專屬邀請連結，歡迎透過這個 Bot 下單。"
		prompt = "點擊下方按鈕，選擇 Telegram 好友或群組傳送邀請連結。"
		backText = "↩️返回推廣返利"
	case "en-US":
		shareText = "This is my personal invitation link. Feel free to place an order through this bot."
		prompt = "Tap the button below to choose a Telegram contact or group to share your referral link."
		backText = "↩️Back to affiliate center"
	}

	shareURL := "https://t.me/share/url?url=" + url.QueryEscape(link) + "&text=" + url.QueryEscape(shareText)
	markup := ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{
		{{Text: pageText(lang, "affiliate_share"), URL: shareURL}},
		{{Text: backText, CallbackData: "menu:affiliate"}},
	}}
	_ = b.send(ctx, chatID, prompt, markup)
}

func (b *Bot) hasAffiliateWithdrawSession(userID int64) bool {
	var n int
	return b.db.QueryRow("SELECT COUNT(*) FROM affiliate_withdraw_sessions WHERE telegram_id=?", userID).Scan(&n) == nil && n > 0
}
func (b *Bot) clearAffiliateWithdrawSession(userID int64) { _, _ = b.db.Exec("DELETE FROM affiliate_withdraw_sessions WHERE telegram_id=?", userID) }
func (b *Bot) beginAffiliateWithdraw(ctx context.Context, chatID, userID int64, lang string) {
	if b.mall == nil { b.sendText(ctx, chatID, localized(lang, "mall_not_configured")); return }
	token := b.getMallToken(userID)
	if token == "" { b.sendText(ctx, chatID, localized(lang, "orders_login_required")); return }
	d, err := b.mall.AffiliateDashboard(ctx, token)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	if d.AvailableCommission == "" || d.AvailableCommission == "0" || d.AvailableCommission == "0.00" {
		_ = b.send(ctx, chatID, "💸提现申请\n\n当前暂无可提现佣金，请先等待佣金转为可提现后再申请。", ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{{{Text: buttonText(lang, "withdraw_records"), CallbackData:"affiliate:withdraws"}},{{Text: buttonText(lang, "back_affiliate"), CallbackData:"menu:affiliate"}},{{Text: buttonText(lang, "back_home"), CallbackData:"menu:home"}}}})
		return
	}
	_, _ = b.db.Exec("INSERT INTO affiliate_withdraw_sessions(telegram_id,stage) VALUES(?,'amount') ON CONFLICT(telegram_id) DO UPDATE SET stage='amount',amount='',channel=''", userID)
	prompt := "💸请输入提现金额："
	if site, configErr := b.mall.SiteConfig(ctx); configErr == nil && site.Affiliate.MinWithdrawAmount != nil && *site.Affiliate.MinWithdrawAmount > 0 {
		prompt = fmt.Sprintf("💸请输入提现金额（最低 %.2f）：", *site.Affiliate.MinWithdrawAmount)
	}
	_ = b.send(ctx, chatID, prompt, ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{{{Text: buttonText(lang, "cancel"), CallbackData:"affiliate:cancel-withdraw"}}}})
}

func (b *Bot) receiveAffiliateWithdrawInput(ctx context.Context, chatID, userID int64, lang, value string) {
	var stage, amount, channel string
	if err := b.db.QueryRow("SELECT stage,amount,channel FROM affiliate_withdraw_sessions WHERE telegram_id=?", userID).Scan(&stage,&amount,&channel); err != nil { return }
	switch stage {
	case "amount":
		v, err := strconv.ParseFloat(strings.TrimSpace(value),64)
		if err != nil || v <= 0 { b.sendText(ctx,chatID,"金额格式不正确，请输入大于 0 的金额。"); return }
		if site, configErr := b.mall.SiteConfig(ctx); configErr == nil && site.Affiliate.MinWithdrawAmount != nil && v < *site.Affiliate.MinWithdrawAmount {
			b.sendText(ctx,chatID,fmt.Sprintf("金额低于商城设置的最低提现金额 %.2f，请重新输入。", *site.Affiliate.MinWithdrawAmount)); return
		}
		_, _ = b.db.Exec("UPDATE affiliate_withdraw_sessions SET amount=?,stage='channel' WHERE telegram_id=?",fmt.Sprintf("%.2f",v),userID)
		site, configErr := b.mall.SiteConfig(ctx)
		if configErr != nil { log.Printf("load affiliate withdraw channels: %v", configErr); b.sendText(ctx,chatID,localized(lang,"api_error")); return }
		channels := normalizeAffiliateChannels(site.Affiliate.WithdrawChannels)
		if len(channels) == 0 {
			_ = b.send(ctx,chatID,"请输入提现渠道名称：",ReplyMarkup{InlineKeyboard:[][]InlineKeyboardButton{{{Text: buttonText(lang, "cancel"),CallbackData:"affiliate:cancel-withdraw"}}}})
			return
		}
		rows := make([][]InlineKeyboardButton,0,len(channels)+1)
		for _, item := range channels { rows = append(rows, []InlineKeyboardButton{{Text:item,CallbackData:"affiliate:withdraw-channel:"+item}}) }
		rows = append(rows, []InlineKeyboardButton{{Text: buttonText(lang, "cancel"),CallbackData:"affiliate:cancel-withdraw"}})
		_ = b.send(ctx,chatID,"请选择提现渠道：",ReplyMarkup{InlineKeyboard:rows})
	case "channel":
		channel = strings.TrimSpace(value)
		if channel == "" { b.sendText(ctx,chatID,"提现渠道不能为空，请重新输入。"); return }
		_, _ = b.db.Exec("UPDATE affiliate_withdraw_sessions SET channel=?,stage='account' WHERE telegram_id=? AND stage='channel'",channel,userID)
		_ = b.send(ctx,chatID,"请输入"+channel+"收款账号：",ReplyMarkup{InlineKeyboard:[][]InlineKeyboardButton{{{Text: buttonText(lang, "cancel"),CallbackData:"affiliate:cancel-withdraw"}}}})
	case "account":
		_ = b.db.QueryRow("SELECT amount,channel FROM affiliate_withdraw_sessions WHERE telegram_id=?",userID).Scan(&amount,&channel)
		if strings.TrimSpace(value)=="" { b.sendText(ctx,chatID,"收款账号不能为空，请重新输入。"); return }
		token:=b.getMallToken(userID)
		if err:=b.mall.ApplyAffiliateWithdraw(ctx,token,amount,channel,value);err!=nil { log.Printf("apply affiliate withdraw: %v",err); b.sendText(ctx,chatID,"提现申请未成功："+err.Error()); return }
		b.clearAffiliateWithdrawSession(userID)
		_ = b.send(ctx,chatID,"✅提现申请已提交，等待后台审核。",ReplyMarkup{InlineKeyboard:[][]InlineKeyboardButton{{{Text: buttonText(lang, "withdraw_records"),CallbackData:"affiliate:withdraws"}},{{Text: buttonText(lang, "back_affiliate"),CallbackData:"menu:affiliate"}}}})
	}
}

func normalizeAffiliateChannels(values []string) []string {
	seen := make(map[string]bool)
	channels := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] { continue }
		seen[value] = true
		channels = append(channels, value)
	}
	return channels
}

func (b *Bot) setAffiliateWithdrawChannel(ctx context.Context, chatID, userID int64, lang, channel string) {
	if b.mall == nil { b.sendText(ctx, chatID, localized(lang, "mall_not_configured")); return }
	channel = strings.TrimSpace(channel)
	site, err := b.mall.SiteConfig(ctx)
	if err != nil { b.sendText(ctx,chatID,localized(lang,"api_error")); return }
	valid := false
	for _, allowed := range normalizeAffiliateChannels(site.Affiliate.WithdrawChannels) { if channel == allowed { valid = true; break } }
	if !valid { b.sendText(ctx,chatID,"该提现渠道已不可用，请重新选择。"); return }
	res,err:=b.db.Exec("UPDATE affiliate_withdraw_sessions SET channel=?,stage='account' WHERE telegram_id=? AND stage='channel'",channel,userID)
	if err!=nil { b.sendText(ctx,chatID,localized(lang,"api_error")); return }
	n,_:=res.RowsAffected(); if n==0 { b.sendText(ctx,chatID,"提现流程已过期，请重新申请。"); return }
	_ = b.send(ctx,chatID,"请输入"+channel+"收款账号：",ReplyMarkup{InlineKeyboard:[][]InlineKeyboardButton{{{Text: buttonText(lang, "cancel"),CallbackData:"affiliate:cancel-withdraw"}}}})
}

func (b *Bot) sendWallet(ctx context.Context, chatID int64, lang string, user User) {
	if b.mall == nil {
		b.sendText(ctx, chatID, localized(lang, "mall_not_configured"))
		return
	}
	token := b.getMallToken(user.ID)
	if token == "" {
		b.sendText(ctx, chatID, localized(lang, "orders_login_required"))
		return
	}
	account, err := b.mall.Wallet(ctx, token)
	if err != nil {
		log.Printf("load wallet account: %v", err)
		b.sendText(ctx, chatID, localized(lang, "api_error"))
		return
	}
	profile, _ := b.mall.Me(ctx, token)
	currency := envOr("CURRENCY_SYMBOL", "¥")
	if strings.TrimSpace(os.Getenv("CURRENCY_SYMBOL")) == "" {
		if site, e := b.mall.SiteConfig(ctx); e == nil {
			switch strings.ToUpper(site.Currency) {
			case "USD": currency = "$"
			case "TWD": currency = "NT$"
			case "CNY": currency = "¥"
			case "EUR": currency = "€"
			}
		}
	}
	_ = profile
	message := fmt.Sprintf("%s\n\n%s: %s%s", pageText(lang, "wallet_title"), pageText(lang, "wallet_balance"), currency, account.Balance)
	markup := ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{
		{{Text: pageText(lang, "wallet_recharge"), CallbackData: "menu:recharge"}},
		{{Text: pageText(lang, "wallet_transactions"), CallbackData: "wallet:transactions"}},
		{{Text: buttonText(lang, "back_home"), CallbackData: "menu:home"}},
	}}
	_ = b.send(ctx, chatID, message, markup)
}

func (b *Bot) sendWalletTransactions(ctx context.Context, chatID, userID int64, lang string, page int) {
	if b.mall == nil || b.getMallToken(userID) == "" { b.sendText(ctx, chatID, localized(lang, "orders_login_required")); return }
	records, pagination, err := b.mall.WalletTransactions(ctx, b.getMallToken(userID), page, 10)
	if err != nil { log.Printf("wallet transactions: %v", err); b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	var out strings.Builder
	out.WriteString("📝 交易记录")
	if len(records) == 0 { out.WriteString("\n\n暂无交易记录") } else {
		for i, record := range records {
			kind := record.Type
			switch kind { case "recharge": kind="充值"; case "order_pay": kind="订单支付"; case "admin_refund": kind="退款"; case "admin_adjust": kind="余额调整"; case "gift_card": kind="礼品卡兑换" }
			direction := record.Direction
			if direction == "credit" { direction="收入" } else if direction == "debit" { direction="支出" }
			out.WriteString(fmt.Sprintf("\n\n%d. %s\n类型: %s\n方向: %s\n金额: %s\n余额: %s\n时间: %s", i+1, record.Remark, kind, direction, record.Amount, record.BalanceAfter, record.CreatedAt))
		}
	}
	rows := [][]InlineKeyboardButton{}
	if pagination.TotalPage > page { rows=append(rows,[]InlineKeyboardButton{{Text: buttonText(lang, "next_page"),CallbackData:fmt.Sprintf("wallet:transactions:%d",page+1)}}) }
	rows=append(rows,[]InlineKeyboardButton{{Text: buttonText(lang, "back_wallet"),CallbackData:"menu:wallet"}},[]InlineKeyboardButton{{Text: buttonText(lang, "back_home"),CallbackData:"menu:home"}})
	_ = b.send(ctx,chatID,out.String(),ReplyMarkup{InlineKeyboard:rows})
}

func (b *Bot) beginWalletRecharge(ctx context.Context, chatID, userID int64, lang string) {
	if b.mall == nil { b.sendText(ctx, chatID, localized(lang, "mall_not_configured")); return }
	token := b.getMallToken(userID)
	if token == "" { b.sendText(ctx, chatID, localized(lang, "orders_login_required")); return }
	account, err := b.mall.Wallet(ctx, token)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	_, _ = b.db.Exec("DELETE FROM gift_card_sessions WHERE telegram_id=?", userID)
	_, err = b.db.Exec(`INSERT INTO recharge_sessions (telegram_id, amount) VALUES (?, '')
		ON CONFLICT(telegram_id) DO UPDATE SET amount='', created_at=CURRENT_TIMESTAMP`, userID)
	if err != nil { log.Printf("create recharge session: %v", err); b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	currency := envOr("CURRENCY_SYMBOL", "¥")
	message := fmt.Sprintf("💳 钱包充值\n\n余额: %s%s\n请选择充值金额：", currency, account.Balance)
	rows := [][]InlineKeyboardButton{
		{{Text:"￥10",CallbackData:"recharge:amount:10.00"},{Text:"￥20",CallbackData:"recharge:amount:20.00"},{Text:"￥50",CallbackData:"recharge:amount:50.00"}},
		{{Text:"￥100",CallbackData:"recharge:amount:100.00"},{Text:"￥200",CallbackData:"recharge:amount:200.00"},{Text:"￥500",CallbackData:"recharge:amount:500.00"}},
		{{Text: buttonText(lang, "custom_amount"),CallbackData:"recharge:custom"}},
		{{Text: buttonText(lang, "back_wallet"),CallbackData:"recharge:cancel"}},
	}
	_ = b.send(ctx, chatID, message, ReplyMarkup{InlineKeyboard:rows})
}

func (b *Bot) hasRechargeSession(userID int64) bool {
	var exists int
	return b.db.QueryRow("SELECT 1 FROM recharge_sessions WHERE telegram_id=?", userID).Scan(&exists) == nil
}

func (b *Bot) setRechargeAmount(userID int64, amount string) {
	_, _ = b.db.Exec("UPDATE recharge_sessions SET amount=? WHERE telegram_id=?", amount, userID)
}

func (b *Bot) getRechargeAmount(userID int64) string {
	var amount string
	_ = b.db.QueryRow("SELECT amount FROM recharge_sessions WHERE telegram_id=?", userID).Scan(&amount)
	return amount
}

func (b *Bot) clearRechargeSession(userID int64) {
	_, _ = b.db.Exec("DELETE FROM recharge_sessions WHERE telegram_id=?", userID)
}

func (b *Bot) showRechargeChannels(ctx context.Context, chatID, userID int64, lang string) {
	amount := strings.TrimSpace(b.getRechargeAmount(userID))
	value, parseErr := strconv.ParseFloat(amount, 64)
	if amount == "" || parseErr != nil || value <= 0 {
		b.sendText(ctx, chatID, "金额格式不正确，请输入大于 0 的金额（最多两位小数）。")
		return
	}
	parts := strings.Split(amount, ".")
	if len(parts) > 2 || (len(parts) == 2 && len(parts[1]) > 2) {
		b.sendText(ctx, chatID, "金额最多只能保留两位小数，请重新输入。")
		return
	}
	amount = fmt.Sprintf("%.2f", value)
	b.setRechargeAmount(userID, amount)
	channels, err := b.mall.WalletPaymentChannels(ctx, b.getMallToken(userID), amount)
	if err != nil { log.Printf("wallet payment channels: %v", err); b.sendText(ctx, chatID, localized(lang, "recharge_no_channels")); return }
	if len(channels) == 0 { b.sendText(ctx, chatID, localized(lang, "recharge_no_channels")); return }
	rows := make([][]InlineKeyboardButton, 0, len(channels)+1)
	for _, channel := range channels {
		if channel.ID == 0 { continue }
		name := strings.TrimSpace(channel.Name)
		if name == "" { name = channel.ProviderType + " / " + channel.ChannelType }
		rows = append(rows, []InlineKeyboardButton{{Text: name, CallbackData: fmt.Sprintf("recharge:channel:%d", channel.ID)}})
	}
	rows = append(rows, []InlineKeyboardButton{{Text: buttonText(lang, "back_wallet"),CallbackData:"recharge:cancel"}})
	message := fmt.Sprintf("💳 钱包充值\n\n充值金额: ￥%s\n请选择支付方式：", amount)
	_ = b.send(ctx, chatID, message, ReplyMarkup{InlineKeyboard: rows})
}

func (b *Bot) createWalletRecharge(ctx context.Context, chatID, userID int64, lang string, channelID uint) {
	amount := b.getRechargeAmount(userID)
	if amount == "" { b.sendText(ctx, chatID, localized(lang, "recharge_session_expired")); return }
	result, err := b.mall.WalletRecharge(ctx, b.getMallToken(userID), amount, channelID)
	if err != nil { log.Printf("create wallet recharge: %v", err); b.sendText(ctx, chatID, localized(lang, "recharge_create_failed")); return }
	b.clearRechargeSession(userID)
	var message strings.Builder
	fmt.Fprintf(&message, "%s\n\n%s: %s\n%s: %s", localized(lang, "recharge_created"), localized(lang, "recharge_number"), result.RechargeNo, localized(lang, "recharge_status"), result.RechargeStatus)
	if result.PayURL != "" { fmt.Fprintf(&message, "\n%s: %s", localized(lang, "payment_link"), result.PayURL) }
	if result.WalletAddress != "" { fmt.Fprintf(&message, "\n%s: %s", localized(lang, "wallet_address"), result.WalletAddress) }
	if result.ChainAmount != "" { fmt.Fprintf(&message, "\n%s: %s", localized(lang, "chain_amount"), result.ChainAmount) }
	rows := [][]InlineKeyboardButton{}
	if result.PayURL != "" { rows = append(rows, []InlineKeyboardButton{{Text: localized(lang, "open_payment"), URL: result.PayURL}}) }
	if result.PaymentID > 0 { rows = append(rows, []InlineKeyboardButton{{Text: localized(lang, "check_payment"), CallbackData: fmt.Sprintf("recharge:capture:%d", result.PaymentID)}}) }
	rows = append(rows, []InlineKeyboardButton{{Text: localized(lang, "wallet"), CallbackData: "menu:wallet"}})
	_ = b.send(ctx, chatID, message.String(), ReplyMarkup{InlineKeyboard: rows})
}

func (b *Bot) captureWalletRecharge(ctx context.Context, chatID, userID int64, lang string, paymentID uint) {
	result, err := b.mall.CaptureRechargePayment(ctx, b.getMallToken(userID), paymentID)
	if err != nil { log.Printf("capture recharge payment: %v", err); b.sendText(ctx, chatID, localized(lang, "recharge_check_failed")); return }
	account, walletErr := b.mall.Wallet(ctx, b.getMallToken(userID))
	if walletErr != nil { log.Printf("refresh wallet: %v", walletErr) }
	message := fmt.Sprintf("%s\n\n%s: %s", localized(lang, "recharge_check_result"), localized(lang, "recharge_status"), result.RechargeStatus)
	if walletErr == nil { message += fmt.Sprintf("\n%s: %s", localized(lang, "balance"), account.Balance) }
	markup := ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{{{Text: localized(lang, "wallet"), CallbackData: "menu:wallet"}}}}
	_ = b.send(ctx, chatID, message, markup)
}

func (b *Bot) beginGiftCardRedemption(ctx context.Context, chatID, userID int64, lang string) {
	if b.mall == nil {
		b.sendText(ctx, chatID, localized(lang, "mall_not_configured"))
		return
	}
	if b.getMallToken(userID) == "" {
		b.sendText(ctx, chatID, localized(lang, "orders_login_required"))
		return
	}
	if _, err := b.db.Exec(`INSERT INTO gift_card_sessions (telegram_id) VALUES (?)
		ON CONFLICT(telegram_id) DO UPDATE SET created_at=CURRENT_TIMESTAMP`, userID); err != nil {
		log.Printf("create gift card session: %v", err)
		b.sendText(ctx, chatID, localized(lang, "api_error"))
		return
	}
	markup := ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{
		{{Text: buttonText(lang, "back_home"), CallbackData: "giftcard:cancel"}},
	}}
	_ = b.send(ctx, chatID, localized(lang, "giftcard_prompt"), markup)
}

func (b *Bot) hasGiftCardSession(userID int64) bool {
	var exists int
	return b.db.QueryRow("SELECT 1 FROM gift_card_sessions WHERE telegram_id=?", userID).Scan(&exists) == nil
}

func (b *Bot) clearGiftCardSession(userID int64) {
	_, _ = b.db.Exec("DELETE FROM gift_card_sessions WHERE telegram_id=?", userID)
}

func (b *Bot) redeemGiftCard(ctx context.Context, chatID, userID int64, lang, code string) {
	token := b.getMallToken(userID)
	result, err := b.mall.RedeemGiftCard(ctx, token, code)
	if err != nil {
		log.Printf("redeem gift card: %v", err)
		message := localized(lang, "giftcard_redeem_failed")
		if strings.Contains(strings.ToLower(err.Error()), "captcha") {
			message = localized(lang, "giftcard_captcha_required")
		}
		b.sendText(ctx, chatID, message)
		return
	}
	currency := envOr("CURRENCY_SYMBOL", "¥")
	if strings.TrimSpace(os.Getenv("CURRENCY_SYMBOL")) == "" {
		switch strings.ToUpper(result.GiftCard.Currency) {
		case "USD": currency = "$"
		case "TWD": currency = "NT$"
		case "CNY": currency = "¥"
		case "EUR": currency = "€"
		}
	}
	message := fmt.Sprintf("%s\n\n%s: %s\n%s: %s%s\n%s: %s%s",
		localized(lang, "giftcard_redeem_success"),
		localized(lang, "giftcard_code"), result.GiftCard.Code,
		localized(lang, "giftcard_amount"), currency, result.WalletDelta,
		localized(lang, "balance"), currency, result.Wallet.Balance)
	markup := ReplyMarkup{InlineKeyboard: [][]InlineKeyboardButton{
		{{Text: localized(lang, "wallet"), CallbackData: "menu:wallet"}},
		{{Text: buttonText(lang, "back_home"), CallbackData: "menu:home"}},
	}}
	_ = b.send(ctx, chatID, message, markup)
}

func orderStatusLabel(status string) string {
	switch status {
	case "pending_payment": return "⏳ 待支付"
	case "paid": return "💳 已支付"
	case "fulfilling", "processing": return "🔄 处理中"
	case "partially_delivered": return "📦 部分交付"
	case "delivered": return "📦 已交付"
	case "completed": return "✅ 已完成"
	case "canceled": return "❌ 已取消"
	case "expired": return "⌛ 已过期"
	default: return status
	}
}

func orderStatusIcon(status string) string {
	switch status {
	case "pending_payment": return "⏳"
	case "completed": return "✅"
	case "canceled": return "❌"
	case "expired": return "⌛"
	default: return "📦"
	}
}

func orderProductNames(items []MallOrderItem, lang string) string {
	names := make([]string, 0, len(items))
	for _, item := range items {
		name := strings.TrimSpace(localizedValue(item.Title, lang))
		if name == "" { continue }
		if item.Quantity > 1 { name += fmt.Sprintf(" ×%d", item.Quantity) }
		names = append(names, name)
	}
	if len(names) == 0 { return "订单商品" }
	return strings.Join(names, "、")
}

func ordersStatusKey(status string) string {
	if status == "" { return "all" }
	return status
}

func (b *Bot) sendOrders(ctx context.Context, chatID int64, lang string, userID int64, status string, page int) {
	if b.mall == nil {
		b.sendText(ctx, chatID, localized(lang, "mall_not_configured"))
		return
	}
	token := b.getMallToken(userID)
	if token == "" {
		b.sendText(ctx, chatID, localized(lang, "orders_login_required"))
		return
	}
	if page < 1 { page = 1 }
	orders, pagination, err := b.mall.OrdersPage(ctx, token, status, page, 5)
	if err != nil {
		log.Printf("load orders: %v", err)
		b.sendText(ctx, chatID, localized(lang, "api_error"))
		return
	}
	var message strings.Builder
	message.WriteString(pageText(lang, "orders_title"))
	if len(orders) == 0 {
		message.WriteString("\n\n" + pageText(lang, "orders_empty"))
	} else {
		for _, order := range orders {
			currency := strings.TrimSpace(order.Currency)
			if currency == "" { currency = "CNY" }
			symbol := "¥"
			switch strings.ToUpper(currency) {
			case "USD": symbol = "$"
			case "TWD": symbol = "NT$"
			case "EUR": symbol = "€"
			}
			fmt.Fprintf(&message, "\n\n%s  %s\n   %s%s · \n<code>%s</code>",
				html.EscapeString(orderProductNames(order.Items, lang)), orderStatusLabel(order.Status), symbol, html.EscapeString(order.TotalAmount), html.EscapeString(order.OrderNo))
		}
	}
	rows := [][]InlineKeyboardButton{{
		{Text: pageText(lang, "orders_all"), CallbackData: "orders:filter:all:1"},
		{Text: pageText(lang, "orders_pending"), CallbackData: "orders:filter:pending_payment:1"},
		{Text: pageText(lang, "orders_completed"), CallbackData: "orders:filter:completed:1"},
	}}
	for _, order := range orders {
		label := orderProductNames(order.Items, lang)
		if len([]rune(label)) > 28 { label = string([]rune(label)[:28]) + "…" }
		rows = append(rows, []InlineKeyboardButton{{Text: orderStatusIcon(order.Status) + label + " · " + order.TotalAmount, CallbackData: "orders:view:" + order.OrderNo}})
	}
	nav := []InlineKeyboardButton{}
	if page > 1 { nav = append(nav, InlineKeyboardButton{Text: "‹", CallbackData: fmt.Sprintf("orders:page:%s:%d", ordersStatusKey(status), page-1)}) }
	if pagination.TotalPage > page { nav = append(nav, InlineKeyboardButton{Text: "›", CallbackData: fmt.Sprintf("orders:page:%s:%d", ordersStatusKey(status), page+1)}) }
	if len(nav) > 0 { rows = append(rows, nav) }
	rows = append(rows, []InlineKeyboardButton{{Text: buttonText(lang, "back_home"), CallbackData: "menu:home"}})
	if err := b.sendWithParseMode(ctx, chatID, message.String(), ReplyMarkup{InlineKeyboard: rows}, "HTML"); err != nil { log.Printf("show orders: %v", err) }
}

// formatDeliveryData renders the structured fulfillment data returned by Dujiao-Next.
// manualDeliveryResultReady prevents a manual order from being marked as notified
// while its fulfillment is still being processed and no result has been attached.
func manualDeliveryResultReady(order MallOrderDetail) bool {
	ready := false
	var walk func(MallOrderDetail)
	walk = func(current MallOrderDetail) {
		if ready { return }
		if current.Fulfillment != nil {
			delivery := strings.TrimSpace(current.Fulfillment.Payload)
			if delivery == "" { delivery = strings.TrimSpace(formatDeliveryData(current.Fulfillment.DeliveryData)) }
			if delivery != "" { ready = true; return }
			switch strings.ToLower(strings.TrimSpace(current.Fulfillment.Status)) {
			case "completed", "complete", "success", "succeeded", "delivered", "fulfilled":
				ready = true
				return
			}
		}
		for _, child := range current.Children { walk(child) }
	}
	walk(order)
	return ready
}

func collectOrderDeliveries(order MallOrderDetail, lang string) []string {
	sections := make([]string, 0)
	var walk func(MallOrderDetail)
	walk = func(current MallOrderDetail) {
		if current.Fulfillment != nil {
			var section strings.Builder
			if current.OrderNo != "" && current.OrderNo != order.OrderNo {
				fmt.Fprintf(&section, "📦 子订单: %s\n", current.OrderNo)
			}
			if status := strings.TrimSpace(current.Fulfillment.Status); status != "" {
				fmt.Fprintf(&section, "📊 %s: %s\n", localized(lang, "fulfillment_status"), status)
			}
			delivery := strings.TrimSpace(current.Fulfillment.Payload)
			if delivery == "" {
				delivery = formatDeliveryData(current.Fulfillment.DeliveryData)
			}
			if delivery != "" {
				fmt.Fprintf(&section, "%s:\n%s", localized(lang, "delivery_content"), delivery)
			}
			if strings.TrimSpace(section.String()) != "" {
				sections = append(sections, strings.TrimSpace(section.String()))
			}
		}
		for _, child := range current.Children {
			walk(child)
		}
	}
	walk(order)
	return sections
}

func formatDeliveryData(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return ""
	}
	var textValue string
	if err := json.Unmarshal(raw, &textValue); err == nil {
		return strings.TrimSpace(textValue)
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, raw, "", "  "); err == nil {
		return pretty.String()
	}
	return strings.TrimSpace(string(raw))
}

func (b *Bot) sendOrderDetail(ctx context.Context, chatID int64, lang string, userID int64, orderNo string) {
	if b.mall == nil {
		b.sendText(ctx, chatID, localized(lang, "mall_not_configured"))
		return
	}
	token := b.getMallToken(userID)
	if token == "" {
		b.sendText(ctx, chatID, localized(lang, "orders_login_required"))
		return
	}

	// Refresh the payment status before displaying the latest order state.
	var sessionID int64
	var paymentID int64
	err := b.db.QueryRow("SELECT id, payment_id FROM purchase_sessions WHERE telegram_id=? AND order_no=? ORDER BY id DESC LIMIT 1", userID, orderNo).Scan(&sessionID, &paymentID)
	order, errOrder := b.mall.OrderDetail(ctx, token, orderNo)
	if errOrder != nil {
		log.Printf("load order detail: %v", errOrder)
		b.sendText(ctx, chatID, localized(lang, "api_error"))
		return
	}
	if err == nil && paymentID > 0 && order.Status == "pending_payment" {
		if captureErr := b.mall.CaptureOrderPayment(ctx, token, uint(paymentID)); captureErr != nil {
			log.Printf("refresh order payment %s: %v", orderNo, captureErr)
		}
		if refreshed, refreshErr := b.mall.OrderDetail(ctx, token, orderNo); refreshErr == nil {
			order = refreshed
		} else {
			log.Printf("refresh order detail %s: %v", orderNo, refreshErr)
		}
	}

	currency := strings.TrimSpace(order.Currency)
	if currency == "" { currency = "CNY" }
	symbol := "¥"
	switch strings.ToUpper(currency) {
	case "USD": symbol = "$"
	case "TWD": symbol = "NT$"
	case "EUR": symbol = "€"
	}
	message := fmt.Sprintf("📦 订单状态\n\n📋 订单号: %s\n💰 金额: %s%s\n📊 状态: %s",
		order.OrderNo, symbol, order.TotalAmount, orderStatusLabel(order.Status))

	// Fulfillment can belong to child orders (sub-orders), not the parent order.
	deliverySections := collectOrderDeliveries(order, lang)
	if len(deliverySections) > 0 {
		message += "\n\n" + strings.Join(deliverySections, "\n\n")
	} else {
		message += "\n\n" + localized(lang, "delivery_content") + ":\n" + "暂无交付信息"
	}

	rows := [][]InlineKeyboardButton{
		{{Text: buttonText(lang, "refresh_order"), CallbackData: "orders:refresh:" + orderNo}},
		{{Text: buttonText(lang, "back_home"), CallbackData: "menu:home"}},
	}
	_ = b.send(ctx, chatID, message, ReplyMarkup{InlineKeyboard: rows})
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
		_, categoryPage, countErr := b.mall.Products(ctx, 1, 1, category.ID, "")
		if countErr != nil { log.Printf("count products in category %d: %v", category.ID, countErr) }
		count := categoryPage.Total
		label := localizedValue(category.Name, lang)
		if label == "" { label = category.Slug }
		// Uploaded category image paths are not valid Telegram button labels.
		// Keep emoji/text icons, but do not display paths or image URLs.
		icon := strings.TrimSpace(category.Icon)
		if icon != "" && !strings.HasPrefix(icon, "/") &&
			!strings.HasPrefix(strings.ToLower(icon), "http://") &&
			!strings.HasPrefix(strings.ToLower(icon), "https://") {
			label = icon + " " + label
		}
		label = fmt.Sprintf("%s (%d)", label, count)
		rows = append(rows, []InlineKeyboardButton{{Text: label, CallbackData: fmt.Sprintf("products:category:%d", category.ID)}})
	}
	rows = append(rows, []InlineKeyboardButton{{Text: buttonText(lang, "back_home"), CallbackData: "menu:home"}})
	if len(categories) == 0 {
		b.sendText(ctx, chatID, localized(lang, "no_categories"))
		return
	}
	_ = b.send(ctx, chatID, localized(lang, "select_category"), ReplyMarkup{InlineKeyboard: rows})
}

func (b *Bot) sendProductList(ctx context.Context, chatID int64, lang string, userID int64, categoryID int64, page int, messageID int) {
	if b.mall == nil { b.sendText(ctx, chatID, localized(lang, "mall_not_configured")); return }
	products, pagination, err := b.mall.Products(ctx, page, 5, categoryID, "", b.getMallToken(userID))
	if err != nil { log.Printf("load products: %v", err); b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	if len(products) == 0 { b.sendText(ctx, chatID, localized(lang, "no_products")); return }
	profile,_:=b.mall.Me(ctx,b.getMallToken(userID))
	currency := envOr("CURRENCY_SYMBOL", "¥")
	rows := make([][]InlineKeyboardButton, 0, len(products)+2)
	for _, product := range products {
		title := localizedValue(product.Title, lang)
		if title == "" { title = product.Slug }
		price := lowestProductPrice(product,profile.MemberLevelID)
		label := fmt.Sprintf("%s - %s%s💳起 📦 库存:%s", title, currency, price, productStockDisplay(product,nil,lang))
		rows = append(rows, []InlineKeyboardButton{{Text: label, CallbackData: "products:item:" + product.Slug}})
	}
	nav := []InlineKeyboardButton{}
	// Only show pagination controls when the category has at least one full page.
	if pagination.Total >= 5 {
		if page > 1 { nav = append(nav, InlineKeyboardButton{Text: buttonText(lang, "previous_page"), CallbackData: fmt.Sprintf("products:page:%d:%d", categoryID, page-1)}) }
		if pagination.TotalPage > 0 { nav = append(nav, InlineKeyboardButton{Text: fmt.Sprintf("%d/%d", page, pagination.TotalPage), CallbackData: "products:pageinfo"}) }
		if pagination.TotalPage > page { nav = append(nav, InlineKeyboardButton{Text: buttonText(lang, "next_page"), CallbackData: fmt.Sprintf("products:page:%d:%d", categoryID, page+1)}) }
		if len(nav) > 0 { rows = append(rows, nav) }
	}
	rows = append(rows, []InlineKeyboardButton{{Text: buttonText(lang, "back_categories"), CallbackData: "products:back"}, {Text: buttonText(lang, "back_home"), CallbackData: "menu:home"}})
	markup := ReplyMarkup{InlineKeyboard: rows}
	messageText := localized(lang, "product_list_title")
	if messageID > 0 {
		if err := b.editMessage(ctx, chatID, messageID, messageText, markup); err == nil { return } else { log.Printf("edit product page: %v", err) }
	}
	_ = b.send(ctx, chatID, messageText, markup)
}

func memberPrice(product MallProduct, skuID uint, memberLevelID int64) string {
	if memberLevelID<=0 { return "" }
	for _, price := range product.MemberPrices {
		if price.MemberLevelID==memberLevelID && price.SKUID==skuID && strings.TrimSpace(price.PriceAmount)!="" { return price.PriceAmount }
	}
	return ""
}
func effectiveProductPrice(product MallProduct, memberLevelID int64) string {
	if value:=memberPrice(product,0,memberLevelID);value!="" { return value }
	if strings.TrimSpace(product.PromotionPriceAmount)!="" { return product.PromotionPriceAmount }
	return strings.TrimSpace(product.PriceAmount)
}
func effectiveSKUPriceForMember(product MallProduct, sku MallSKU, memberLevelID int64) string {
	if strings.TrimSpace(sku.MemberPriceAmount)!="" { return sku.MemberPriceAmount }
	if value:=memberPrice(product,sku.ID,memberLevelID);value!="" { return value }
	if value:=memberPrice(product,0,memberLevelID);value!="" { return value }
	if strings.TrimSpace(sku.PromotionPriceAmount)!="" { return sku.PromotionPriceAmount }
	return sku.PriceAmount
}
func lowestProductPrice(product MallProduct, memberLevelIDs ...int64) string {
	memberLevelID:=int64(0);if len(memberLevelIDs)>0{memberLevelID=memberLevelIDs[0]}
	lowest := ""
	lowestValue := 0.0
	found := false
	for _, sku := range product.SKUs {
		if !sku.IsActive || sku.IsSoldOut { continue }
		candidate := effectiveSKUPriceForMember(product,sku,memberLevelID)
		value, err := strconv.ParseFloat(candidate, 64)
		if err != nil { continue }
		if !found || value < lowestValue { lowest, lowestValue, found = candidate, value, true }
	}
	if found { return lowest }
	return effectiveProductPrice(product,memberLevelID)
}
func effectiveSKUPrice(sku MallSKU) string {
	if strings.TrimSpace(sku.MemberPriceAmount)!="" { return sku.MemberPriceAmount }
	if strings.TrimSpace(sku.PromotionPriceAmount)!="" { return sku.PromotionPriceAmount }
	return sku.PriceAmount
}
func isStockConstraintError(err error) bool {
	if err==nil{return false}
	message:=strings.ToLower(err.Error())
	for _,part:=range []string{"stock","库存","min_purchase_quantity","minimum purchase","quantity limit","insufficient inventory","sold out"} {
		if strings.Contains(message,part){return true}
	}
	return false
}
func stockDisplay(stock int) string { if stock < 0 { return "不限" }; return strconv.Itoa(stock) }
func stockStatusDisplay(status,lang string) string {
	switch status { case "unlimited": return localized(lang,"stock_unlimited"); case "in_stock": return localized(lang,"stock_in"); case "low_stock": return localized(lang,"stock_low"); case "out_of_stock": return localized(lang,"stock_out"); default: return localized(lang,"stock_in") }
}
func stockRangeDisplay(display string, minValue,maxValue *int) string {
	if strings.HasPrefix(display,"range_") {
		if minValue!=nil && maxValue!=nil && *maxValue>=*minValue { return fmt.Sprintf("%d-%d",*minValue,*maxValue) }
		if minValue!=nil { return fmt.Sprintf("%d+",*minValue) }
	}
	return ""
}
func productStockDisplay(product MallProduct, sku *MallSKU, lang string) string {
	mode, display := product.StockDisplayMode, strings.TrimSpace(product.StockDisplay)
	minValue,maxValue := product.StockRangeMin,product.StockRangeMax
	hidden := product.StockQuantityHidden
	if sku!=nil {
		if strings.TrimSpace(sku.StockDisplayMode)!="" { mode=sku.StockDisplayMode }
		if strings.TrimSpace(sku.StockDisplay)!="" { display=strings.TrimSpace(sku.StockDisplay) }
		if sku.StockRangeMin!=nil { minValue=sku.StockRangeMin }; if sku.StockRangeMax!=nil { maxValue=sku.StockRangeMax }
		hidden = hidden || sku.StockQuantityHidden
	}
	status:=product.StockStatus
	if sku!=nil && strings.TrimSpace(sku.StockStatus)!="" { status=sku.StockStatus }
	if status=="unlimited" || status=="out_of_stock" { return stockStatusDisplay(status,lang) }
	if value:=stockRangeDisplay(display,minValue,maxValue);value!="" { return value }
	if display=="hidden" || hidden || (mode!="" && mode!="exact") { return stockStatusDisplay(status,lang) }
	if sku!=nil { return stockDisplay(productAvailableStock(product,sku)) }
	return stockDisplay(productAvailableStock(product,nil))
}
func productAvailableStock(product MallProduct, sku *MallSKU) int {
	if product.IsSoldOut || product.StockStatus=="out_of_stock" { return 0 }
	if product.StockStatus=="unlimited" { return -1 }
	if sku==nil && (product.StockQuantityHidden || (product.StockDisplayMode!="" && product.StockDisplayMode!="exact")) { return -1 }
	if sku != nil {
		switch product.FulfillmentType {
		case "manual":
			if product.StockQuantityHidden || sku.StockQuantityHidden || (product.StockDisplayMode!="" && product.StockDisplayMode!="exact") || (sku.StockDisplayMode!="" && sku.StockDisplayMode!="exact") { if sku.StockStatus=="out_of_stock" { return 0 }; return -1 }
			if sku.ManualStockTotal < 0 { return -1 }; return sku.ManualStockTotal
		case "auto":
			if product.StockQuantityHidden || sku.StockQuantityHidden || (product.StockDisplayMode!="" && product.StockDisplayMode!="exact") || (sku.StockDisplayMode!="" && sku.StockDisplayMode!="exact") { if sku.StockStatus=="out_of_stock" { return 0 }; return -1 }
			if sku.AutoStockAvailable < 0 { return -1 }; return sku.AutoStockAvailable
		case "upstream":
			if product.StockQuantityHidden || sku.StockQuantityHidden || (product.StockDisplayMode!="" && product.StockDisplayMode!="exact") || (sku.StockDisplayMode!="" && sku.StockDisplayMode!="exact") { if sku.StockStatus=="out_of_stock" { return 0 }; return -1 }
			if sku.UpstreamStock < 0 { return -1 }; return sku.UpstreamStock
		}
	}
	switch product.FulfillmentType {
	case "manual": return product.ManualStockAvailable
	case "auto": return product.AutoStockAvailable
	default: return product.ManualStockAvailable+product.AutoStockAvailable
	}
}

func (b *Bot) sendProductDetail(ctx context.Context, chatID int64, lang string, userID int64, slug string) {
	if b.mall == nil { b.sendText(ctx, chatID, localized(lang, "mall_not_configured")); return }
	product, err := b.mall.Product(ctx, slug, b.getMallToken(userID))
	if err != nil { log.Printf("load product detail: %v", err); b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	profile,_:=b.mall.Me(ctx,b.getMallToken(userID))
	title := localizedValue(product.Title, lang)
	description := localizedValue(product.Description, lang)
	if description == "" { description = localizedValue(product.Content, lang) }
	currency := envOr("CURRENCY_SYMBOL", "¥")
	message := fmt.Sprintf("📦 %s\n\n%s\n\n📋 规格：", title, description)
	sessionID, sessionErr := b.createPurchaseSession(userID, slug, product.CategoryID, 0)
	rows := [][]InlineKeyboardButton{}
	if len(product.SKUs) > 0 {
		for _, sku := range product.SKUs {
			if !sku.IsActive || sku.IsSoldOut { continue }
			minQty:=product.MinPurchaseQuantity;if minQty<1{minQty=1};skuStock:=productAvailableStock(product,&sku);if skuStock==0||(skuStock>0&&skuStock<minQty){continue}
			spec := strings.ReplaceAll(formatSKUSpec(sku), ": ", " ")
				label := fmt.Sprintf("%s · %s%s💳 · 📦 库存:%s", spec, currency, effectiveSKUPriceForMember(product,sku,profile.MemberLevelID), productStockDisplay(product,&sku,lang))
			if len(label) > 60 { label = label[:57] + "..." }
			if sessionErr == nil { rows = append(rows, []InlineKeyboardButton{{Text: label, CallbackData: fmt.Sprintf("purchase:sku:%d:%d", sessionID, sku.ID)}}) }
		}
	} else if !product.IsSoldOut && sessionErr == nil {
		minQty:=product.MinPurchaseQuantity;if minQty<1{minQty=1};stock:=productAvailableStock(product,nil)
		if stock<0 || stock>=minQty { rows = append(rows, []InlineKeyboardButton{{Text: fmt.Sprintf("%s · %s%s", buttonText(lang, "buy_now"), currency, effectiveProductPrice(product,profile.MemberLevelID)), CallbackData: fmt.Sprintf("buy:%d", sessionID)}}) }
	}
	rows = append(rows, []InlineKeyboardButton{{Text: buttonText(lang, "back_products"), CallbackData: fmt.Sprintf("products:category:%d", product.CategoryID)}})
	_ = b.send(ctx, chatID, message, ReplyMarkup{InlineKeyboard: rows})
}

type PurchaseSession struct {
	ID int64
	TelegramID int64
	ProductSlug string
	CategoryID int64
	Quantity int
	SKUID uint
	OrderNo string
	PaymentID uint
	OrderCreated int
	ManualFormJSON string
	ManualFormIndex int
	ManualFormActive int
}

func (b *Bot) createPurchaseSession(userID int64, slug string, categoryID int64, skuID uint) (int64, error) {
	result, err := b.db.Exec("INSERT INTO purchase_sessions (telegram_id, product_slug, category_id, quantity, sku_id) VALUES (?, ?, ?, 1, ?)", userID, slug, categoryID, skuID)
	if err != nil { return 0, err }
	return result.LastInsertId()
}

func (b *Bot) getPurchaseSession(userID, sessionID int64) (PurchaseSession, error) {
	var session PurchaseSession
	err := b.db.QueryRow("SELECT id, telegram_id, product_slug, category_id, quantity, sku_id, order_no, payment_id, order_created, manual_form_json, manual_form_index, manual_form_active FROM purchase_sessions WHERE telegram_id=? AND id=?", userID, sessionID).
		Scan(&session.ID, &session.TelegramID, &session.ProductSlug, &session.CategoryID, &session.Quantity, &session.SKUID, &session.OrderNo, &session.PaymentID, &session.OrderCreated, &session.ManualFormJSON, &session.ManualFormIndex, &session.ManualFormActive)
	return session, err
}

func (b *Bot) purchaseItems(session PurchaseSession, product MallProduct) []MallOrderItemInput {
	return []MallOrderItemInput{{ProductID: product.ID, SKUID: session.SKUID, Quantity: session.Quantity, FulfillmentType: product.FulfillmentType}}
}
func formatSKUSpec(sku MallSKU) string {
	if len(sku.SpecValues) == 0 { if sku.SKUCode != "" { return sku.SKUCode }; return fmt.Sprintf("SKU #%d", sku.ID) }
	keys := make([]string, 0, len(sku.SpecValues)); for key := range sku.SpecValues { keys = append(keys, key) }; sort.Strings(keys)
	parts := make([]string, 0, len(keys)); for _, key := range keys { parts = append(parts, fmt.Sprintf("%s: %v", key, sku.SpecValues[key])) }
	return strings.Join(parts, " / ")
}
func selectedSKU(product MallProduct, id uint) (MallSKU, bool) { for _, sku := range product.SKUs { if sku.ID == id { return sku, true } }; return MallSKU{}, false }
func (b *Bot) sendSKUChoices(ctx context.Context, chatID int64, lang string, userID, sessionID int64, product MallProduct) {
	rows := [][]InlineKeyboardButton{}
	profile,_:=b.mall.Me(ctx,b.getMallToken(userID))
	currency := envOr("CURRENCY_SYMBOL", "¥")
	for _, sku := range product.SKUs {
		if !sku.IsActive || sku.IsSoldOut { continue }
		minQty:=product.MinPurchaseQuantity;if minQty<1{minQty=1};skuStock:=productAvailableStock(product,&sku);if skuStock==0||(skuStock>0&&skuStock<minQty){continue}
		spec := strings.ReplaceAll(formatSKUSpec(sku), ": ", " ")
		label := fmt.Sprintf("%s · %s%s💳 · 📦 库存:%s", spec, currency, effectiveSKUPriceForMember(product,sku,profile.MemberLevelID), productStockDisplay(product,&sku,lang))
		if len(label) > 60 { label = label[:57] + "..." }
		rows = append(rows, []InlineKeyboardButton{{Text: label, CallbackData: fmt.Sprintf("purchase:sku:%d:%d", sessionID, sku.ID)}})
	}
	rows = append(rows, []InlineKeyboardButton{{Text: buttonText(lang, "back_products"), CallbackData: fmt.Sprintf("products:category:%d", product.CategoryID)}})
	_ = b.send(ctx, chatID, localized(lang, "choose_sku"), ReplyMarkup{InlineKeyboard: rows})
}

func (b *Bot) selectPurchaseSKU(ctx context.Context, chatID int64, lang string, userID, sessionID int64, skuID uint) {
	session,err:=b.getPurchaseSession(userID,sessionID);if err!=nil{b.sendText(ctx,chatID,localized(lang,"purchase_expired"));return}
	product,err:=b.mall.Product(ctx,session.ProductSlug);if err!=nil{b.sendText(ctx,chatID,localized(lang,"api_error"));return}
	sku,ok:=selectedSKU(product,skuID);if !ok||!sku.IsActive||sku.IsSoldOut{b.sendText(ctx,chatID,localized(lang,"sold_out"));return}
	_,_=b.db.Exec("UPDATE purchase_sessions SET sku_id=? WHERE id=? AND telegram_id=?",skuID,sessionID,userID)
	b.showPurchaseQuantity(ctx,chatID,lang,userID,sessionID)
}
func (b *Bot) showPurchaseQuantity(ctx context.Context, chatID int64, lang string, userID, sessionID int64) {
	session, err := b.getPurchaseSession(userID, sessionID)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "purchase_expired")); return }
	product, err := b.mall.Product(ctx, session.ProductSlug, b.getMallToken(userID))
	if err != nil { b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	profile,_:=b.mall.Me(ctx,b.getMallToken(userID))
	minQty, maxQty := product.MinPurchaseQuantity, product.MaxPurchaseQuantity
	if minQty < 1 { minQty = 1 }; if maxQty < 1 { maxQty = 999999 }
	stock := productAvailableStock(product, nil)
	if len(product.SKUs)>0 { if sku,ok:=selectedSKU(product,session.SKUID);ok { stock=productAvailableStock(product,&sku) } }
	if stock==0 || (stock>0 && stock<minQty) { b.sendText(ctx,chatID,localized(lang,"sold_out"));return }
	if stock>0 && maxQty>stock { maxQty=stock }; if maxQty<minQty { b.sendText(ctx,chatID,localized(lang,"sold_out"));return }
	price := lowestProductPrice(product,profile.MemberLevelID)
	spec := "DEFAULT"
	if len(product.SKUs) > 0 {
		sku, ok := selectedSKU(product, session.SKUID)
		if !ok || !sku.IsActive || sku.IsSoldOut { b.sendSKUChoices(ctx, chatID, lang, userID, sessionID, product); return }
		price = effectiveSKUPriceForMember(product,sku,profile.MemberLevelID)
		spec = formatSKUSpec(sku)
	}
	if session.Quantity < minQty { session.Quantity = minQty }; if session.Quantity > maxQty { session.Quantity = maxQty }
	_, _ = b.db.Exec("UPDATE purchase_sessions SET quantity=? WHERE id=? AND telegram_id=?", session.Quantity, session.ID, userID)
	currency := envOr("CURRENCY_SYMBOL", "¥")
	total := price
	if unit, e := strconv.ParseFloat(price, 64); e == nil { total = fmt.Sprintf("%.2f", unit*float64(session.Quantity)) }
	message := fmt.Sprintf("📋 订单确认\n\n商品: %s\n规格: %s\n单价: %s%s\n数量: %d\n总价: %s%s", localizedValue(product.Title, lang), spec, currency, price, session.Quantity, currency, total)
	rows := [][]InlineKeyboardButton{
		{{Text: strconv.Itoa(session.Quantity), CallbackData: "purchase:noop"}, {Text: "+", CallbackData: fmt.Sprintf("purchase:inc:%d", session.ID)}, {Text: buttonText(lang, "input_quantity"), CallbackData: fmt.Sprintf("purchase:inputqty:%d", session.ID)}},
		{{Text: buttonText(lang, "confirm_order"), CallbackData: fmt.Sprintf("purchase:confirm:%d", session.ID)}},
		{{Text: buttonText(lang, "back_product"), CallbackData: fmt.Sprintf("products:category:%d", session.CategoryID)}},
	}
	_ = b.send(ctx, chatID, message, ReplyMarkup{InlineKeyboard: rows})
}

func (b *Bot) changePurchaseQuantity(ctx context.Context, chatID int64, lang string, userID, sessionID int64, delta int) {
	session,err:=b.getPurchaseSession(userID,sessionID);if err!=nil{b.sendText(ctx,chatID,localized(lang,"purchase_expired"));return}
	product,err:=b.mall.Product(ctx,session.ProductSlug);if err!=nil{b.sendText(ctx,chatID,localized(lang,"api_error"));return}
	minQty,maxQty:=product.MinPurchaseQuantity,product.MaxPurchaseQuantity;if minQty<1{minQty=1};if maxQty<1{maxQty=999999}
	stock:=productAvailableStock(product,nil);if len(product.SKUs)>0{if sku,ok:=selectedSKU(product,session.SKUID);ok{stock=productAvailableStock(product,&sku)}}
	if stock==0||(stock>0&&stock<minQty){b.sendText(ctx,chatID,localized(lang,"sold_out"));return};if stock>0&&maxQty>stock{maxQty=stock};if maxQty<minQty{b.sendText(ctx,chatID,localized(lang,"sold_out"));return}
	next:=session.Quantity+delta;if next<minQty{next=minQty};if next>maxQty{next=maxQty}
	_,_=b.db.Exec("UPDATE purchase_sessions SET quantity=? WHERE id=? AND telegram_id=?",next,session.ID,userID)
	b.showPurchaseQuantity(ctx,chatID,lang,userID,sessionID)
}
func (b *Bot) confirmPurchasePreview(ctx context.Context, chatID int64, lang string, userID, sessionID int64) {
	session,err:=b.getPurchaseSession(userID,sessionID);if err!=nil{b.sendText(ctx,chatID,localized(lang,"purchase_expired"));return}
	if session.OrderCreated!=0{b.checkProductOrder(ctx,chatID,lang,userID,sessionID);return}
	product,err:=b.mall.Product(ctx,session.ProductSlug);if err!=nil{b.sendText(ctx,chatID,localized(lang,"api_error"));return}
	stock:=productAvailableStock(product,nil)
	if len(product.SKUs)>0{sku,ok:=selectedSKU(product,session.SKUID);if !ok||!sku.IsActive||sku.IsSoldOut{b.sendSKUChoices(ctx,chatID,lang,userID,sessionID,product);return};stock=productAvailableStock(product,&sku)}
	minQty:=product.MinPurchaseQuantity;if minQty<1{minQty=1}
	if stock==0||(stock>0&&stock<minQty)||session.Quantity<minQty||(stock>0&&session.Quantity>stock){b.sendText(ctx,chatID,localized(lang,"sold_out"));return}
	if product.FulfillmentType=="manual" && hasManualFormFields(product.ManualFormSchema) && (strings.TrimSpace(session.ManualFormJSON)=="" || strings.TrimSpace(session.ManualFormJSON)=="{}") {
		b.beginManualForm(ctx, chatID, lang, userID, sessionID, product)
		return
	}
	items:=b.purchaseItems(session,product)
	formData:=b.purchaseManualFormData(session,product.ID)
	preview,err:=b.mall.PreviewOrder(ctx,b.getMallToken(userID),items,formData,b.getAffiliateAttribution(userID));if err!=nil{log.Printf("preview order: %v",err);if isStockConstraintError(err){b.sendText(ctx,chatID,localized(lang,"sold_out"))}else{b.sendText(ctx,chatID,localized(lang,"api_error"))};return}
	channels,err:=b.mall.OrderPaymentChannels(ctx,b.getMallToken(userID),preview.TotalAmount,items);if err!=nil{log.Printf("order payment channels: %v",err);b.sendText(ctx,chatID,localized(lang,"api_error"));return}
	message:=fmt.Sprintf("%s\n\n%s\n%s: %s %s\n%s: %d",localized(lang,"purchase_preview"),localizedValue(product.Title,lang),localized(lang,"total_amount"),preview.TotalAmount,preview.Currency,localized(lang,"quantity"),session.Quantity)
	rows:=[][]InlineKeyboardButton{}
	if balance, walletErr := b.mall.Wallet(ctx, b.getMallToken(userID)); walletErr == nil {
		balanceValue, balanceErr := strconv.ParseFloat(balance.Balance, 64)
		totalValue, totalErr := strconv.ParseFloat(preview.TotalAmount, 64)
		if balanceErr == nil && totalErr == nil && (balanceValue >= totalValue || len(channels)==0) {
			label:=localized(lang,"pay_with_wallet")
			if balanceValue<totalValue { label += "（"+localized(lang,"wallet_insufficient")+"）" }
			rows = append(rows, []InlineKeyboardButton{{Text:label,CallbackData:fmt.Sprintf("purchase:wallet:%d",sessionID)}})
			if balanceValue<totalValue && len(channels)==0 { rows = append(rows, []InlineKeyboardButton{{Text:localized(lang,"go_recharge"),CallbackData:"menu:recharge"}}) }
		}
	}
	for _,ch:=range channels{if ch.ID==0{continue};name:=strings.TrimSpace(ch.Name);if name==""{name=ch.ProviderType+"/"+ch.ChannelType};rows=append(rows,[]InlineKeyboardButton{{Text:name,CallbackData:fmt.Sprintf("purchase:channel:%d:%d",sessionID,ch.ID)}})}
	if product.FulfillmentType == "manual" && hasManualFormFields(product.ManualFormSchema) && strings.TrimSpace(session.ManualFormJSON) != "" && strings.TrimSpace(session.ManualFormJSON) != "{}" {
		rows=append(rows,[]InlineKeyboardButton{{Text:localized(lang,"manual_form_edit"),CallbackData:fmt.Sprintf("manual:edit:%d",session.ID)}})
	}
	rows=append(rows,[]InlineKeyboardButton{{Text:localized(lang,"back_quantity"),CallbackData:fmt.Sprintf("buy:%d",session.ID)}})
	_ = b.send(ctx,chatID,message,ReplyMarkup{InlineKeyboard:rows})
}

type ManualFormField struct {
	Key string
	Type string
	Required bool
	Label map[string]string
	LabelText string
	Placeholder map[string]string
	Regex string
	Min *float64
	Max *float64
	MaxLen *int
	Options []any
}

func hasManualFormFields(schema map[string]any) bool {
	return len(parseManualFormFields(schema)) > 0
}

func parseManualFormFields(schema map[string]any) []ManualFormField {
	raw, ok := schema["fields"].([]any)
	if !ok { return nil }
	fields := make([]ManualFormField, 0, len(raw))
	for _, item := range raw {
		m, ok := item.(map[string]any); if !ok { continue }
		key, ok := m["key"].(string)
		if !ok || strings.TrimSpace(key) == "" { continue }
		f := ManualFormField{Key: strings.TrimSpace(key), Type: strings.ToLower(strings.TrimSpace(fmt.Sprint(m["type"])))}
		f.Required, _ = m["required"].(bool)
		switch label := m["label"].(type) {
		case string: f.LabelText = label
		case map[string]any:
			f.Label = map[string]string{}
			for k,v := range label { f.Label[k] = fmt.Sprint(v) }
		}
		if placeholder, ok := m["placeholder"].(map[string]any); ok {
			f.Placeholder = map[string]string{}
			for k, v := range placeholder { f.Placeholder[k] = fmt.Sprint(v) }
		}
		f.Regex, _ = m["regex"].(string)
		if n, ok := m["min"].(float64); ok { f.Min = &n }
		if n, ok := m["max"].(float64); ok { f.Max = &n }
		if n, ok := m["max_len"].(float64); ok { limit := int(n); f.MaxLen = &limit }
		if options, ok := m["options"].([]any); ok { f.Options = options }
		if f.Key != "" { fields = append(fields, f) }
	}
	return fields
}

func (b *Bot) purchaseManualFormData(session PurchaseSession, productID uint) map[string]map[string]any {
	values := map[string]any{}
	if strings.TrimSpace(session.ManualFormJSON) != "" { _ = json.Unmarshal([]byte(session.ManualFormJSON), &values) }
	if len(values) == 0 { return nil }
	return map[string]map[string]any{strconv.FormatUint(uint64(productID), 10): values}
}

func (b *Bot) hasActiveManualForm(userID int64) bool {
	var count int
	err := b.db.QueryRow("SELECT COUNT(1) FROM purchase_sessions WHERE telegram_id=? AND manual_form_active=1", userID).Scan(&count)
	return err == nil && count > 0
}

func (b *Bot) activeManualFormSession(userID int64) (PurchaseSession, error) {
	var id int64
	err := b.db.QueryRow("SELECT id FROM purchase_sessions WHERE telegram_id=? AND manual_form_active=1 ORDER BY id DESC LIMIT 1", userID).Scan(&id)
	if err != nil { return PurchaseSession{}, err }
	return b.getPurchaseSession(userID, id)
}

func (b *Bot) cancelManualForm(userID int64) {
	_, _ = b.db.Exec("UPDATE purchase_sessions SET manual_form_active=0, manual_form_json='{}', manual_form_index=0 WHERE telegram_id=? AND manual_form_active=1", userID)
}

func manualFieldLabel(field ManualFormField, lang string) string {
	if value := strings.TrimSpace(field.Label[lang]); value != "" { return value }
	if lang == "zh-TW" {
		if value := strings.TrimSpace(field.Label["zh-CN"]); value != "" { return value }
	}
	if lang == "en-US" {
		if value := strings.TrimSpace(field.Label["en"]); value != "" { return value }
	}
	if value := strings.TrimSpace(field.LabelText); value != "" { return value }
	if value := strings.TrimSpace(field.Label["zh-CN"]); value != "" { return value }
	return field.Key
}

func manualFormOptionalHint(lang string) string {
	switch lang {
	case "zh-TW":
		return "（選填；傳送 - 可略過）"
	case "en-US":
		return "(Optional; send - to skip)"
	default:
		return "（选填；发送 - 可跳过）"
	}
}

func manualOptionLabel(option any, lang string) string {
	switch v := option.(type) {
	case string:
		return v
	case map[string]any:
		if labels, ok := v["label"].(map[string]any); ok {
			if x, ok := labels[lang]; ok && strings.TrimSpace(fmt.Sprint(x)) != "" { return fmt.Sprint(x) }
			if lang == "zh-TW" {
				if x, ok := labels["zh-CN"]; ok && strings.TrimSpace(fmt.Sprint(x)) != "" { return fmt.Sprint(x) }
			}
			if lang == "en-US" {
				if x, ok := labels["en"]; ok && strings.TrimSpace(fmt.Sprint(x)) != "" { return fmt.Sprint(x) }
			}
		}
		if x, ok := v["label"].(string); ok { return x }
		if x, ok := v["value"]; ok { return fmt.Sprint(x) }
	}
	return fmt.Sprint(option)
}

func manualOptionValue(option any) string {
	if m, ok := option.(map[string]any); ok { if v, exists := m["value"]; exists { return fmt.Sprint(v) } }
	if value, ok := option.(string); ok { return value }
	return fmt.Sprint(option)
}

func isManualMultiField(field ManualFormField) bool {
	return field.Type == "checkbox" || field.Type == "multiselect" || field.Type == "multi_select"
}

func (b *Bot) promptManualFormField(ctx context.Context, chatID int64, lang string, sessionID int64, field ManualFormField, index, total int, selected []string) {
	message := fmt.Sprintf("%s (%d/%d)\n%s", localized(lang, "manual_form_prompt"), index+1, total, manualFieldLabel(field, lang))
	if field.Required { message += " *" } else { message += "\n" + manualFormOptionalHint(lang) }
	if placeholder := localizedValue(field.Placeholder, lang); strings.TrimSpace(placeholder) != "" { message += "\n" + placeholder }
	session, _ := b.getPurchaseSessionByID(sessionID)
	current := map[string]any{}
	if session.ManualFormJSON != "" { _ = json.Unmarshal([]byte(session.ManualFormJSON), &current) }
	if value := current[field.Key]; value != nil && !isManualMultiField(field) { message += "\n当前填写：" + fmt.Sprint(value) }
	message += "\n/cancel"
	backRow := []InlineKeyboardButton{{Text: localized(lang, "manual_form_back"), CallbackData: fmt.Sprintf("manual:back:%d", sessionID)}}
	if (field.Type == "select" || field.Type == "radio") && len(field.Options) > 0 {
		rows := [][]InlineKeyboardButton{}
		for i, option := range field.Options {
			label := manualOptionLabel(option, lang)
			if fmt.Sprint(current[field.Key]) == manualOptionValue(option) { label = "☑️ " + label }
			rows = append(rows, []InlineKeyboardButton{{Text: label, CallbackData: fmt.Sprintf("manual:select:%d:%d", sessionID, i)}})
		}
		if index > 0 { rows = append(rows, backRow) }
		_ = b.send(ctx, chatID, message, ReplyMarkup{InlineKeyboard: rows})
		return
	}
	if isManualMultiField(field) && len(field.Options) > 0 {
		if len(selected) == 0 { selected = manualStringSlice(current[field.Key]) }
		rows := [][]InlineKeyboardButton{}
		for i, option := range field.Options {
			value := manualOptionValue(option); mark := "▫️"
			for _, chosen := range selected { if chosen == value { mark = "☑️"; break } }
			rows = append(rows, []InlineKeyboardButton{{Text: mark + " " + manualOptionLabel(option, lang), CallbackData: fmt.Sprintf("manual:toggle:%d:%d", sessionID, i)}})
		}
		rows = append(rows, []InlineKeyboardButton{{Text: localized(lang, "continue_button"), CallbackData: fmt.Sprintf("manual:submit:%d", sessionID)}})
		if index > 0 { rows = append(rows, backRow) }
		_ = b.send(ctx, chatID, message, ReplyMarkup{InlineKeyboard: rows})
		return
	}
	rows := [][]InlineKeyboardButton{}
	if index > 0 { rows = append(rows, backRow) }
	_ = b.send(ctx, chatID, message, ReplyMarkup{InlineKeyboard: rows})
}

func (b *Bot) beginManualForm(ctx context.Context, chatID int64, lang string, userID, sessionID int64, product MallProduct) {
	fields := parseManualFormFields(product.ManualFormSchema)
	if len(fields) == 0 { b.sendText(ctx, chatID, localized(lang, "manual_form_not_supported")); return }
	_, err := b.db.Exec("UPDATE purchase_sessions SET manual_form_json='{}', manual_form_index=0, manual_form_active=1 WHERE id=? AND telegram_id=? AND order_created=0", sessionID, userID)
	if err != nil { log.Printf("start manual form: %v", err); b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	b.promptManualFormField(ctx, chatID, lang, sessionID, fields[0], 0, len(fields), nil)
}

func (b *Bot) getPurchaseSessionByID(sessionID int64) (PurchaseSession, error) {
	var session PurchaseSession
	err := b.db.QueryRow("SELECT id, telegram_id, product_slug, category_id, quantity, sku_id, order_no, payment_id, order_created, manual_form_json, manual_form_index, manual_form_active FROM purchase_sessions WHERE id=?", sessionID).
		Scan(&session.ID, &session.TelegramID, &session.ProductSlug, &session.CategoryID, &session.Quantity, &session.SKUID, &session.OrderNo, &session.PaymentID, &session.OrderCreated, &session.ManualFormJSON, &session.ManualFormIndex, &session.ManualFormActive)
	return session, err
}

func (b *Bot) editManualForm(ctx context.Context, chatID int64, lang string, userID, sessionID int64) {
	session, err := b.getPurchaseSession(userID, sessionID)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "purchase_expired")); return }
	product, err := b.mall.Product(ctx, session.ProductSlug)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	fields := parseManualFormFields(product.ManualFormSchema)
	if len(fields) == 0 { b.sendText(ctx, chatID, localized(lang, "manual_form_not_supported")); return }
	if _, err = b.db.Exec("UPDATE purchase_sessions SET manual_form_index=0, manual_form_active=1 WHERE id=? AND telegram_id=? AND order_created=0", sessionID, userID); err != nil {
		b.sendText(ctx, chatID, localized(lang, "api_error")); return
	}
	b.promptManualFormField(ctx, chatID, lang, sessionID, fields[0], 0, len(fields), nil)
}

func (b *Bot) goBackManualForm(ctx context.Context, chatID int64, lang string, userID, sessionID int64) {
	session, err := b.getPurchaseSession(userID, sessionID)
	if err != nil || session.ManualFormActive == 0 { b.sendText(ctx, chatID, localized(lang, "purchase_expired")); return }
	product, err := b.mall.Product(ctx, session.ProductSlug)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	fields := parseManualFormFields(product.ManualFormSchema)
	if session.ManualFormIndex <= 0 || session.ManualFormIndex >= len(fields) { return }
	previous := session.ManualFormIndex - 1
	if _, err := b.db.Exec("UPDATE purchase_sessions SET manual_form_index=?, manual_form_active=1 WHERE id=? AND telegram_id=?", previous, sessionID, userID); err != nil {
		b.sendText(ctx, chatID, localized(lang, "api_error")); return
	}
	values := map[string]any{}
	_ = json.Unmarshal([]byte(session.ManualFormJSON), &values)
	b.promptManualFormField(ctx, chatID, lang, sessionID, fields[previous], previous, len(fields), manualStringSlice(values[fields[previous].Key]))
}

func (b *Bot) handleManualOption(ctx context.Context, chatID int64, lang string, userID, sessionID int64, optionIndex int, toggle bool) {
	session, err := b.getPurchaseSession(userID, sessionID)
	if err != nil || session.ManualFormActive == 0 { b.sendText(ctx, chatID, localized(lang, "purchase_expired")); return }
	product, err := b.mall.Product(ctx, session.ProductSlug)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	fields := parseManualFormFields(product.ManualFormSchema)
	if session.ManualFormIndex < 0 || session.ManualFormIndex >= len(fields) { return }
	field := fields[session.ManualFormIndex]
	if optionIndex >= len(field.Options) || optionIndex < 0 { return }
	value := manualOptionValue(field.Options[optionIndex])
	values := map[string]any{}
	_ = json.Unmarshal([]byte(session.ManualFormJSON), &values)
	if isManualMultiField(field) && toggle {
		chosen := manualStringSlice(values[field.Key])
		found := false
		for i, item := range chosen { if item == value { chosen = append(chosen[:i], chosen[i+1:]...); found = true; break } }
		if !found { chosen = append(chosen, value) }
		values[field.Key] = chosen
		encoded, _ := json.Marshal(values)
		_, _ = b.db.Exec("UPDATE purchase_sessions SET manual_form_json=? WHERE id=? AND telegram_id=?", string(encoded), sessionID, userID)
		b.promptManualFormField(ctx, chatID, lang, sessionID, field, session.ManualFormIndex, len(fields), chosen)
		return
	}
	values[field.Key] = value
	encoded, _ := json.Marshal(values); next := session.ManualFormIndex + 1
	_, err = b.db.Exec("UPDATE purchase_sessions SET manual_form_json=?, manual_form_index=?, manual_form_active=? WHERE id=? AND telegram_id=?", string(encoded), next, boolToInt(next < len(fields)), sessionID, userID)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	if next < len(fields) { b.promptManualFormField(ctx, chatID, lang, sessionID, fields[next], next, len(fields), nil); return }
	b.sendText(ctx, chatID, localized(lang, "manual_form_done")); b.confirmPurchasePreview(ctx, chatID, lang, userID, sessionID)
}

func (b *Bot) submitManualMultiChoice(ctx context.Context, chatID int64, lang string, userID, sessionID int64) {
	session, err := b.getPurchaseSession(userID, sessionID)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "purchase_expired")); return }
	product, err := b.mall.Product(ctx, session.ProductSlug)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	fields := parseManualFormFields(product.ManualFormSchema)
	if session.ManualFormIndex < 0 || session.ManualFormIndex >= len(fields) { return }
	field := fields[session.ManualFormIndex]
	values := map[string]any{}; _ = json.Unmarshal([]byte(session.ManualFormJSON), &values)
	chosen := manualStringSlice(values[field.Key])
	if field.Required && len(chosen) == 0 {
		b.sendText(ctx, chatID, localized(lang, "manual_form_invalid"))
		b.promptManualFormField(ctx, chatID, lang, sessionID, field, session.ManualFormIndex, len(fields), chosen); return
	}
	values[field.Key] = chosen
	encoded, _ := json.Marshal(values); next := session.ManualFormIndex + 1
	_, err = b.db.Exec("UPDATE purchase_sessions SET manual_form_json=?, manual_form_index=?, manual_form_active=? WHERE id=? AND telegram_id=?", string(encoded), next, boolToInt(next < len(fields)), sessionID, userID)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	if next < len(fields) { b.promptManualFormField(ctx, chatID, lang, sessionID, fields[next], next, len(fields), nil); return }
	b.sendText(ctx, chatID, localized(lang, "manual_form_done")); b.confirmPurchasePreview(ctx, chatID, lang, userID, sessionID)
}

func (b *Bot) receiveManualFormAnswer(ctx context.Context, chatID, userID int64, lang, answer string) {
	session, err := b.activeManualFormSession(userID)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "purchase_expired")); return }
	product, err := b.mall.Product(ctx, session.ProductSlug)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	fields := parseManualFormFields(product.ManualFormSchema)
	if session.ManualFormIndex < 0 || session.ManualFormIndex >= len(fields) {
		b.cancelManualForm(userID); b.sendText(ctx, chatID, localized(lang, "purchase_expired")); return
	}
	field := fields[session.ManualFormIndex]
	value := strings.TrimSpace(answer)
	if value == "-" && !field.Required { value = "" }
	if value == "" && field.Required { b.sendText(ctx, chatID, localized(lang, "manual_form_invalid")); b.promptManualFormField(ctx, chatID, lang, session.ID, field, session.ManualFormIndex, len(fields), nil); return }
	if !validateManualFieldValue(field, value) {
		b.sendText(ctx, chatID, localized(lang, "manual_form_invalid"))
		b.promptManualFormField(ctx, chatID, lang, session.ID, field, session.ManualFormIndex, len(fields), nil)
		return
	}
	values := map[string]any{}
	if strings.TrimSpace(session.ManualFormJSON) != "" { _ = json.Unmarshal([]byte(session.ManualFormJSON), &values) }
	if field.Type == "number" {
		n, _ := strconv.ParseFloat(value, 64)
		values[field.Key] = n
	} else {
		values[field.Key] = value
	}
	encoded, err := json.Marshal(values)
	if err != nil { b.sendText(ctx, chatID, localized(lang, "api_error")); return }
	next := session.ManualFormIndex + 1
	if _, err = b.db.Exec("UPDATE purchase_sessions SET manual_form_json=?, manual_form_index=?, manual_form_active=? WHERE id=? AND telegram_id=?", string(encoded), next, boolToInt(next < len(fields)), session.ID, userID); err != nil {
		log.Printf("save manual form: %v", err); b.sendText(ctx, chatID, localized(lang, "api_error")); return
	}
	if next < len(fields) { b.promptManualFormField(ctx, chatID, lang, session.ID, fields[next], next, len(fields), nil); return }
	b.sendText(ctx, chatID, localized(lang, "manual_form_done"))
	b.confirmPurchasePreview(ctx, chatID, lang, userID, session.ID)
}

func manualStringSlice(value any) []string {
	result := []string{}
	switch items := value.(type) {
	case []any:
		for _, item := range items { result = append(result, fmt.Sprint(item)) }
	case []string:
		result = append(result, items...)
	}
	return result
}

func compileManualRegex(raw string) (*regexp.Regexp, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "/") {
		last := -1
		for i := len(raw)-1; i > 0; i-- {
			if raw[i] != '/' { continue }
			slashes := 0
			for j := i-1; j >= 0 && raw[j] == '\\'; j-- { slashes++ }
			if slashes%2 == 0 { last = i; break }
		}
		if last > 0 {
			pattern, flags := raw[1:last], raw[last+1:]
			prefix := ""
			for _, flag := range flags {
				switch flag {
				case 'i': prefix += "(?i)"
				case 'm': prefix += "(?m)"
				case 's': prefix += "(?s)"
				case 'g', 'u', 'y':
				default: return nil, fmt.Errorf("unsupported regex flag")
				}
			}
			return regexp.Compile(prefix + pattern)
		}
	}
	return regexp.Compile(raw)
}

func validateManualFieldValue(field ManualFormField, value string) bool {
	value = strings.TrimSpace(value)
	if value == "" { return !field.Required }
	if field.MaxLen != nil && (field.Type == "text" || field.Type == "textarea" || field.Type == "phone" || field.Type == "email") && utf8.RuneCountInString(value) > *field.MaxLen { return false }
	switch field.Type {
	case "email":
		addr, err := mail.ParseAddress(value)
		if err != nil || addr.Address != value { return false }
	case "phone":
		if !regexp.MustCompile(`^\+?[0-9\-()\s]{6,20}$`).MatchString(value) { return false }
	case "number":
		n, err := strconv.ParseFloat(value, 64)
		if err != nil { return false }
		if field.Min != nil && n < *field.Min { return false }
		if field.Max != nil && n > *field.Max { return false }
	case "select", "radio":
		valid := false
		for _, option := range field.Options { if value == manualOptionValue(option) { valid = true; break } }
		if !valid { return false }
	}
	if field.Regex != "" {
		re, err := compileManualRegex(field.Regex)
		if err != nil || !re.MatchString(value) { return false }
	}
	return true
}

func boolToInt(value bool) int { if value { return 1 }; return 0 }

func (b *Bot) createProductOrder(ctx context.Context, chatID int64, lang string, userID, sessionID int64, channelID uint) {
	session,err:=b.getPurchaseSession(userID,sessionID);if err!=nil{b.sendText(ctx,chatID,localized(lang,"purchase_expired"));return}
	if session.OrderCreated!=0{b.checkProductOrder(ctx,chatID,lang,userID,sessionID);return}
	res,err:=b.db.Exec("UPDATE purchase_sessions SET order_created=1 WHERE id=? AND telegram_id=? AND order_created=0",sessionID,userID);if err!=nil{b.sendText(ctx,chatID,localized(lang,"api_error"));return}
	changed,_:=res.RowsAffected();if changed==0{b.sendText(ctx,chatID,localized(lang,"order_creation_in_progress"));return}
	product,err:=b.mall.Product(ctx,session.ProductSlug);if err!=nil{_,_=b.db.Exec("UPDATE purchase_sessions SET order_created=0 WHERE id=? AND telegram_id=?",sessionID,userID);b.sendText(ctx,chatID,localized(lang,"api_error"));return}
	if product.FulfillmentType=="manual" && hasManualFormFields(product.ManualFormSchema) && (strings.TrimSpace(session.ManualFormJSON)=="" || strings.TrimSpace(session.ManualFormJSON)=="{}") {
		_,_=b.db.Exec("UPDATE purchase_sessions SET order_created=0 WHERE id=? AND telegram_id=?",sessionID,userID)
		b.beginManualForm(ctx,chatID,lang,userID,sessionID,product)
		return
	}
	result,err:=b.mall.CreateOrderAndPay(ctx,b.getMallToken(userID),b.purchaseItems(session,product),channelID,true,b.purchaseManualFormData(session,product.ID),b.getAffiliateAttribution(userID))
	if err!=nil{log.Printf("create product order: %v",err);if isStockConstraintError(err)||channelID==0{_,_=b.db.Exec("UPDATE purchase_sessions SET order_created=0 WHERE id=? AND telegram_id=?",sessionID,userID)};if isStockConstraintError(err){b.sendText(ctx,chatID,localized(lang,"sold_out"))}else if channelID==0{b.sendText(ctx,chatID,localized(lang,"wallet_payment_unavailable"))}else{b.sendText(ctx,chatID,localized(lang,"order_create_failed_check_orders"))};return}
	_,_=b.db.Exec("UPDATE purchase_sessions SET order_no=?,payment_id=?,payment_expires_at=?,payment_chat_id=?,payment_reminder_stage=0,payment_last_status='pending_payment',manual_delivery=? WHERE id=? AND telegram_id=?",result.OrderNo,result.PaymentID,result.ExpiresAt,chatID,boolToInt(product.FulfillmentType=="manual"),sessionID,userID)
	if result.OrderNo==""{b.sendText(ctx,chatID,localized(lang,"order_create_failed"));return}
	message:=fmt.Sprintf("%s\n\n%s: %s",localized(lang,"order_created"),localized(lang,"order_number"),result.OrderNo)
	if result.OrderPaid{message+="\n"+localized(lang,"order_paid")}
	if result.OnlinePayAmount!=""{message+=fmt.Sprintf("\n%s: %s",localized(lang,"online_pay_amount"),result.OnlinePayAmount)}
	if result.ExpiresAt!=""{message+=fmt.Sprintf("\n%s: %s",localized(lang,"payment_expires_at"),result.ExpiresAt)}
	if result.WalletPaidAmount!=""{message+=fmt.Sprintf("\n%s: %s",localized(lang,"wallet_paid_amount"),result.WalletPaidAmount)}
	if result.PaymentError!=""{message+="\n"+localized(lang,"payment_pending")}
	if result.PayURL!=""{message+="\n"+localized(lang,"payment_link")+": "+result.PayURL}
	if result.WalletAddress!=""{message+="\n"+localized(lang,"wallet_address")+": "+result.WalletAddress}
	if result.ChainAmount!=""{message+="\n"+localized(lang,"chain_amount")+": "+result.ChainAmount}
	if result.Chain!=""{message+="\nChain: "+result.Chain}
	rows:=[][]InlineKeyboardButton{}
	if result.PayURL!=""{rows=append(rows,[]InlineKeyboardButton{{Text:localized(lang,"open_payment"),URL:result.PayURL}})}
	rows=append(rows,[]InlineKeyboardButton{{Text:localized(lang,"check_payment"),CallbackData:fmt.Sprintf("purchase:check:%d",sessionID)}})
	rows=append(rows,[]InlineKeyboardButton{{Text: buttonText(lang, "cancel_order"),CallbackData:fmt.Sprintf("purchase:cancel:%d",sessionID)}})
	rows=append(rows,[]InlineKeyboardButton{{Text:localized(lang,"orders"),CallbackData:"menu:orders"}})
	var paymentMessageID int
	if result.QRCode!="" { paymentMessageID,_=b.sendPaymentQR(ctx,chatID,result.QRCode,message,ReplyMarkup{InlineKeyboard:rows}) } else { paymentMessageID,_=b.sendTracked(ctx,chatID,message,ReplyMarkup{InlineKeyboard:rows}) }
	if paymentMessageID>0 { _,_=b.db.Exec("UPDATE purchase_sessions SET payment_message_id=? WHERE id=? AND telegram_id=?",paymentMessageID,sessionID,userID) }
	if result.OrderPaid { b.checkProductOrder(ctx,chatID,lang,userID,sessionID) }
}
func (b *Bot) checkProductOrder(ctx context.Context, chatID int64, lang string, userID, sessionID int64) {
	session,err:=b.getPurchaseSession(userID,sessionID);if err!=nil{b.sendText(ctx,chatID,localized(lang,"purchase_expired"));return}
	if session.OrderNo==""{b.sendText(ctx,chatID,localized(lang,"order_no_payment_info"));return}
	if session.PaymentID>0{if err:=b.mall.CaptureOrderPayment(ctx,b.getMallToken(userID),session.PaymentID);err!=nil{log.Printf("capture order payment: %v",err)}}
	order,err:=b.mall.OrderDetail(ctx,b.getMallToken(userID),session.OrderNo);if err!=nil{log.Printf("fetch order detail: %v",err);b.sendText(ctx,chatID,localized(lang,"api_error"));return}
	if order.Status!="pending_payment" { var paymentMessageID int; _=b.db.QueryRow("SELECT payment_message_id FROM purchase_sessions WHERE id=?",sessionID).Scan(&paymentMessageID); b.deleteMessage(ctx,chatID,paymentMessageID); _,_=b.db.Exec("UPDATE purchase_sessions SET payment_message_id=0 WHERE id=?",sessionID) }
	message:=fmt.Sprintf("%s\n\n%s: %s\n%s: %s\n%s: %s %s",localized(lang,"order_status_updated"),localized(lang,"order_number"),order.OrderNo,localized(lang,"order_status"),order.Status,localized(lang,"total_amount"),order.TotalAmount,order.Currency)
	sections := collectOrderDeliveries(order,lang)
	var manualDelivery int
	_ = b.db.QueryRow("SELECT manual_delivery FROM purchase_sessions WHERE id=?", sessionID).Scan(&manualDelivery)
	if manualDelivery == 1 && !manualDeliveryResultReady(order) { sections = nil }
	rows := [][]InlineKeyboardButton{}
	if order.Status == "pending_payment" {
		rows = append(rows, []InlineKeyboardButton{{Text: localized(lang, "retry_payment"), CallbackData: fmt.Sprintf("purchase:retry:%d", sessionID)}})
		rows = append(rows, []InlineKeyboardButton{{Text: buttonText(lang, "cancel_order"), CallbackData: fmt.Sprintf("purchase:cancel:%d", sessionID)}})
	}
	rows = append(rows, []InlineKeyboardButton{{Text: localized(lang, "orders"), CallbackData: "menu:orders"}, {Text: buttonText(lang, "back_home"), CallbackData: "menu:home"}})
	markup:=ReplyMarkup{InlineKeyboard:rows}
	if len(sections)>0 {
		if err:=b.sendDeliveryResult(ctx,chatID,lang,order.OrderNo,sections,markup);err==nil { _,_=b.db.Exec("UPDATE purchase_sessions SET delivery_notified=1 WHERE id=?",sessionID) } else { log.Printf("send order delivery result: %v",err) }
	} else { _ = b.send(ctx, chatID, message, markup) }
}

func (b *Bot) cancelProductOrder(ctx context.Context, chatID int64, lang string, userID, sessionID int64) {
	session,err:=b.getPurchaseSession(userID,sessionID);if err!=nil||session.OrderNo==""{b.sendText(ctx,chatID,localized(lang,"purchase_expired"));return}
	order,err:=b.mall.CancelOrder(ctx,b.getMallToken(userID),session.OrderNo)
	if err!=nil{log.Printf("cancel order %s: %v",session.OrderNo,err);b.sendText(ctx,chatID,localized(lang,"cancel_order_failed"));return}
	if order.Status=="canceled"{var msgID int;_ = b.db.QueryRow("SELECT payment_message_id FROM purchase_sessions WHERE id=?",sessionID).Scan(&msgID);b.deleteMessage(ctx,chatID,msgID);_,_=b.db.Exec("UPDATE purchase_sessions SET payment_message_id=0,payment_last_status='canceled' WHERE id=?",sessionID)}
	b.checkProductOrder(ctx,chatID,lang,userID,sessionID)
}

func (b *Bot) showOrderRetryChannels(ctx context.Context, chatID int64, lang string, userID, sessionID int64) {
	session, err := b.getPurchaseSession(userID, sessionID)
	if err != nil || session.OrderNo == "" {
		b.sendText(ctx, chatID, localized(lang, "purchase_expired"))
		return
	}
	token := b.getMallToken(userID)
	if token == "" {
		b.sendText(ctx, chatID, localized(lang, "orders_login_required"))
		return
	}
	order, err := b.mall.OrderDetail(ctx, token, session.OrderNo)
	if err != nil {
		log.Printf("load order for retry: %v", err)
		b.sendText(ctx, chatID, localized(lang, "api_error"))
		return
	}
	if order.Status != "pending_payment" {
		b.sendText(ctx, chatID, localized(lang, "retry_payment_unavailable"))
		b.checkProductOrder(ctx, chatID, lang, userID, sessionID)
		return
	}
	product, err := b.mall.Product(ctx, session.ProductSlug)
	if err != nil {
		b.sendText(ctx, chatID, localized(lang, "api_error"))
		return
	}
	channels, err := b.mall.OrderPaymentChannels(ctx, token, order.TotalAmount, b.purchaseItems(session, product))
	if err != nil {
		log.Printf("load retry payment channels: %v", err)
		b.sendText(ctx, chatID, localized(lang, "api_error"))
		return
	}
	rows := [][]InlineKeyboardButton{}
	for _, channel := range channels {
		if channel.ID == 0 { continue }
		name := strings.TrimSpace(channel.Name)
		if name == "" { name = channel.ProviderType + "/" + channel.ChannelType }
		rows = append(rows, []InlineKeyboardButton{{Text: name, CallbackData: fmt.Sprintf("purchase:retrychannel:%d:%d", sessionID, channel.ID)}})
	}
	rows = append(rows, []InlineKeyboardButton{{Text: localized(lang, "check_payment"), CallbackData: fmt.Sprintf("purchase:check:%d", sessionID)}})
	if len(channels) == 0 {
		b.sendText(ctx, chatID, localized(lang, "retry_payment_unavailable"))
		return
	}
	_ = b.send(ctx, chatID, localized(lang, "retry_choose_channel"), ReplyMarkup{InlineKeyboard: rows})
}

func (b *Bot) retryProductPayment(ctx context.Context, chatID int64, lang string, userID, sessionID int64, channelID uint) {
	session, err := b.getPurchaseSession(userID, sessionID)
	if err != nil || session.OrderNo == "" {
		b.sendText(ctx, chatID, localized(lang, "purchase_expired"))
		return
	}
	token := b.getMallToken(userID)
	order, err := b.mall.OrderDetail(ctx, token, session.OrderNo)
	if err != nil {
		b.sendText(ctx, chatID, localized(lang, "api_error"))
		return
	}
	if order.Status != "pending_payment" {
		b.sendText(ctx, chatID, localized(lang, "retry_payment_unavailable"))
		b.checkProductOrder(ctx, chatID, lang, userID, sessionID)
		return
	}
	launch, err := b.mall.CreatePayment(ctx, token, session.OrderNo, channelID)
	if err != nil {
		log.Printf("retry order payment: %v", err)
		b.sendText(ctx, chatID, localized(lang, "retry_payment_failed"))
		return
	}
	if launch.PaymentID > 0 {
		_, _ = b.db.Exec("UPDATE purchase_sessions SET payment_id=?,payment_expires_at=?,payment_chat_id=?,payment_reminder_stage=0,payment_last_status='pending_payment' WHERE id=? AND telegram_id=?", launch.PaymentID, launch.ExpiresAt, chatID, sessionID, userID)
	}
	message := localized(lang, "retry_payment_created")
	if launch.WalletAddress!="" { message += "\n"+localized(lang,"wallet_address")+": "+launch.WalletAddress }
	if launch.ChainAmount!="" { message += "\n"+localized(lang,"chain_amount")+": "+launch.ChainAmount }
	if launch.Chain!="" { message += "\nChain: "+launch.Chain }
	if launch.ExpiresAt != "" { message += "\n" + localized(lang, "payment_expires_at") + ": " + launch.ExpiresAt }
	rows := [][]InlineKeyboardButton{}
	if launch.PayURL != "" { rows = append(rows, []InlineKeyboardButton{{Text: localized(lang, "open_payment"), URL: launch.PayURL}}) }
	rows = append(rows, []InlineKeyboardButton{{Text: localized(lang, "check_payment"), CallbackData: fmt.Sprintf("purchase:check:%d", sessionID)}})
	rows = append(rows, []InlineKeyboardButton{{Text: buttonText(lang, "cancel_order"),CallbackData:fmt.Sprintf("purchase:cancel:%d",sessionID)}})
	var messageID int
	if launch.QRCode!="" { messageID,_=b.sendPaymentQR(ctx,chatID,launch.QRCode,message,ReplyMarkup{InlineKeyboard:rows}) } else { messageID,_=b.sendTracked(ctx,chatID,message,ReplyMarkup{InlineKeyboard:rows}) }
	if messageID>0 { _,_=b.db.Exec("UPDATE purchase_sessions SET payment_message_id=? WHERE id=? AND telegram_id=?",messageID,sessionID,userID) }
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

func normalizeCoverURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid cover URL: %w", err)
	}
	if parsed.IsAbs() {
		if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return "", fmt.Errorf("cover URL must be an absolute HTTP or HTTPS URL")
		}
		return parsed.String(), nil
	}
	base, err := url.Parse(strings.TrimRight(strings.TrimSpace(os.Getenv("MALL_BASE_URL")), "/") + "/")
	if err != nil || base.Scheme == "" || base.Host == "" {
		return "", fmt.Errorf("cannot resolve relative cover URL: MALL_BASE_URL is not a valid absolute URL")
	}
	return base.ResolveReference(parsed).String(), nil
}


type configuredMenuItem struct {
	Key string `json:"key"`
	Enabled bool `json:"enabled"`
	Order int `json:"order"`
	Label map[string]string `json:"label"`
	Action struct {
		Type string `json:"type"`
		Value string `json:"value"`
	} `json:"action"`
}

func (b *Bot) homeMenuMarkup(lang string) ReplyMarkup {
	// The backend menu is the sole source of truth. Never add local fallback buttons.
	if b.channel == nil {
		return ReplyMarkup{}
	}
	cfg, _ := b.channel.Snapshot()
	if !cfg.Enabled || len(cfg.Menu) == 0 {
		log.Printf("admin menu unavailable: channel_enabled=%t menu_empty=%t", cfg.Enabled, len(cfg.Menu) == 0)
		return ReplyMarkup{}
	}
	var raw struct {
		Items []configuredMenuItem `json:"items"`
	}
	if err := json.Unmarshal(cfg.Menu, &raw); err != nil {
		log.Printf("parse admin menu config: %v", err)
		return ReplyMarkup{}
	}
	sort.SliceStable(raw.Items, func(i, j int) bool { return raw.Items[i].Order < raw.Items[j].Order })
	buttons := make([]InlineKeyboardButton, 0, len(raw.Items))
	for _, item := range raw.Items {
		if !item.Enabled {
			continue
		}
		label := localizedChannelText(item.Label, lang, "")
		if label == "" {
			log.Printf("skip admin menu item key=%q: no label for locale %s", item.Key, lang)
			continue
		}
		actionType := strings.ToLower(strings.TrimSpace(item.Action.Type))
		actionType = strings.ReplaceAll(actionType, "-", "_")
		value := strings.TrimSpace(item.Action.Value)
		button := InlineKeyboardButton{Text: label}
		switch actionType {
		case "url", "web", "link":
			if value == "" { log.Printf("skip admin menu item key=%q: empty URL", item.Key); continue }
			button.URL = value
		case "mini_app", "miniapp", "web_app", "webapp", "telegram_web_app", "builtin":
			if actionType == "builtin" {
				switch strings.ToLower(strings.TrimSpace(item.Key)) {
				case "mini_app", "miniapp":
					value = strings.TrimSpace(cfg.TelegramAuth.MiniAppURL)
					if value == "" { log.Printf("skip admin menu item key=%q: backend telegram_auth.mini_app_url is empty", item.Key); continue }
					button.WebApp = &WebAppInfo{URL: value}
				default:
					value = menuCallbackForKey(item.Key)
					if value == "" { log.Printf("skip admin menu item key=%q: unsupported builtin key", item.Key); continue }
					button.CallbackData = value
				}
				buttons = append(buttons, button)
				continue
			}
			if value == "" { value = strings.TrimSpace(cfg.TelegramAuth.MiniAppURL) }
			if value == "" { log.Printf("skip admin menu item key=%q: action URL and backend telegram_auth.mini_app_url are empty", item.Key); continue }
			button.WebApp = &WebAppInfo{URL: value}
		case "callback", "callback_data", "internal", "bot_command", "command":
			if mapped := menuCallbackForKey(value); mapped != "" {
				value = mapped
			}
			if value == "" { value = menuCallbackForKey(item.Key) }
			if value == "" || len(value) > 64 {
				log.Printf("skip admin menu item key=%q: unsupported callback action/value %q", item.Key, value)
				continue
			}
			button.CallbackData = value
		default:
			// Some admin versions specify only the menu key and omit action.type.
			value = menuCallbackForKey(item.Key)
			if value == "" {
				log.Printf("skip admin menu item key=%q: unsupported action type %q", item.Key, actionType)
				continue
			}
			button.CallbackData = value
		}
		buttons = append(buttons, button)
	}
	log.Printf("admin menu applied: configured=%d visible=%d locale=%s", len(raw.Items), len(buttons), lang)
	rows := make([][]InlineKeyboardButton, 0, (len(buttons)+1)/2)
	for i := 0; i < len(buttons); i += 2 {
		row := []InlineKeyboardButton{buttons[i]}
		if i+1 < len(buttons) {
			row = append(row, buttons[i+1])
		}
		rows = append(rows, row)
	}
	return ReplyMarkup{InlineKeyboard: rows}
}

func menuCallbackForKey(key string) string {
	normalized := strings.ToLower(strings.TrimSpace(key))
	normalized = strings.NewReplacer("-", "_", " ", "_", ".", "_").Replace(normalized)
	switch normalized {
	case "products", "product", "goods", "shop", "shopping", "start_shopping", "shopping_start", "product_list", "goods_list", "shop_home":
		return "menu:products"
	case "orders", "order", "my_orders", "order_list":
		return "menu:orders"
	case "wallet", "my_wallet", "balance":
		return "menu:wallet"
	case "affiliate", "promotion", "referral":
		return "menu:affiliate"
	case "giftcard", "gift_card", "redeem_gift_card":
		return "menu:giftcard"
	case "language", "switch_language", "change_language":
		return "menu:language"
	case "help", "help_center", "support", "customer_service", "contact_support":
		return "menu:help"
	case "home", "index":
		return "menu:home"
	default:
		return ""
	}
}

func (b *Bot) sendHelpCenter(ctx context.Context, chatID int64, lang string) {
	if b.channel == nil {
		b.sendText(ctx, chatID, localized(lang, "help"))
		return
	}
	cfg, _ := b.channel.Snapshot()
	if !cfg.Enabled || !cfg.Help.Enabled {
		b.sendText(ctx, chatID, localized(lang, "help"))
		return
	}

	parts := []string{}
	if title := strings.TrimSpace(cfg.Help.Title.Text(lang)); title != "" { parts = append(parts, title) }
	if intro := strings.TrimSpace(cfg.Help.Intro.Text(lang)); intro != "" { parts = append(parts, intro) }
	if hint := strings.TrimSpace(cfg.Help.CenterHint.Text(lang)); hint != "" { parts = append(parts, hint) }
	if len(parts) == 0 { parts = append(parts, "❓ 帮助中心") }

	items := cfg.Help.Items
	sort.SliceStable(items, func(i, j int) bool { return items[i].Order < items[j].Order })
	markup := ReplyMarkup{}
	row := []InlineKeyboardButton{}
	for _, item := range items {
		if !item.Enabled { continue }
		key := strings.TrimSpace(item.Key)
		label := strings.TrimSpace(item.Title.Text(lang))
		if key == "" || label == "" || len("help:item:"+key) > 64 { continue }
		row = append(row, InlineKeyboardButton{Text: label, CallbackData: "help:item:"+key})
		if len(row) == 2 { markup.InlineKeyboard = append(markup.InlineKeyboard, row); row = []InlineKeyboardButton{} }
	}
	if len(row) > 0 { markup.InlineKeyboard = append(markup.InlineKeyboard, row) }
	markup.InlineKeyboard = append(markup.InlineKeyboard, []InlineKeyboardButton{{Text: buttonText(lang, "back_home"), CallbackData: "help:home"}})
	if err := b.send(ctx, chatID, strings.Join(parts, "\n\n"), markup); err != nil { log.Printf("send help center: %v", err) }
}

func (b *Bot) sendHelpItem(ctx context.Context, chatID int64, lang, key string) {
	if b.channel == nil { b.sendHelpCenter(ctx, chatID, lang); return }
	cfg, _ := b.channel.Snapshot()
	if !cfg.Enabled || !cfg.Help.Enabled { b.sendHelpCenter(ctx, chatID, lang); return }
	for _, item := range cfg.Help.Items {
		if !item.Enabled || strings.TrimSpace(item.Key) != key { continue }
		title := strings.TrimSpace(item.Title.Text(lang))
		body := strings.TrimSpace(item.Content.Text(lang))
		if title == "" { title = strings.TrimSpace(item.Summary.Text(lang)) }
		if title == "" { title = "❓ 帮助中心" }
		message := title
		if body != "" { message += "\n\n" + body }
		markup := ReplyMarkup{}
		if item.ShowSupportLink {
			if url := strings.TrimSpace(cfg.Basic.SupportURL); url != "" {
				markup.InlineKeyboard = append(markup.InlineKeyboard, []InlineKeyboardButton{{Text: buttonText(lang, "contact_support"), URL: url}})
			} else if hint := strings.TrimSpace(cfg.Help.SupportHint.Text(lang)); hint != "" {
				message += "\n\n" + hint
			} else {
				message += "\n\n当前还没有配置客服链接，请稍后再试。"
			}
		}
		markup.InlineKeyboard = append(markup.InlineKeyboard, []InlineKeyboardButton{
			{Text: buttonText(lang, "back_help"), CallbackData: "menu:help"},
			{Text: buttonText(lang, "back_home"), CallbackData: "help:home"},
		})
		if err := b.send(ctx, chatID, message, markup); err != nil { log.Printf("send help item %q: %v", key, err) }
		return
	}
	b.sendHelpCenter(ctx, chatID, lang)
}

func (b *Bot) sendHome(ctx context.Context, chatID int64, lang string, user User) {
	name := strings.TrimSpace(user.FirstName)
	if name == "" { name = user.Username }
	if name == "" { name = "用户" }
	stats := b.getUserStats(user.ID)
	profile, completedOrders, synced := b.syncMallUser(ctx, user)
	if !synced && b.hasInviteTicket(user.ID) {
		_ = b.send(ctx,chatID,localized(lang,"invite_required_prompt"),ReplyMarkup{})
		return
	}
	balanceDisplay := "—"
	if synced {
		if amount, err := strconv.ParseFloat(profile.TotalSpent, 64); err == nil { stats.TotalSpent = amount }
		stats.CompletedOrders = completedOrders
		if account, err := b.mall.Wallet(ctx, b.getMallToken(user.ID)); err == nil {
			balanceDisplay = account.Balance
		}
	}
	currency := envOr("CURRENCY_SYMBOL", "¥")
	shopName := envOr("SHOP_NAME", "✨ Demo机器人")
	description := strings.TrimSpace(os.Getenv("SHOP_DESCRIPTION"))
	coverURL := strings.TrimSpace(os.Getenv("SHOP_COVER_URL"))
	welcomeMessage := localized(lang, "greeting")
	channelDisplayNameSet := false
	if b.channel != nil {
		channelConfig, _ := b.channel.Snapshot()
		if channelConfig.Enabled {
			if value := strings.TrimSpace(channelConfig.Basic.DisplayName); value != "" { shopName = value; channelDisplayNameSet = true }
			if value := localizedChannelText(channelConfig.Basic.Description, lang, ""); value != "" { description = value }
			if value := strings.TrimSpace(channelConfig.Basic.CoverURL); value != "" { coverURL = value }
			if channelConfig.Welcome.Enabled {
				if value := localizedChannelText(channelConfig.Welcome.Message, lang, ""); value != "" { welcomeMessage = value }
			}
		}
	}
	if b.mall != nil {
		if site, err := b.mall.SiteConfig(ctx); err == nil {
			if strings.TrimSpace(os.Getenv("SHOP_NAME")) == "" && !channelDisplayNameSet && site.SiteName != "" {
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
	intro := shopName
	if description != "" {
		intro += "\n\n" + description
	}
	text := fmt.Sprintf("%s\n\n👋 %s\n\n👤 ID: %d\n💰 %s: %s%s\n📦 %s: %d\n💳 %s: %s%.2f\n\n👇 %s",
		intro, welcomeMessage, user.ID, localized(lang, "balance"), currency, balanceDisplay,
		localized(lang, "completed_orders"), stats.CompletedOrders, localized(lang, "total_spent"), currency, stats.TotalSpent,
		localized(lang, "choose_action"))
	text = strings.ReplaceAll(text, "{name}", name)
	markup := b.homeMenuMarkup(lang)
	if cover := coverURL; cover != "" {
		absoluteCover, err := normalizeCoverURL(cover)
		if err != nil {
			log.Printf("send cover: %v", err)
		} else if err := b.sendPhotoCaption(ctx, chatID, absoluteCover, text, markup); err != nil {
			log.Printf("send home photo with caption: %v", err)
			if fallbackErr := b.send(ctx, chatID, text, markup); fallbackErr != nil {
				log.Printf("send home fallback: %v", fallbackErr)
			}
		} else {
			return
		}
	}
	if err := b.send(ctx, chatID, text, markup); err != nil { log.Printf("send home: %v", err) }
}

func (b *Bot) sendPhotoCaption(ctx context.Context, chatID int64, photo, caption string, markup ReplyMarkup) error {
	if messageID := callbackMessageID(ctx); messageID > 0 {
		if len([]rune(caption)) > 1024 { caption = string([]rune(caption)[:1023]) + "…" }
		return b.api(ctx, "editMessageCaption", map[string]any{"chat_id": chatID, "message_id": messageID, "caption": caption, "reply_markup": markup}, nil)
	}
	// Telegram photo captions are limited to 1024 characters.
	runes := []rune(caption)
	if len(runes) > 1024 {
		caption = string(runes[:1023]) + "…"
	}
	payload := map[string]any{
		"chat_id": chatID,
		"photo": photo,
		"caption": caption,
	}
	if len(markup.InlineKeyboard) > 0 {
		payload["reply_markup"] = markup
	}
	return b.api(ctx, "sendPhoto", payload, nil)
}

func (b *Bot) sendText(ctx context.Context, chatID int64, text string) {
	if err := b.send(ctx, chatID, text, ReplyMarkup{}); err != nil {
		log.Printf("send message: %v", err)
	}
}

func (b *Bot) send(ctx context.Context, chatID int64, text string, markup ReplyMarkup) error {
	return b.sendWithParseMode(ctx, chatID, text, markup, "")
}

func (b *Bot) sendWithParseMode(ctx context.Context, chatID int64, text string, markup ReplyMarkup, parseMode string) error {
	if messageID := callbackMessageID(ctx); messageID > 0 {
		payload := map[string]any{"chat_id": chatID, "message_id": messageID, "text": text, "reply_markup": markup}
		if parseMode != "" { payload["parse_mode"] = parseMode }
		if err := b.api(ctx, "editMessageText", payload, nil); err != nil {
			// The home screen may be a photo with a caption rather than a text message.
			if strings.Contains(strings.ToLower(err.Error()), "there is no text in the message to edit") {
				captionPayload := map[string]any{"chat_id": chatID, "message_id": messageID, "caption": text, "reply_markup": markup}
				if parseMode != "" { captionPayload["parse_mode"] = parseMode }
				return b.api(ctx, "editMessageCaption", captionPayload, nil)
			}
			return err
		}
		return nil
	}
	payload := map[string]any{"chat_id": chatID, "text": text}
	if parseMode != "" { payload["parse_mode"] = parseMode }
	if len(markup.InlineKeyboard) > 0 { payload["reply_markup"] = markup }
	return b.api(ctx, "sendMessage", payload, nil)
}
func (b *Bot) sendTracked(ctx context.Context, chatID int64, text string, markup ReplyMarkup) (int, error) {
	payload := map[string]any{"chat_id": chatID, "text": text}
	if len(markup.InlineKeyboard) > 0 { payload["reply_markup"] = markup }
	var sent Message
	if err := b.api(ctx, "sendMessage", payload, &sent); err != nil { return 0, err }
	return sent.MessageID, nil
}
func (b *Bot) deleteMessage(ctx context.Context, chatID int64, messageID int) {
	if messageID > 0 { if err := b.api(ctx, "deleteMessage", map[string]any{"chat_id":chatID,"message_id":messageID}, nil); err != nil { log.Printf("delete payment message %d: %v",messageID,err) } }
}
func (b *Bot) sendTextFile(ctx context.Context, chatID int64, filename, content string) error {
	var body bytes.Buffer
	writer:=multipart.NewWriter(&body)
	if err:=writer.WriteField("chat_id",strconv.FormatInt(chatID,10));err!=nil{return err}
	part,err:=writer.CreateFormFile("document",filename);if err!=nil{return err}
	if _,err=io.WriteString(part,content);err!=nil{return err}
	if err=writer.Close();err!=nil{return err}
	req,err:=http.NewRequestWithContext(ctx,http.MethodPost,telegramAPI+b.token+"/sendDocument",&body);if err!=nil{return err}
	req.Header.Set("Content-Type",writer.FormDataContentType())
	resp,err:=b.http.Do(req);if err!=nil{return err};defer resp.Body.Close()
	var result TelegramResponse[json.RawMessage]
	if err:=json.NewDecoder(resp.Body).Decode(&result);err!=nil{return err}
	if !result.OK{return fmt.Errorf("Telegram sendDocument: %s",result.Desc)}
	return nil
}

func (b *Bot) sendDeliveryResult(ctx context.Context, chatID int64, lang, orderNo string, sections []string, markup ReplyMarkup) error {
	content:=strings.Join(sections,"\n\n")
	if len(content)<=3500 {
		message:=fmt.Sprintf("✅ %s\n\n%s: %s\n\n%s",localized(lang,"delivery_completed"),localized(lang,"order_number"),orderNo,content)
		return b.send(ctx,chatID,message,markup)
	}
	message:=fmt.Sprintf("✅ %s\n\n%s: %s\n\n%s",localized(lang,"delivery_completed"),localized(lang,"order_number"),orderNo,localized(lang,"delivery_file_attached"))
	if err:=b.send(ctx,chatID,message,markup);err!=nil{return err}
	return b.sendTextFile(ctx,chatID,"delivery-"+orderNo+".txt",content)
}

func (b *Bot) sendPhotoBytes(ctx context.Context, chatID int64, data []byte, caption string, markup ReplyMarkup) (int,error) {
	var body bytes.Buffer
	writer:=multipart.NewWriter(&body)
	_ = writer.WriteField("chat_id",strconv.FormatInt(chatID,10))
	_ = writer.WriteField("caption",caption)
	if len(markup.InlineKeyboard)>0 { raw,_:=json.Marshal(markup); _=writer.WriteField("reply_markup",string(raw)) }
	part,err:=writer.CreateFormFile("photo","payment-qr.png");if err!=nil{return 0,err}
	if _,err=part.Write(data);err!=nil{return 0,err}
	if err=writer.Close();err!=nil{return 0,err}
	req,err:=http.NewRequestWithContext(ctx,http.MethodPost,telegramAPI+b.token+"/sendPhoto",&body);if err!=nil{return 0,err}
	req.Header.Set("Content-Type",writer.FormDataContentType())
	resp,err:=b.http.Do(req);if err!=nil{return 0,err};defer resp.Body.Close()
	var result TelegramResponse[Message]
	if err:=json.NewDecoder(resp.Body).Decode(&result);err!=nil{return 0,err}
	if !result.OK{return 0,fmt.Errorf("Telegram sendPhoto: %s",result.Desc)}
	return result.Result.MessageID,nil
}

func (b *Bot) sendPaymentQR(ctx context.Context, chatID int64, qrCode, caption string, markup ReplyMarkup) (int, error) {
	qrCode = strings.TrimSpace(qrCode)
	if qrCode!="" && !strings.HasPrefix(qrCode,"data:image/") && !strings.HasPrefix(qrCode,"http://") && !strings.HasPrefix(qrCode,"https://") {
		if data,err:=base64.StdEncoding.DecodeString(qrCode);err==nil && len(data)>8 {
			if bytes.HasPrefix(data,[]byte("\x89PNG")) || bytes.HasPrefix(data,[]byte("\xff\xd8\xff")) || bytes.HasPrefix(data,[]byte("GIF8")) {
				if id,err:=b.sendPhotoBytes(ctx,chatID,data,caption,markup);err==nil{return id,nil}else{log.Printf("send base64 payment QR: %v",err)}
			}
		}
	}
	if strings.HasPrefix(qrCode,"data:image/") {
		if comma:=strings.Index(qrCode,",");comma>0 {
			encoded:=qrCode[comma+1:]
			if data,err:=base64.StdEncoding.DecodeString(encoded);err==nil {
				if id,err:=b.sendPhotoBytes(ctx,chatID,data,caption,markup);err==nil{return id,nil}else{log.Printf("send base64 payment QR: %v",err)}
			}
		}
	}
	if strings.HasPrefix(qrCode,"https://") || strings.HasPrefix(qrCode,"http://") {
		payload:=map[string]any{"chat_id":chatID,"photo":qrCode,"caption":caption}
		if len(markup.InlineKeyboard)>0 { payload["reply_markup"]=markup }
		var sent Message
		if err:=b.api(ctx,"sendPhoto",payload,&sent);err==nil{return sent.MessageID,nil}else{log.Printf("send QR photo: %v",err)}
	}
	if qrCode!="" && !strings.HasPrefix(qrCode,"data:image/") {
		if pngData,err:=qrcode.Encode(qrCode,qrcode.Medium,512);err==nil {
			if id,err:=b.sendPhotoBytes(ctx,chatID,pngData,caption,markup);err==nil{return id,nil}else{log.Printf("generate/send payment QR: %v",err)}
		}
		if !strings.HasPrefix(qrCode,"http://") && !strings.HasPrefix(qrCode,"https://") { caption += "\n\n二维码内容（可复制）：\n"+qrCode }
	}
	return b.sendTracked(ctx,chatID,caption,markup)
}

func (b *Bot) editMessage(ctx context.Context, chatID int64, messageID int, text string, markup ReplyMarkup) error {
	payload := map[string]any{"chat_id": chatID, "message_id": messageID, "text": text}
	if len(markup.InlineKeyboard) > 0 { payload["reply_markup"] = markup }
	return b.api(ctx, "editMessageText", payload, nil)
}

func (b *Bot) answerCallback(ctx context.Context, id, text string) {
	_ = b.api(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": id, "text": text}, nil)
}

func localized(lang, key string) string {
	dict := map[string]map[string]string{
		"zh-CN": {"greeting":"你好呀，{name}！","mall_not_configured":"商城尚未配置，请稍后再试。","api_error":"暂时无法连接商城，请稍后重试。","no_categories":"暂无商品分类。","no_products":"该分类暂无商品。","select_category":"📂 商品分类\n\n请选择分类浏览商品：","product_list_title":"🛍 商品列表","price":"价格","price_from":"起","stock":"库存","in_stock":"有库存","sold_out":"已售罄","back_home":"≪ 返回主菜单","back_categories":"‹ 分类","back_products":"‹ 商品列表","balance":"余额","completed_orders":"已完成订单","total_spent":"总消费","choose_action":"请选择操作","products":"🛍 开始购物","orders":"📦 我的订单","wallet":"💰 我的钱包","affiliate":"📣 推广返利","giftcard":"🎁 礼品卡兑换","language":"🌐 切换语言","help_button":"❓ 帮助中心","help":"使用下方菜单浏览商城。\n/start 返回首页\n/language 切换语言\n/help 查看帮助","unknown":"暂不支持此操作，请使用下方菜单。","coming_soon":"该功能正在开发中。","affiliate_title":"📣 推广中心","affiliate_not_open":"你尚未开通推广功能。点击下方按钮申请开通。","affiliate_open":"开通推广","affiliate_open_failed":"开通推广失败，请确认商城已启用推广功能。","affiliate_code":"推广码","affiliate_clicks":"点击数","affiliate_orders":"有效订单","affiliate_conversion":"转化率","affiliate_pending":"待确认佣金","affiliate_available":"可提现佣金","affiliate_withdrawn":"已提现佣金","affiliate_link":"推广链接","giftcard_prompt":"请输入礼品卡/兑换码：","giftcard_redeem_success":"✅ 礼品卡兑换成功！","giftcard_redeem_failed":"兑换失败：卡密无效、已使用、已停用或已过期，请检查后重试。","giftcard_captcha_required":"商城要求验证码，请先在商城网页完成礼品卡兑换。","giftcard_code":"卡密","giftcard_amount":"到账金额","cancel":"取消","recharge":"💳 钱包充值","recharge_amount_prompt":"请输入充值金额（例如 50）：","recharge_invalid_amount":"金额格式不正确，请重新输入。","recharge_no_channels":"当前金额没有可用的充值渠道。","recharge_choose_channel":"请选择支付渠道","recharge_session_expired":"充值会话已过期，请重新开始。","recharge_create_failed":"创建充值订单失败，请稍后重试。","recharge_created":"✅ 充值订单已创建","recharge_number":"充值单号","recharge_status":"状态","payment_link":"支付链接","wallet_address":"收款地址","chain_amount":"链上支付金额","open_payment":"打开支付页面","check_payment":"查询支付状态","recharge_check_failed":"暂时无法查询支付状态，请稍后重试。","recharge_check_result":"充值订单状态已刷新","wallet_title":"💰 我的钱包","total_recharged":"累计充值","orders_title":"📦 我的订单","order_details":"查看订单详情","fulfillment_status":"交付状态","payment_expires_at":"支付截止时间","payment_reminder":"⏰ 提醒：订单即将到达支付截止时间，请尽快完成付款。","payment_deadline_passed":"⏰ 订单支付截止时间已过，请点击下方按钮刷新订单状态。","orders_login_required":"请先重新发送 /start 完成商城账号登录。","no_orders":"暂时没有订单。","order_status":"状态","buy_button":"🛒 立即购买","quantity_title":"🛒 确认购买数量","quantity":"数量","continue_button":"继续","purchase_expired":"购买会话已过期，请重新打开商品。","purchase_preview":"📋 订单预览","choose_sku":"请选择商品规格：","change_sku":"更换规格","total_amount":"订单总额","pay_with_wallet":"💰 使用钱包余额支付","manual_delivery_completed":"人工交付已处理完成", "manual_delivery_order_tip":"请妥善保存以上交付资料。如有疑问，请联系商城客服。", "manual_form_not_supported":"该商品需要填写人工交付信息。", "manual_form_prompt":"请填写以下信息：", "manual_form_back":"‹ 上一步", "manual_form_edit":"✏️ 修改填写资料", "manual_form_invalid":"输入格式不正确，请重新填写。", "manual_form_cancelled":"已取消填写。", "manual_form_done":"资料已收集完成，正在计算订单金额…","order_creation_in_progress":"订单正在创建，请稍候。","order_create_failed_check_orders":"暂时无法确认订单创建结果，请先查看「我的订单」，不要重复提交。","order_create_failed":"订单创建失败。","order_created":"✅ 订单已创建","order_number":"订单号","order_paid":"已完成付款","online_pay_amount":"在线支付金额","wallet_paid_amount":"钱包抵扣金额","payment_pending":"订单已创建，请完成后续支付。","order_no_payment_info":"暂时没有可查询的订单支付信息。","order_status_updated":"订单状态","delivery_content":"交付内容","delivery_completed":"商品交付已完成","delivery_file_attached":"交付资料较多，已整理为 TXT 文件发送。","stock_unlimited":"不限","stock_in":"有货","stock_low":"库存紧张","stock_out":"售罄","wallet_insufficient":"钱包余额不足，请先充值","go_recharge":"💳 去充值","wallet_payment_unavailable":"钱包余额不足或暂不可用，请先充值后重试。","invite_required_prompt":"🔐 商城已开启邀请码注册。\n\n请输入有效邀请码完成注册。\n也可以使用专属邀请链接自动填写。\n\n发送 /cancel 可取消。","invite_invalid":"邀请码无效或已失效，请检查后重新输入。","invite_expired":"邀请码注册会话已过期，请重新发送 /start。","cancel_order_failed":"取消订单失败，请稍后重试。","checkout_unavailable":"订单流程已接入商城。","retry_payment":"🔁 更换支付方式","retry_payment_unavailable":"当前订单暂时不能重新发起支付，请刷新订单状态。","retry_choose_channel":"请选择新的支付方式：","retry_payment_failed":"重新创建支付单失败，请稍后重试。","retry_payment_created":"✅ 新的支付单已创建，请完成付款。","payment_qr":"支付二维码","back_quantity":"‹ 修改数量"},
		"zh-TW": {"greeting":"你好呀，{name}！","balance":"餘額","completed_orders":"已完成訂單","total_spent":"總消費","choose_action":"請選擇操作","products":"🛍 開始購物","orders":"📦 我的訂單","wallet":"💰 我的錢包","affiliate":"📣 推廣返利","giftcard":"🎁 禮品卡兌換","language":"🌐 切換語言","help_button":"❓ 幫助中心","help":"使用下方選單瀏覽商城。\n/start 返回首頁\n/language 切換語言\n/help 查看幫助","unknown":"暫不支援此操作，請使用下方選單。","coming_soon":"此功能正在開發中。","affiliate_title":"📣 推廣中心","affiliate_not_open":"你尚未開通推廣功能。點擊下方按鈕申請開通。","affiliate_open":"開通推廣","affiliate_open_failed":"開通推廣失敗，請確認商城已啟用推廣功能。","affiliate_code":"推廣碼","affiliate_clicks":"點擊數","affiliate_orders":"有效訂單","affiliate_conversion":"轉換率","affiliate_pending":"待確認佣金","affiliate_available":"可提現佣金","affiliate_withdrawn":"已提現佣金","affiliate_link":"推廣連結","giftcard_prompt":"🎁 請傳送禮品卡兌換碼：","giftcard_redeem_success":"✅ 禮品卡兌換成功！","giftcard_redeem_failed":"兌換失敗：卡碼無效、已使用、已停用或已過期，請檢查後重試。","giftcard_captcha_required":"商城要求驗證碼，請先在商城網頁完成禮品卡兌換。","giftcard_code":"卡碼","giftcard_amount":"入帳金額","cancel":"取消","recharge":"💳 錢包儲值","recharge_amount_prompt":"請輸入儲值金額（例如 50）：","recharge_invalid_amount":"金額格式不正確，請重新輸入。","recharge_no_channels":"目前金額沒有可用的儲值渠道。","recharge_choose_channel":"請選擇付款渠道","recharge_session_expired":"儲值工作階段已過期，請重新開始。","recharge_create_failed":"建立儲值訂單失敗，請稍後重試。","recharge_created":"✅ 儲值訂單已建立","recharge_number":"儲值單號","recharge_status":"狀態","payment_link":"付款連結","wallet_address":"收款地址","chain_amount":"鏈上付款金額","open_payment":"開啟付款頁面","check_payment":"查詢付款狀態","recharge_check_failed":"暫時無法查詢付款狀態，請稍後重試。","recharge_check_result":"儲值訂單狀態已更新","wallet_title":"💰 我的錢包","total_recharged":"累計儲值","orders_title":"📦 我的訂單","order_details":"查看訂單詳情","fulfillment_status":"交付狀態","payment_expires_at":"付款截止時間","payment_reminder":"⏰ 提醒：訂單即將到達付款截止時間，請儘快完成付款。","payment_deadline_passed":"⏰ 訂單付款截止時間已過，請點擊下方按鈕更新訂單狀態。","orders_login_required":"請先重新發送 /start 完成商城帳號登入。","no_orders":"暫時沒有訂單。","order_status":"狀態","buy_button":"🛒 立即購買","quantity_title":"🛒 確認購買數量","quantity":"數量","continue_button":"繼續","purchase_expired":"購買工作階段已過期，請重新開啟商品。","purchase_preview":"📋 訂單預覽","choose_sku":"請選擇商品規格：","change_sku":"更換規格","total_amount":"訂單總額","pay_with_wallet":"💰 使用錢包餘額付款","manual_delivery_completed":"人工交付已處理完成", "manual_delivery_order_tip":"請妥善保存以上交付資料。如有疑問，請聯絡商城客服。", "manual_form_not_supported":"此商品需要填寫人工交付資訊。", "manual_form_prompt":"請填寫以下資訊：", "manual_form_back":"‹ 上一步", "manual_form_edit":"✏️ 修改填寫資料", "manual_form_invalid":"輸入格式不正確，請重新填寫。", "manual_form_cancelled":"已取消填寫。", "manual_form_done":"資料已收集完成，正在計算訂單金額…","order_creation_in_progress":"訂單正在建立，請稍候。","order_create_failed_check_orders":"暫時無法確認訂單建立結果，請先查看「我的訂單」，不要重複提交。","order_create_failed":"訂單建立失敗。","order_created":"✅ 訂單已建立","order_number":"訂單號","order_paid":"已完成付款","online_pay_amount":"線上付款金額","wallet_paid_amount":"錢包抵扣金額","payment_pending":"訂單已建立，請完成後續付款。","order_no_payment_info":"暫時沒有可查詢的訂單付款資訊。","order_status_updated":"訂單狀態","delivery_content":"交付內容","delivery_completed":"商品交付已完成","delivery_file_attached":"交付資料較多，已整理為 TXT 檔案傳送。","stock_unlimited":"不限","stock_in":"有貨","stock_low":"庫存緊張","stock_out":"售罄","wallet_insufficient":"錢包餘額不足，請先儲值","go_recharge":"💳 前往儲值","wallet_payment_unavailable":"錢包餘額不足或餘額付款暫不可用，請先儲值後重試。","invite_required_prompt":"🔐 商城已開啟邀請碼註冊。\n\n請傳送有效邀請碼完成註冊。\n也可使用專屬邀請碼連結自動填入。\n\n傳送 /cancel 可取消。","invite_invalid":"邀請碼無效或已失效，請檢查後重新輸入。","invite_expired":"邀請碼註冊工作階段已過期，請重新傳送 /start。","cancel_order_failed":"取消訂單失敗，請稍後重試。","checkout_unavailable":"訂單流程已接入商城。","back_quantity":"‹ 修改數量"},
		"en-US": {"greeting":"Hello, {name}!","mall_not_configured":"The store is not configured yet.","api_error":"Unable to reach the store. Please try again later.","no_categories":"No categories found.","no_products":"No products in this category.","select_category":"Choose a category:","product_list_title":"🛍 Products","price":"Price","price_from":" from","stock":"Stock","in_stock":"In stock","sold_out":"Sold out","back_home":"🏠 Home","back_categories":"‹ Categories","back_products":"‹ Products","balance":"Balance","completed_orders":"Completed orders","total_spent":"Total spent","choose_action":"Please choose an action","products":"🛍 Shop","orders":"📦 My orders","wallet":"💰 My wallet","affiliate":"📣 Affiliate","giftcard":"🎁 Gift card","language":"🌐 Language","help_button":"❓ Help center","help":"Use the menu below to browse the store.\n/start Home\n/language Change language\n/help Help","unknown":"This action is not available yet. Please use the menu.","coming_soon":"This feature is under development.","affiliate_title":"📣 Affiliate center","affiliate_not_open":"You have not enabled affiliate yet. Tap below to apply.","affiliate_open":"Enable affiliate","affiliate_open_failed":"Could not enable affiliate. Check whether the store has enabled the program.","affiliate_code":"Referral code","affiliate_clicks":"Clicks","affiliate_orders":"Valid orders","affiliate_conversion":"Conversion rate","affiliate_pending":"Pending commission","affiliate_available":"Available commission","affiliate_withdrawn":"Withdrawn commission","affiliate_link":"Referral link","giftcard_prompt":"🎁 Send your gift card code:","giftcard_redeem_success":"✅ Gift card redeemed successfully!","giftcard_redeem_failed":"Redemption failed. The code may be invalid, used, disabled or expired.","giftcard_captcha_required":"The store requires a CAPTCHA. Please redeem the card on the storefront website.","giftcard_code":"Gift card","giftcard_amount":"Credited amount","cancel":"Cancel","recharge":"💳 Wallet recharge","recharge_amount_prompt":"Enter a recharge amount (for example, 50):","recharge_invalid_amount":"Invalid amount. Please enter a valid number.","recharge_no_channels":"No recharge channels are available for this amount.","recharge_choose_channel":"Choose a payment channel","recharge_session_expired":"Recharge session expired. Please start again.","recharge_create_failed":"Could not create the recharge order. Please try again.","recharge_created":"✅ Recharge order created","recharge_number":"Recharge number","recharge_status":"Status","payment_link":"Payment link","wallet_address":"Wallet address","chain_amount":"On-chain amount","open_payment":"Open payment page","check_payment":"Check payment status","recharge_check_failed":"Could not refresh payment status. Try again later.","recharge_check_result":"Recharge status refreshed","wallet_title":"💰 My wallet","total_recharged":"Total recharged","orders_title":"📦 My orders","order_details":"View order","fulfillment_status":"Fulfillment status","payment_expires_at":"Payment expires at","payment_reminder":"⏰ Reminder: this order is approaching its payment deadline. Please complete payment soon.","payment_deadline_passed":"⏰ The payment deadline has passed. Refresh the order status using the button below.","orders_login_required":"Please send /start again to sign in to the store.","no_orders":"You have no orders yet.","order_status":"Status","buy_button":"🛒 Buy now","quantity_title":"🛒 Select quantity","quantity":"Quantity","continue_button":"Continue","purchase_expired":"This purchase session expired. Please reopen the product.","purchase_preview":"📋 Order preview","choose_sku":"Choose a product option:","change_sku":"Change option","total_amount":"Total","pay_with_wallet":"💰 Pay with wallet balance","manual_delivery_completed":"Manual fulfillment is complete", "manual_delivery_order_tip":"Please keep the delivery details safe. Contact store support if you need help.", "manual_form_not_supported":"This product requires manual fulfillment details.", "manual_form_prompt":"Please provide the following information:", "manual_form_back":"‹ Previous", "manual_form_edit":"✏️ Edit details", "manual_form_invalid":"The input format is invalid. Please try again.", "manual_form_cancelled":"Form entry cancelled.", "manual_form_done":"Details collected. Calculating your order…","order_creation_in_progress":"Your order is being created. Please wait.","order_create_failed_check_orders":"The result is uncertain. Check My Orders before trying again to avoid a duplicate order.","order_create_failed":"Order creation failed.","order_created":"✅ Order created","order_number":"Order number","order_paid":"Payment completed","online_pay_amount":"Online payment","wallet_paid_amount":"Wallet applied","payment_pending":"Order created. Complete the remaining payment.","order_no_payment_info":"No order payment information is available yet.","order_status_updated":"Order status","delivery_content":"Delivery content","delivery_completed":"Product fulfillment is complete","delivery_file_attached":"The delivery details are extensive, so they are attached as a TXT file.","stock_unlimited":"Unlimited","stock_in":"In stock","stock_low":"Low stock","stock_out":"Sold out","wallet_insufficient":"Wallet balance is insufficient. Please recharge.","go_recharge":"💳 Recharge","wallet_payment_unavailable":"Wallet balance is insufficient or wallet payment is unavailable. Please recharge and try again.","invite_required_prompt":"🔐 This store requires an invitation code for registration.\n\nSend a valid invitation code to continue.\nYou can also open a personal invite link to fill it in automatically.\n\nSend /cancel to cancel.","invite_invalid":"The invitation code is invalid or expired. Please try again.","invite_expired":"The invitation registration session expired. Send /start to try again.","cancel_order_failed":"Unable to cancel the order. Please try again later.","checkout_unavailable":"Checkout is connected to the store.","retry_payment":"🔁 Choose another payment method","retry_payment_unavailable":"This order cannot be paid again right now. Refresh the order status.","retry_choose_channel":"Choose another payment method:","retry_payment_failed":"Could not create a new payment. Please try again later.","retry_payment_created":"✅ A new payment has been created. Please complete it.","payment_qr":"Payment QR","back_quantity":"‹ Change quantity"},
	}
	if messages, ok := dict[lang]; ok { if value, ok := messages[key]; ok { return value } }
	return dict["zh-CN"][key]
}
