package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type ChannelText struct {
	Plain string
	Values map[string]string
}

func (t *ChannelText) UnmarshalJSON(data []byte) error {
	var plain string
	if err := json.Unmarshal(data, &plain); err == nil {
		t.Plain = plain
		t.Values = nil
		return nil
	}
	var values map[string]string
	if err := json.Unmarshal(data, &values); err != nil {
		return fmt.Errorf("expected text or localized text object: %w", err)
	}
	t.Values = values
	t.Plain = ""
	return nil
}

func (t ChannelText) Text(lang string) string {
	if value := strings.TrimSpace(t.Values[lang]); value != "" { return value }
	if value := strings.TrimSpace(t.Values["zh-CN"]); value != "" { return value }
	if value := strings.TrimSpace(t.Values["zh-TW"]); value != "" { return value }
	if value := strings.TrimSpace(t.Values["en-US"]); value != "" { return value }
	if value := strings.TrimSpace(t.Plain); value != "" { return value }
	for _, value := range t.Values {
		if value = strings.TrimSpace(value); value != "" { return value }
	}
	return ""
}

type ChannelBotConfig struct {
	Enabled bool `json:"enabled"`
	DefaultLocale string `json:"default_locale"`
	ConfigVersion int `json:"config_version"`
	TelegramAuth struct {
		MiniAppURL string `json:"mini_app_url"`
	} `json:"telegram_auth"`
	Basic struct {
		DisplayName string `json:"display_name"`
		Description map[string]string `json:"description"`
		SupportURL string `json:"support_url"`
		CoverURL string `json:"cover_url"`
	} `json:"basic"`
	Welcome struct {
		Enabled bool `json:"enabled"`
		Message map[string]string `json:"message"`
	} `json:"welcome"`
	Help struct {
		Enabled bool `json:"enabled"`
		Title ChannelText `json:"title"`
		Intro ChannelText `json:"intro"`
		CenterHint ChannelText `json:"center_hint"`
		SupportHint ChannelText `json:"support_hint"`
		Items []struct {
			Key string `json:"key"`
			Enabled bool `json:"enabled"`
			Order int `json:"order"`
			Summary ChannelText `json:"summary"`
			Title ChannelText `json:"title"`
			Content ChannelText `json:"content"`
			ShowSupportLink bool `json:"show_support_link"`
		} `json:"items"`
	} `json:"help"`
	Menu json.RawMessage `json:"menu"`
}

type ChannelClient struct {
	baseURL, key, secret, licenseKey string
	http *http.Client
	mu sync.RWMutex
	config ChannelBotConfig
	configVersion int
}

func (c *ChannelClient) Snapshot() (ChannelBotConfig, int) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.config, c.configVersion
}

func localizedChannelText(values map[string]string, lang, fallback string) string {
	if value := strings.TrimSpace(values[lang]); value != "" { return value }
	if value := strings.TrimSpace(values["zh-CN"]); value != "" { return value }
	return fallback
}

type channelEnvelope struct {
	Data json.RawMessage `json:"data"`
	Config json.RawMessage `json:"config"`
	Message string `json:"message"`
	Msg string `json:"msg"`
	StatusCode int `json:"status_code"`
}

func NewChannelClient() *ChannelClient {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("MALL_BASE_URL")), "/")
	key := strings.TrimSpace(os.Getenv("MALL_CHANNEL_KEY"))
	secret := strings.TrimSpace(os.Getenv("MALL_CHANNEL_SECRET"))
	if base == "" || key == "" || secret == "" { return nil }
	return &ChannelClient{baseURL: base, key: key, secret: secret, licenseKey: strings.TrimSpace(os.Getenv("BOT_LICENSE_KEY")), http: &http.Client{Timeout: 15*time.Second}}
}

