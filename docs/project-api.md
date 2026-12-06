# Dujiao-NextBot 项目 API 文档

本文档只描述 **本仓库 Dujiao-NextBot 自身实际发出的 API 请求**，不等同于 Dujiao-Next 商城的完整 API 文档。

## 1. 项目定位

本项目是 Telegram Bot 客户端，不是独立 API 服务端。Bot 主要连接：

- Dujiao-Next 用户前台 API：获取用户资料、商品、订单、钱包、推广等。
- Dujiao-Next Channel API：从商城后台同步 Bot 配置、上报运行心跳。
- Telegram Bot API：由 Telegram Bot SDK 处理消息、按钮和 long polling；其请求由 SDK 管理。

商城 API Base URL 由 `MALL_BASE_URL` 设置，Bot 自动拼接 `/api/v1`。

## 2. 环境变量

| 变量 | 必需 | 说明 |
| --- | --- | --- |
| `MALL_BASE_URL` | 是 | Dujiao-Next 商城根地址，例如 `https://shop.example.com` |
| `MALL_CHANNEL_KEY` | 启用 Channel 同步时必需 | Channel API Key |
| `MALL_CHANNEL_SECRET` | 启用 Channel 同步时必需 | Channel API Secret |
| `BOT_LICENSE_KEY` | 否 | 预留字段；当前代码没有实现许可证验证 API |

前台 API 的 Telegram 登录签名使用 Bot Token。用户登录成功后取得商城 Token，后续需要用户身份的请求使用 `Authorization: Bearer <user_token>`。

## 3. 请求约定

### 3.1 用户前台 API

- Base URL：`{MALL_BASE_URL}/api/v1`
- 请求头：`Accept: application/json`
- JSON 请求体：`Content-Type: application/json`
- 用户认证：`Authorization: Bearer <user_token>`
- 响应：`status_code`、`msg`、`data`，分页接口另有 `pagination`。
- 当前 Go 客户端 HTTP 超时：15 秒。
- 客户端同时检查 HTTP 状态码与业务 `status_code`。

### 3.2 Telegram 登录签名

接口：`POST /auth/telegram/login`

Bot 生成以下字段：

| 字段 | 说明 |
| --- | --- |
| `id` | Telegram 用户 ID |
| `auth_date` | 当前 Unix 时间戳（秒） |
| `first_name` | 可选名字 |
| `last_name` | 可选姓氏 |
| `username` | 可选用户名 |
| `hash` | HMAC-SHA256 十六进制签名 |

签名步骤：

1. 将参与签名字段按键名升序排列。
2. 拼接为每行一个 `key=value` 的字符串。
3. 以 `SHA256(TELEGRAM_BOT_TOKEN)` 作为 HMAC 密钥。
4. 使用 HMAC-SHA256 计算摘要，转为小写十六进制放入 `hash`。

成功响应中的 `data.token` 是商城用户 Token。不要记录或公开此 Token。

## 4. Bot 使用的用户前台接口

以下路径均相对于 `/api/v1`。

| Method | Path | 登录 | 本项目用途 |
| --- | --- | --- | --- |
| POST | `/auth/telegram/login` | 否 | Telegram 用户登录并取得商城 Token |
| GET | `/me` | Bearer | 获取用户资料、昵称、邮箱、累计消费及充值数据 |
| GET | `/public/config` | 否 | 获取商城名称、币种、语言及联系方式 |
| GET | `/public/categories` | 否 | 获取商品分类 |
| GET | `/public/products` | 否 | 获取商品列表 |
| GET | `/public/products/{slug}` | 否 | 获取商品详情 |
| GET | `/orders` | Bearer | 获取用户订单列表 |
| GET | `/orders/{order_no}` | Bearer | 获取订单详情及履约数据 |
| POST | `/orders/preview` | Bearer | 预览订单价格 |
| POST | `/order/payment-channels` | Bearer | 查询订单支付渠道 |
| POST | `/orders/create-and-pay` | Bearer | 创建订单并发起支付 |
| POST | `/payments` | Bearer | 创建支付记录 |
| POST | `/payments/{payment_id}/capture` | Bearer | 捕获/确认支付结果 |
| GET | `/wallet` | Bearer | 查询钱包余额 |
| GET | `/wallet/transactions` | Bearer | 查询钱包交易记录 |
| POST | `/wallet/payment-channels` | Bearer | 查询钱包充值渠道 |
| POST | `/wallet/recharge` | Bearer | 创建钱包充值 |
| POST | `/wallet/recharge/payments/{payment_id}/capture` | Bearer | 捕获充值支付结果 |
| POST | `/gift-cards/redeem` | Bearer | 兑换礼品卡 |
| GET | `/affiliate/dashboard` | Bearer | 获取推广数据 |
| POST | `/affiliate/open` | Bearer | 开通推广功能 |
| GET | `/affiliate/commissions` | Bearer | 获取佣金记录 |
| GET | `/affiliate/withdraws` | Bearer | 获取提现记录 |
| POST | `/affiliate/withdraws` | Bearer | 提交提现申请 |

