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
- [x] Telegram login via documented Dujiao-Next frontend auth endpoint\n- [x] Persist mall user token and read `/me` profile\n- [x] Read completed order count and lifetime spend from authenticated APIs\n- [ ] Official Channel API integration for wallet balance and store callbacks
- [x] Product categories, paginated product listings and product details
- [x] Dynamic manual fulfillment forms from each product's `manual_form_schema`, with progress persisted in SQLite
- [x] Submit collected `manual_form_data` to order preview and checkout
- [ ] Orders, payment and delivery notifications
- [x] Wallet profile totals (balance remains unavailable in documented public API)\n- [x] Read real wallet balance from authenticated `/wallet` endpoint\n- [x] Redeem gift cards from Telegram through authenticated `/gift-cards/redeem` endpoint (store CAPTCHA requirements may require storefront completion)
- [x] Affiliate activation and live dashboard (code, clicks, valid orders, conversion and commission totals)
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

**Note:** The public API adapter follows the documented `/api/v1/public/config`, `/public/categories`, and `/public/products` endpoints. Telegram account login uses the documented `/auth/telegram/login` endpoint and the resulting Bearer token for `/me` and completed-order pagination. Lifetime spending comes from `UserProfile.total_spent`. The public frontend API documentation omits wallet and gift-card routes, but the open-source storefront client and backend expose authenticated `GET /wallet` and `POST /gift-cards/redeem`; this bot uses those same user endpoints. If the store enforces CAPTCHA for redemption, the bot reports that the user must complete redemption on the storefront. Authenticated checkout, payments, gift-card redemption and server callbacks still require their documented user-side endpoints or a supported integration API. Affiliate activation and dashboard use the documented `/affiliate/open` and `/affiliate/dashboard` endpoints.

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