func (c *ChannelClient) request(ctx context.Context, method, path string, payload any) (json.RawMessage, error) {
	var body []byte
	var err error
	if payload != nil { body, err = json.Marshal(payload); if err != nil { return nil, err } }
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sum := md5.Sum(body)
	requestPath := "/api/v1/channel"+path
	signText := method+"\n"+requestPath+"\n"+ts+"\n"+hex.EncodeToString(sum[:])
	mac := hmac.New(sha256.New, []byte(c.secret)); _, _ = mac.Write([]byte(signText))
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+"/api/v1/channel"+path, bytes.NewReader(body))
	if err != nil { return nil, err }
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Dujiao-Next-Channel-Key", c.key)
	req.Header.Set("Dujiao-Next-Channel-Timestamp", ts)
	req.Header.Set("Dujiao-Next-Channel-Signature", hex.EncodeToString(mac.Sum(nil)))
	if payload != nil { req.Header.Set("Content-Type", "application/json") }
	resp, err := c.http.Do(req); if err != nil { return nil, err }; defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20)); if err != nil { return nil, err }
	if resp.StatusCode < 200 || resp.StatusCode >= 300 { return nil, fmt.Errorf("channel API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw))) }
	var env channelEnvelope
	if err := json.Unmarshal(raw, &env); err != nil { return nil, fmt.Errorf("decode channel API response: %w", err) }
	if env.StatusCode != 0 { msg:=env.Message; if msg=="" { msg=env.Msg }; return nil, fmt.Errorf("channel API: %s", msg) }
	if len(env.Data)>0 && string(env.Data)!="null" { return env.Data,nil }
	if len(env.Config)>0 && string(env.Config)!="null" { return env.Config,nil }
	return raw,nil
}

func (c *ChannelClient) syncOnce(ctx context.Context) error {
	raw, err := c.request(ctx, http.MethodGet, "/telegram/config", nil)
	if err != nil { return fmt.Errorf("config sync: %w", err) }

	var response struct {
		Config json.RawMessage `json:"config"`
		ConfigVersion int `json:"config_version"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return fmt.Errorf("parse channel config response: %w", err)
	}
	var config ChannelBotConfig
	if len(response.Config) == 0 || string(response.Config) == "null" {
		return fmt.Errorf("channel config response has no data.config")
	}
	if err := json.Unmarshal(response.Config, &config); err != nil {
		return fmt.Errorf("parse data.config: %w", err)
	}
	version := response.ConfigVersion
	if version == 0 { version = config.ConfigVersion }
	config.ConfigVersion = version
	c.mu.Lock()
	c.config = config
	c.configVersion = version
	c.mu.Unlock()

	status := "not_configured"
	warnings := []string{}
	if c.licenseKey == "" {
		warnings = append(warnings, "BOT_LICENSE_KEY is not configured")
	} else {
		status = "unverified"
		warnings = append(warnings, "License validation endpoint is not implemented in this adapter")
	}
	payload := map[string]any{
		"bot_version":"custom-go",
		"webhook_status":"long_polling",
		"machine_code":"custom-dujiao-next-bot",
		"license_status":status,
		"license_expires_at":"",
		"warnings":warnings,
	}
	_, err = c.request(ctx, http.MethodPost, "/telegram/heartbeat", payload)
	if err != nil { return fmt.Errorf("heartbeat: %w", err) }
	log.Printf("Dujiao-Next Channel: authenticated; config version=%d; config enabled=%t; heartbeat reported; license=%s", version, config.Enabled, status)
	return nil
}

func (c *ChannelClient) run(ctx context.Context) {
	ticker:=time.NewTicker(30*time.Second); defer ticker.Stop()
	for {
		callCtx,cancel:=context.WithTimeout(ctx,20*time.Second)
		if err:=c.syncOnce(callCtx); err!=nil { log.Printf("Dujiao-Next Channel sync failed: %v",err) }
		cancel()
		select { case <-ctx.Done(): return; case <-ticker.C: }
	}
}
