# API 接口文档

本文档说明本仓库的 Go Bot 如何调用 Dujiao-Next 商城前台 API，以及如何连接 Telegram Channel API。

> **重要说明**
> - 本项目是 API 的调用方，不会对外提供一套独立的 HTTP API 服务。
> - 下列接口路径根据当前仓库 `mall_api.go` 和 `channel_api.go` 的实际实现整理。
> - 商城接口的最终字段、权限和业务规则以所部署的 Dujiao-Next 版本及官方 API 文档为准。
> - 官方前台 API 文档：[Dujiao-Next Frontend API](https://dujiao-next.com/api/frontend-api)。

## 1. 基础信息

### 1.1 前台 API

基础地址由环境变量 `MALL_BASE_URL` 提供，Bot 自动拼接：

```
{MALL_BASE_URL}/api/v1
```

例如：

```
https://shop.example.com/api/v1
```

请求头：

| Header | 说明 |
| --- | --- |
| `Accept` | `application/json` |
| `Content-Type` | 发送 JSON 请求体时设置为 `application/json` |
| `Authorization` | 用户认证接口使用 `Bearer <用户Token>` |

公开接口不携带用户 Token。用户认证 Token 由 Telegram 登录接口返回，并由 Bot 保存到本地 SQLite 数据库。

### 1.2 通用响应结构

前台 API 按以下 envelope 结构解析：

```json
{
  "status_code": 0,
  "msg": "success",
  "data": {},
  "pagination": {
    "page": 1,
    "page_size": 20,
    "total": 100,
    "total_page": 5
  }
}
```

- `status_code`：业务状态码；当前客户端以 `0` 作为成功状态。
- `msg`：响应说明。
- `data`：业务数据，具体类型由接口决定。
- `pagination`：分页信息，仅分页接口可能返回。

HTTP 状态码非 2xx 时，Bot 会将其视为请求失败。成功的 HTTP 响应如果 `status_code` 非 0，也会按业务错误处理。

## 2. 用户登录与资料

### 2.1 Telegram 登录

- **Method：** `POST`
- **Path：** `/auth/telegram/login`
- **认证：** 不需要商城 Bearer Token；使用 Telegram Bot Token 生成登录签名。

请求示例：

```json
{
  "id": 123456789,
  "auth_date": 1765000000,
  "first_name": "Alex",
  "username": "example_user",
  "hash": "<telegram-login-hmac-sha256>"
}
```

字段说明：

| 字段 | 说明 |
| --- | --- |
| `id` | Telegram 用户 ID |
| `auth_date` | Unix 时间戳（秒） |
| `first_name` | 名字，可选 |
| `last_name` | 姓氏，可选 |
| `username` | Telegram 用户名，可选 |
| `hash` | Bot 根据 Telegram 登录数据计算的 HMAC-SHA256 签名 |

签名计算逻辑：将参与签名的字段按键名升序排列，拼接为每行一个 `key=value` 的字符串；密钥为 `SHA256(TELEGRAM_BOT_TOKEN)`，再使用 HMAC-SHA256 对拼接文本计算摘要，输出十六进制字符串。

响应中的 `data.token` 为后续用户认证接口使用的商城 Token。请勿公开或提交该 Token。

### 2.2 获取当前用户资料

- **Method：** `GET`
- **Path：** `/me`
- **认证：** Bearer Token

Bot 使用的主要资料字段包括 `id`、`email`、`nickname`、`locale`、`total_spent` 和 `total_recharged`。

## 3. 公开商城数据

以下接口不携带用户 Bearer Token。

| Method | Path | 用途 | 常用参数 |
| --- | --- | --- | --- |
| GET | `/public/config` | 获取商城公开配置 | 无 |
| GET | `/public/categories` | 获取商品分类 | 无 |
| GET | `/public/products` | 获取商品列表 | `page`、`page_size`、`category_id`、`search` |
| GET | `/public/products/{slug}` | 获取商品详情 | 路径参数 `slug` |

商品数据可能包含商品标题、描述、价格、图片、SKU、购买数量限制、库存状态、履约类型及人工表单配置等字段。具体字段以商城实际响应为准。

商品列表请求示例：

```http
GET /api/v1/public/products?page=1&page_size=10&category_id=2
Accept: application/json
```

## 4. 订单接口

以下接口均需要用户 Bearer Token。

| Method | Path | 用途 |
| --- | --- | --- |
| GET | `/orders` | 获取订单列表 |
| GET | `/orders/{order_no}` | 获取订单详情 |
| POST | `/orders/preview` | 预览订单金额 |
| POST | `/order/payment-channels` | 获取订单可用支付渠道 |
| POST | `/orders/create-and-pay` | 创建订单并发起支付 |
| POST | `/payments` | 为订单创建支付 |
| POST | `/payments/{payment_id}/capture` | 捕获/确认订单支付 |

### 4.1 订单列表

```http
GET /api/v1/orders?page=1&page_size=10&status=completed
Authorization: Bearer <USER_TOKEN>
Accept: application/json
```

`status` 为可选筛选参数。具体状态值及其业务含义由商城版本决定。

### 4.2 订单详情

```http
GET /api/v1/orders/{order_no}
Authorization: Bearer <USER_TOKEN>
Accept: application/json
```

Bot 读取的主要字段：

| 字段 | 说明 |
| --- | --- |
| `order_no` | 订单号 |
| `status` | 订单状态 |
| `currency` | 货币单位 |
| `total_amount` | 订单总金额 |
| `fulfillment` | 当前订单的交付信息 |
| `children` | 子订单列表；子订单也可能包含自己的 `fulfillment` |

交付对象目前按以下字段解析：

```json
{
  "type": "manual",
  "status": "delivered",
  "payload": "交付内容",
  "delivery_data": {}
}
```

Bot 会递归检查父订单及子订单的交付记录。真实交付数据可能包含账号、密码或其他敏感资料，不要将未脱敏的订单详情、日志或截图公开。

### 4.3 订单预览

- **Method：** `POST`
- **Path：** `/orders/preview`

请求示例：

```json
{
  "items": [
    {
      "product_id": 100,
      "sku_id": 200,
      "quantity": 1
    }
  ],
  "manual_form_data": {
    "100": {
      "account": "example"
    }
  },
  "affiliate_code": "ABC123"
}
```

字段：
- `items`：商品项目数组，`product_id`、`quantity` 必需；`sku_id` 和 `fulfillment_type` 按商品情况提供。
- `manual_form_data`：人工表单数据，可选。
- `affiliate_code`：推广码，可选。

响应主要包含 `currency` 和 `total_amount`。

### 4.4 查询订单支付渠道

- **Method：** `POST`
- **Path：** `/order/payment-channels`

请求示例：

```json
{
  "amount": "9.99",
  "items": [
    {
      "product_id": 100,
      "quantity": 1
    }
  ]
}
```

支付渠道对象可能包含 `id`、`name`、`provider_type`、`channel_type`、`interaction_mode` 和 `icon`。

### 4.5 创建订单并支付

- **Method：** `POST`
- **Path：** `/orders/create-and-pay`

请求示例：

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
  "affiliate_code": "ABC123"
}
```

响应可能包含 `order_no`、`order_paid`、`payment_id`、`pay_url`、`qr_code`、`wallet_address`、`chain_amount`、`chain`、`expires_at`、`payment_error`、`online_pay_amount` 和 `wallet_paid_amount`。

### 4.6 创建支付与捕获支付

创建支付：

```http
POST /api/v1/payments
Authorization: Bearer <USER_TOKEN>
Content-Type: application/json