### 4.1 商品和分类

商品列表、分类和详情为公开 GET 请求。商品详情以 slug 查询。商品 SKU、库存和表单字段由商城返回；Bot 不应假定所有商品都有 SKU 或人工表单。

### 4.2 订单预览

`POST /orders/preview`

当前客户端请求体结构：

```json
{
  "items": [
    {
      "product_id": 100,
      "sku_id": 200,
      "quantity": 1,
      "fulfillment_type": "manual"
    }
  ],
  "manual_form_data": {},
  "affiliate_code": "OPTIONAL"
}
```

`manual_form_data` 和 `affiliate_code` 按需发送。返回主要读取 `currency`、`total_amount`。

### 4.3 查询支付渠道

`POST /order/payment-channels`

```json
{
  "amount": "9.99",
  "items": [
    {
      "product_id": 100,
      "sku_id": 200,
      "quantity": 1
    }
  ]
}
```

### 4.4 创建订单并支付

`POST /orders/create-and-pay`

```json
{
  "items": [
    {
      "product_id": 100,
      "sku_id": 200,
      "quantity": 1
    }
  ],
  "channel_id": 1,
  "use_balance": false,
  "manual_form_data": {},
  "affiliate_code": "OPTIONAL"
}
```

Bot 解析 `order_no`、`order_paid`、`payment_id`、`pay_url`、`qr_code`、钱包地址、链上金额、过期时间和支付金额等字段。

### 4.5 订单详情与交付

`GET /orders/{order_no}`

Bot 当前解析：

- 订单号、状态、币种、总金额。
- 父订单的 `fulfillment`。
- `children[]` 子订单及子订单自己的 `fulfillment`。
- 履约数据字段：`type`、`status`、`payload`、`delivery_data`。

Bot 会递归收集父订单和子订单交付信息。交付内容可能含账号、密码、卡密等敏感信息，不要将真实响应或日志公开。

### 4.6 钱包与充值

| 接口 | 当前读取字段/用途 |
| --- | --- |
| `GET /wallet` | `balance` |
| `GET /wallet/transactions` | `id`、`type`、`direction`、`amount`、`balance_after`、`remark`、`created_at` |
| `POST /wallet/payment-channels` | 根据金额查询可用渠道 |
| `POST /wallet/recharge` | 创建充值，解析充值单号、支付信息、链上信息及过期时间 |
| `POST /wallet/recharge/payments/{payment_id}/capture` | 捕获充值支付结果 |

### 4.7 礼品卡

`POST /gift-cards/redeem`

请求体：

```json
{
  "code": "GIFT-CARD-CODE"
}
```

Bot 读取礼品卡状态、面额、币种、钱包余额和余额变动。兑换码属于敏感数据。

### 4.8 推广返利

| 接口 | 用途 |
| --- | --- |
| `GET /affiliate/dashboard` | 推广状态、联盟 ID、链接、点击、有效订单、转化率和佣金 |
| `POST /affiliate/open` | 开通推广 |
| `GET /affiliate/commissions` | 佣金分页记录 |
| `GET /affiliate/withdraws` | 提现分页记录 |
| `POST /affiliate/withdraws` | 提交提现申请 |

