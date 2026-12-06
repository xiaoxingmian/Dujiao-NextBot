# Dujiao-Next Telegram Bot

An independent Telegram bot integration for [Dujiao-Next](https://github.com/dujiaoshop/dujiao-next).

> This is an independent community implementation. It is not the official paid Dujiao-Next Telegram Bot product.

## Features

- First-time language selection: Simplified Chinese, Traditional Chinese and English
- Localized storefront home with configurable cover image, shop name and description
- Telegram user profile, wallet balance, completed orders and lifetime spending
- Product categories, paginated product listings, product details and SKU selection
- Live order preview using the Dujiao-Next API
- Dynamic manual fulfillment forms loaded from each product's `manual_form_schema`
- Form validation for required fields, text, phone, email, number, select, radio and checkbox fields
- Form progress and answers persisted in SQLite; supports going back, editing and resuming
- Checkout and payment channel selection
- Wallet payment when the available balance is sufficient, and wallet balance deduction where supported by the mall
- Order list, order details and delivery content
- Payment status refresh and payment method reselection for supported pending orders
- Persistent payment-expiry reminders
- Background order status checks and automatic Telegram notifications when order status changes
- Affiliate activation and dashboard, including referral code, clicks, valid orders, conversion and commission
- Gift-card redemption through the authenticated storefront API
- SQLite persistence for user settings, purchase sessions and reminder state
- Long polling; a public webhook URL is not required

## Requirements

- Go 1.23 or later
- A Telegram bot token created with [@BotFather](https://t.me/BotFather)
- A reachable Dujiao-Next storefront for live shopping and account features

## Configuration

Copy `.env.example` as a reference and set the variables in your process manager, Docker environment, or hosting platform.

The application reads environment variables directly. It does **not** automatically load a local `.env` file.

| Variable | Required | Description |
| --- | --- | --- |
| `TELEGRAM_BOT_TOKEN` | Yes | Telegram bot token from @BotFather |
| `MALL_BASE_URL` | For store features | Your Dujiao-Next storefront base URL, e.g. `https://shop.example.com` |
| `MALL_CHANNEL_KEY` | No | Reserved for the documented Channel integration; do not use a frontend token |
| `MALL_CHANNEL_SECRET` | No | Reserved for the documented Channel integration |
| `BOT_LICENSE_KEY` | No | Reserved license configuration |
| `SHOP_NAME` | No | Storefront title |
| `SHOP_DESCRIPTION` | No | Storefront introduction |
| `SHOP_COVER_URL` | No | Publicly accessible cover image URL |
| `CURRENCY_SYMBOL` | No | Currency symbol; defaults to `¥` |
| `DATABASE_PATH` | No | SQLite database path; defaults to `./data/bot.db` |

Example:

```bash
export TELEGRAM_BOT_TOKEN="123456:replace-me"
export MALL_BASE_URL="https://shop.example.com"
export SHOP_NAME="My Store"
export SHOP_DESCRIPTION="Welcome to our store"
export SHOP_COVER_URL="https://example.com/cover.jpg"
export CURRENCY_SYMBOL="¥"
export DATABASE_PATH="./data/bot.db"

go run .
```

The mall URL is your own Dujiao-Next storefront address. Do not include the `/api/v1` suffix unless your deployment specifically requires it; the client builds API paths from the base URL.

## Run locally

```bash
git clone https://github.com/xiaoxingmian/Dujiao-NextBot.git
cd Dujiao-NextBot

go mod download
go run .
```

The default SQLite database is stored at `./data/bot.db`. Keep this directory persistent between restarts.

## Docker

Build the image:

```bash
docker build -t dujiao-next-bot .
```

Run the bot:

```bash
docker run -d \
  --name dujiao-next-bot \
  --restart unless-stopped \
  -e TELEGRAM_BOT_TOKEN="123456:replace-me" \
  -e MALL_BASE_URL="https://shop.example.com" \
  -e SHOP_NAME="My Store" \
  -v dujiao-bot-data:/app/data \
  dujiao-next-bot
```

For production, configure all secrets through your hosting platform's environment or secret manager. Keep the mounted data volume so user settings, purchase sessions and scheduled reminders survive container replacement.

## Order monitoring

The bot periodically checks eligible pending and active orders through the mall API. Checks are throttled and processed in small batches; the next-check time is persisted in SQLite. When a tracked order changes status, the bot sends the user a Telegram notification with an order-details entry point.

Payment-expiry reminders are also persisted, so a bot restart does not normally reset reminder progress. This implementation uses polling rather than a public webhook. Actual payment confirmation and delivery still depend on the Dujiao-Next server, payment provider and configured API behavior.

## API integration notes

The client uses the Dujiao-Next frontend API under `/api/v1`. Authenticated requests use the user Bearer token obtained through the Telegram login flow.

Relevant API documentation:

- [Dujiao-Next Frontend API](https://dujiao-next.com/api/frontend-api)
- [Dujiao-Next repository](https://github.com/dujiaoshop/dujiao-next)

Product manual forms are read from `manual_form_schema`; collected answers are sent as `manual_form_data` during order preview and checkout.

Some storefront capabilities may depend on the exact Dujiao-Next version and server configuration. The public frontend API documentation does not describe every authenticated storefront route used by this integration. If a route is unavailable or the store enforces CAPTCHA, complete that action on the storefront.

## Security

- Never commit Telegram bot tokens, channel secrets, license keys or user tokens.
- Do not publish your production environment file.
- Use environment variables or a secret manager for credentials.
- Keep the SQLite database and its backups private; it contains user and purchase-session data.
- Use HTTPS for your storefront.
- Restrict access to the host and persistent data volume.

## Development checks

```bash
gofmt -w .
go test ./...
go build ./...
```

## License

See the repository license file, if present.
