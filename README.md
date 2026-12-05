# Dujiao-Next Telegram Bot

An independent Telegram bot project for Dujiao-Next integrations.

> This is an independent community implementation. It is not the official paid Dujiao-Next Telegram Bot product.

## Current status

- [x] First-time `/start` language selection
- [x] Simplified Chinese, Traditional Chinese and English
- [x] Persist user language in SQLite
- [x] Show localized home menu after selection
- [x] `/language` to change language
- [x] Long polling; no public webhook URL required
- [ ] Dujiao-Next Channel API integration
- [ ] Product browsing and pagination
- [ ] Orders, payment and delivery notifications
- [ ] Wallet, recharge and gift-card redemption
- [ ] Affiliate/referral features
- [ ] Admin broadcast and support workflows

## Run

Requires Go 1.23+ and a Telegram bot token from @BotFather.

```bash
export TELEGRAM_BOT_TOKEN="123456:replace-me"
go mod tidy
go run .
```

The SQLite database is stored at `./data/bot.db` by default.

## Docker

```bash
docker build -t dujiao-next-bot .
docker run -d --name dujiao-next-bot \
  -e TELEGRAM_BOT_TOKEN="123456:replace-me" \
  -v dujiao-bot-data:/app/data \
  --restart unless-stopped \
  dujiao-next-bot
```

## Security

- Never commit your Telegram bot token or Dujiao-Next channel credentials.
- Configure secrets through environment variables or your deployment platform's secret manager.
- Use a dedicated channel client and the official documented API for store operations.