{
  "order_no": "ORDER_NUMBER",
  "channel_id": 1
}
```

捕获支付：

```http
POST /api/v1/payments/{payment_id}/capture
Authorization: Bearer <USER_TOKEN>
Content-Type: application/json

{}
```

支付是否成功应以商城返回的订单状态为准，不应仅凭用户返回的支付页面或截图判断。

## 5. 钱包与充值接口

以下接口均需要用户 Bearer Token。

| Method | Path | 用途 |
| --- | --- | --- |
| GET | `/wallet` | 获取钱包余额 |
| GET | `/wallet/transactions` | 获取钱包交易记录 |
| POST | `/wallet/payment-channels` | 查询充值支付渠道 |
| POST | `/wallet/recharge` | 创建钱包充值 |
| POST | `/wallet/recharge/payments/{payment_id}/capture` | 捕获/确认充值支付 |

### 5.1 获取钱包余额

```http
GET /api/v1/wallet
Authorization: Bearer <USER_TOKEN>
```

Bot 使用 `data.balance` 展示钱包余额。

### 5.2 钱包交易记录

```http
GET /api/v1/wallet/transactions?page=1&page_size=10
Authorization: Bearer <USER_TOKEN>
```

Bot 读取的交易字段包括 `id`、`type`、`direction`、`amount`、`balance_after`、`remark` 和 `created_at`。

### 5.3 查询充值渠道

```http
POST /api/v1/wallet/payment-channels
Authorization: Bearer <USER_TOKEN>
Content-Type: application/json

