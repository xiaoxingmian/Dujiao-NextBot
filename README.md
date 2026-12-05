# Dujiao-Next Telegram Bot

An independent Telegram bot project for Dujiao-Next integrations.

> This is an independent community implementation. It is not the official paid Dujiao-Next Telegram Bot product.

## Current status

- [x] First-time `/start` language selection
- [x] Simplified Chinese, Traditional Chinese and English
- [x] Persist user language in SQLite
- [x] Show localized storefront home after selection
- [x] Configurable cover image, shop name and description
- [x] Display Telegram user ID, wallet/order/spending statistics
- [x] Two-column menu for shopping, orders, wallet, affiliate, gift cards, language, help and Mini App
- [x] `/language` to change language
- [x] Long polling; no public webhook URL required
- [x] Typed Dujiao-Next public API client (site config, categories, products and product details)
- [ ] Dujiao-Next Channel API integration (authenticated user and commerce operations)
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

Copy `.env.example` to `.env` and configure the variables in your deployment environment. The bot currently reads environment variables directly; it does not automatically load a local `.env` file.

## Storefront configuration

Optional environment variables:

- `SHOP_NAME`: storefront title (default: ✨ Demo机器人)
- `SHOP_DESCRIPTION`: storefront introduction
- `SHOP_COVER_URL`: publicly reachable cover image URL
- `CURRENCY_SYMBOL`: currency symbol (default: ¥)

**Note:** The public API adapter follows the documented `/api/v1/public/config`, `/public/categories`, and `/public/products` endpoints. Wallet balance, completed orders, total spending, authenticated checkout, payments, orders, gift cards and affiliate features require the separate Telegram Channel API contract; they are not fabricated from the public frontend API.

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