提现请求体：

```json
{
  "amount": "10.00",
  "channel": "USDT",
  "account": "PAYOUT_ACCOUNT"
}
```

## 5. Telegram Channel API（本项目适配协议）

这组接口与上面的用户前台 API 不同，使用 Channel Key/Secret 签名。Base Path：

```
{MALL_BASE_URL}/api/v1/channel
```

当前代码实际请求：

| Method | 完整 Path | 说明 |
| --- | --- | --- |
| GET | `/api/v1/channel/telegram/config` | 获取 Bot 配置 |
| POST | `/api/v1/channel/telegram/heartbeat` | 上报 Bot 心跳 |

### 5.1 请求 Header

| Header | 说明 |
| --- | --- |
| `Dujiao-Next-Channel-Key` | Channel Key |
| `Dujiao-Next-Channel-Timestamp` | Unix 时间戳（秒） |
| `Dujiao-Next-Channel-Signature` | HMAC-SHA256 小写十六进制签名 |
| `Accept` | `application/json` |
| `Content-Type` | JSON 请求体时发送 |

签名原文：

```text
{METHOD}\n{REQUEST_PATH}\n{TIMESTAMP}\n{BODY_MD5}
```

- `REQUEST_PATH` 包含 `/api/v1/channel` 前缀。
- `BODY_MD5` 是请求体原始字节的 MD5 小写十六进制；无请求体时按空字节计算。
- 使用 Channel Secret 作为 HMAC-SHA256 密钥。
- 请求时间戳由 Bot 取当前 Unix 时间（秒）。

### 5.2 配置同步响应

当前客户端期望响应中存在 `data.config`（或顶层解析后等效结构）及 `config_version`。配置结构包含：

- `enabled`、`default_locale`、`config_version`
- `telegram_auth.mini_app_url`
- `basic.display_name`、`description`、`support_url`、`cover_url`
- `welcome.enabled`、`welcome.message`
- `help` 的标题、介绍、提示语及帮助条目
- `menu`

多语言文本可为普通字符串或语言映射对象；优先按当前语言取值，再回退简体中文、繁体中文、英文。

### 5.3 心跳请求

当前请求体：

```json
{
  "bot_version": "custom-go",
  "webhook_status": "long_polling",
  "machine_code": "custom-dujiao-next-bot",
  "license_status": "not_configured",
  "license_expires_at": "",
  "warnings": [
    "BOT_LICENSE_KEY is not configured"
  ]
}
```

当设置 `BOT_LICENSE_KEY` 时，当前适配器只会将状态报告为 `unverified`，因为本项目尚未实现许可证验证接口。心跳成功不代表许可证已验证。

配置同步和心跳每 30 秒执行一次；HTTP 客户端超时 15 秒，单轮同步上下文超时 20 秒。

## 6. Telegram Bot API

本项目通过 Telegram Bot SDK 与 Telegram 通信，消息发送、编辑、回调查询、文件/图片发送及 long polling 等由 SDK 封装。它们不是 Dujiao-Next 商城 API，也不应列入商城 API 路由表。

Bot Token 是 Telegram Bot API 的凭证，必须保密。

## 7. 错误处理与安全

- HTTP 非 2xx、网络错误、JSON 解析失败或商城 `status_code != 0` 均视为失败。
- 不在日志中打印 Bot Token、用户 Token、Channel Secret、礼品卡兑换码或真实交付内容。
- 生产环境使用 HTTPS。
- 支付、充值、提现、取消订单及交付结果以商城服务端最终状态为准。
- 不要把示例凭据替换为真实凭据后提交到 Git。

## 8. 对应源码

- `mall_api.go`：商城前台 API 客户端、请求封装、数据结构和调用方法。
- `channel_api.go`：Channel API 签名、配置同步、心跳和配置解析。
- `main.go`：Telegram Bot 业务流程及 API 调用入口。

本文件仅覆盖当前代码中能确认的请求。未被本项目调用的 Dujiao-Next 接口请查阅独立文档 [dujiao-next-api.md](./dujiao-next-api.md)。