{
  "amount": "20.00"
}
```

### 5.4 创建充值

```http
POST /api/v1/wallet/recharge
Authorization: Bearer <USER_TOKEN>
Content-Type: application/json

{
  "amount": "20.00",
  "channel_id": 1
}
```

响应可能包含充值单号、充值状态、支付 ID、支付链接、二维码、链上地址、链上金额、网络、Token 标识和过期时间等字段。

## 6. 礼品卡接口

### 兑换礼品卡

- **Method：** `POST`
- **Path：** `/gift-cards/redeem`
- **认证：** Bearer Token

请求：

```json
{
  "code": "GIFT-CARD-CODE"
}
```

Bot 读取兑换结果中的礼品卡信息、钱包余额和余额变动。礼品卡兑换码属于敏感信息，不要在公开日志中记录。

## 7. 推广返利接口

以下接口均需要用户 Bearer Token。

| Method | Path | 用途 |
| --- | --- | --- |
| GET | `/affiliate/dashboard` | 获取推广数据 |
| POST | `/affiliate/open` | 开通推广 |
| GET | `/affiliate/commissions` | 获取佣金记录 |
| GET | `/affiliate/withdraws` | 获取提现记录 |
| POST | `/affiliate/withdraws` | 提交提现申请 |

### 7.1 推广数据

`GET /api/v1/affiliate/dashboard`

Bot 使用的字段包括：
- `opened`、`affiliate_code`、`status`、`promotion_path`
- `click_count`、`valid_order_count`、`conversion_rate`
- `pending_commission`、`available_commission`、`withdrawn_commission`

### 7.2 开通推广

`POST /api/v1/affiliate/open`

请求体为空 JSON 对象：

```json
{}
```

### 7.3 佣金与提现记录

```http
GET /api/v1/affiliate/commissions?page=1&page_size=10
GET /api/v1/affiliate/withdraws?page=1&page_size=10
Authorization: Bearer <USER_TOKEN>
```

### 7.4 申请提现

```http
POST /api/v1/affiliate/withdraws
Authorization: Bearer <USER_TOKEN>
Content-Type: application/json

{
  "amount": "10.00",
  "channel": "USDT",
  "account": "提现账户信息"
}
```

提现渠道、最低金额、审核方式和到账时间以商城后台规则为准。

## 8. Telegram Channel API

Channel API 用于同步商城后台配置和上报 Bot 心跳，与用户前台 API 使用不同的认证方式。

### 8.1 配置要求

需要设置以下环境变量：

| 变量 | 说明 |
| --- | --- |
| `MALL_BASE_URL` | 商城根地址 |
| `MALL_CHANNEL_KEY` | 后台 Telegram Channel 专用 Key |
| `MALL_CHANNEL_SECRET` | 后台 Telegram Channel 专用 Secret |
| `BOT_LICENSE_KEY` | 预留授权字段；当前适配器尚未实现许可证验证接口 |

### 8.2 请求地址

Channel API 基础路径：

```
{MALL_BASE_URL}/api/v1/channel
```

当前代码使用的接口：

| Method | Path | 用途 |
| --- | --- | --- |
| GET | `/telegram/config` | 同步 Telegram Bot 后台配置 |
| POST | `/telegram/heartbeat` | 上报 Bot 运行心跳 |

完整 URL 示例：

```
GET https://shop.example.com/api/v1/channel/telegram/config
POST https://shop.example.com/api/v1/channel/telegram/heartbeat
```

### 8.3 HMAC-SHA256 请求签名

Channel API 请求使用以下 Header：

| Header | 说明 |
| --- | --- |
| `Dujiao-Next-Channel-Key` | Channel Key |
| `Dujiao-Next-Channel-Timestamp` | 当前 Unix 时间戳（秒） |
| `Dujiao-Next-Channel-Signature` | HMAC-SHA256 十六进制签名 |
| `Accept` | `application/json` |
| `Content-Type` | 有 JSON 请求体时设置 |

签名原文按以下格式组成，换行符为 LF：

```text
HTTP_METHOD
REQUEST_PATH
TIMESTAMP
MD5_HEX_OF_BODY
```

计算步骤：

1. 对请求体原始字节计算 MD5，转成小写十六进制；无请求体时使用空字节计算。
2. 按上述顺序拼接 HTTP 方法、请求路径、时间戳和 Body MD5，每项之间使用换行符。
3. 使用 Channel Secret 作为 HMAC-SHA256 密钥，对签名原文计算 HMAC。
4. 将摘要编码为小写十六进制，放入 `Dujiao-Next-Channel-Signature`。

请求路径包含 `/api/v1/channel` 前缀，例如 `/api/v1/channel/telegram/config`。

### 8.4 心跳请求体

当前 Bot 上报的 JSON 字段：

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

当设置了 `BOT_LICENSE_KEY` 时，当前适配器会报告 `license_status: unverified`，因为尚未实现许可证验证接口。**心跳上报成功不代表许可证已经验证或授权有效。**

### 8.5 配置同步内容

当前代码会读取配置中的以下部分（字段以商城实际返回为准）：

- `enabled`、`default_locale`、`config_version`
- `telegram_auth.mini_app_url`
- `basic.display_name`、`basic.description`、`basic.support_url`、`basic.cover_url`
- `welcome.enabled`、`welcome.message`
- `help` 标题、介绍、提示语及帮助条目
- `menu` 菜单配置

Bot 每 30 秒执行一次配置同步与心跳上报。

## 9. 错误处理与安全建议

- 网络错误、非 2xx HTTP 状态码、JSON 解析错误和业务 `status_code` 错误均应视为请求失败。
- 不要在日志、Issue、截图或文档中公开 Telegram Bot Token、Channel Secret、用户 Bearer Token、礼品卡兑换码、提现账户或订单交付凭据。
- 用户 Token 和 Channel Secret 应保存在安全的环境变量或受保护的配置中。
- 生产环境应使用 HTTPS，并限制服务器、数据库和备份文件的访问权限。
- 订单支付、充值、提现、礼品卡兑换和交付结果均以商城服务端最终状态为准。

## 10. 相关文件与参考链接

| 文件/链接 | 说明 |
| --- | --- |
| [mall_api.go](../mall_api.go) | 前台 API 客户端与数据结构 |
| [channel_api.go](../channel_api.go) | Channel API 签名、配置同步与心跳 |
| [README.md](../README.md) | 项目介绍、部署和配置说明 |
| [Dujiao-Next 前台 API 文档](https://dujiao-next.com/api/frontend-api) | 官方接口参考 |
| [Dujiao-Next 官方项目](https://github.com/dujiaoshop/dujiao-next) | 商城源项目 |
