# Dujiao-Next API 完整接口索引

> 本文整理 Dujiao-Next 官方公开文档中可查到的 API 家族，并补充本 Telegram Bot 实际使用的接口。  
> 官方文档更新时间以官方页面为准；本文件不是对未公开的内部管理 API 的猜测或承诺。接口会随 Dujiao-Next 版本变化，调用前请核对你部署的版本。

## 文档范围与重要说明

Dujiao-Next 的 API 并非单一接口集合，至少需要区分：

1. **用户前台 API**：`/api/v1/*`，由商城前台、移动端或 Bot 以用户身份调用。
2. **站点集成 Open API**：`/api/v1/upstream/*`，用于两个 Dujiao-Next 站点之间的上游商品采购、订单同步与回调。
3. **管理后台 API**：`/api/v1/admin/*`，仅官方文档明确列出的管理接口在本文列出；完整管理后台接口并未在上述前台 API 文档中全部公开。
4. **Telegram Channel API**：`/api/v1/channel/*`，属于本 Bot 当前适配的后台配置同步接口，不能与官方用户前台 API 或站点集成 Open API 混为一谈。

**不应把所有接口都使用同一种 Token 或签名方式。** 每个 API 家族的认证方式和响应结构不同。

## 1. 用户前台 API

官方文档：[User 前台 API 文档](https://dujiao-next.com/api/frontend-api)

### 1.1 基础约定

- API Base Path：`/api/v1`
- 完整地址示例：`https://shop.example.com/api/v1`
- 登录用户接口：`Authorization: Bearer <user_token>`
- 无需登录接口：不携带 Bearer Token。
- 分页参数通常为 `page`、`page_size`，官方约定默认第 1 页、每页 20 条，最大 100 条。

成功响应：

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

失败响应：

```json
{
  "status_code": 400,
  "msg": "请求参数错误",
  "data": {
    "request_id": "request-id"
  }
}
```

客户端必须同时检查 HTTP 状态码和 JSON 中的 `status_code`。

### 1.2 无需登录的公开接口

| Method | Path | 说明 | 主要参数 |
| --- | --- | --- | --- |
| GET | `/public/config` | 站点公开配置、语言、币种、支付渠道、验证码及第三方登录公开配置 | 无 |
| GET | `/public/products` | 商品列表 | `page`、`page_size`、`category_id`、`search` 等以版本文档为准 |
| GET | `/public/products/:slug` | 商品详情 | Path：`slug` |
| GET | `/public/posts` | 文章/公告列表 | `page`、`page_size`、`type=blog/notice` |
| GET | `/public/posts/:slug` | 文章/公告详情 | Path：`slug` |
| GET | `/public/banners` | 首页或指定位置 Banner | `position`、`limit` |
| GET | `/public/categories` | 商品分类列表 | 无 |
| GET | `/public/captcha/image` | 获取图片验证码挑战 | 无 |
| POST | `/public/affiliate/click` | 上报推广链接点击 | `affiliate_code`、`visitor_key`、`landing_path`、`referrer` |

公开配置中的支付渠道、验证码和第三方登录配置属于前端可公开信息；不要将服务器密钥或支付私钥放入公开响应。

### 1.3 认证与登录接口（无需已有登录态）

| Method | Path | 说明 | 主要参数/说明 |
| --- | --- | --- | --- |
| POST | `/auth/send-verify-code` | 发送邮箱验证码 | `email`、`purpose=register/reset`、可选 `captcha_payload` |
| POST | `/auth/register` | 邮箱注册 | 邮箱、验证码、密码及验证码载荷；以官方文档为准 |
| POST | `/auth/login` | 邮箱密码登录 | 邮箱、密码及可能需要的验证码 |
| POST | `/auth/login/verify-2fa` | 完成登录 TOTP 二次验证 | 登录挑战 Token 与 TOTP 验证码 |
| POST | `/auth/password/reset` | 重置密码 | 邮箱、验证码、新密码 |
| POST | `/auth/telegram/login` | Telegram 登录 | Telegram 用户资料、`auth_date`、`hash` |
| POST | `/auth/google/login` | Google 登录 | Google Identity Services 的 credential |
| POST | `/auth/google/redirect/intent` | 创建 Google Redirect 登录意图 | 空 JSON；返回一次性 state |
| POST | `/auth/google/redirect/callback` | Google form_post 回调 | Google 直接提交的表单，不应由前端手工调用 |
| POST | `/auth/google/redirect/exchange` | 交换 Redirect 登录结果 | 空 JSON；浏览器需携带同源 Cookie |

说明：

- Telegram 登录首次成功且没有绑定站内账号时，官方文档说明系统可自动创建账号。
- Google 登录可能返回 TOTP challenge，需要继续调用 `/auth/login/verify-2fa`。
- Google Redirect 流程的 state/handoff 有时效及一次性消费要求，并依赖官方文档说明的 Redis 能力。
- 不要自行信任浏览器端解码出的 Google ID Token 声明，必须由服务端验证。

### 1.4 登录用户资料与账号安全接口（需要 Bearer Token）

| Method | Path | 说明 |
| --- | --- | --- |
| GET | `/me` | 获取当前用户资料 |
| GET | `/me/login-logs` | 查询登录日志 |
| GET | `/me/telegram` | 获取 Telegram 绑定状态 |
| POST | `/me/telegram/bind` | 绑定 Telegram |
| DELETE | `/me/telegram/unbind` | 解绑 Telegram |
| POST | `/me/email/send-verify-code` | 发送更换邮箱验证码 |
| POST | `/me/email/change` | 更换/绑定邮箱 |
| PUT | `/me/password` | 修改密码 |
| GET | `/me/google` | 获取 Google 绑定状态 |
| POST | `/me/google/bind` | 绑定 Google |
| DELETE | `/me/google/unbind` | 解绑 Google |

安全限制：

- Telegram/Google 解绑通常要求账号仍有其他可用登录方式，避免账号失去全部登录入口。
- 邮箱修改可能受 `email_change_mode` 控制。
- 密码修改可能受 `password_change_mode` 控制；首次第三方登录且未设置密码的用户可能无需旧密码。
- 登录日志包含 IP、UA 等个人信息，应限制访问和保存范围。

### 1.5 用户订单与支付接口（需要 Bearer Token）

| Method | Path | 说明 |
| --- | --- | --- |
| POST | `/orders/preview` | 预览订单金额 |
| POST | `/orders` | 创建用户订单 |
| GET | `/orders` | 订单列表 |
| GET | `/orders/:order_no` | 订单详情 |
| POST | `/orders/:order_no/cancel` | 取消订单 |
| GET | `/orders/:order_no/fulfillment/download` | 下载交付内容 |
| POST | `/payments` | 创建支付单 |
| POST | `/payments/:id/capture` | 捕获/确认支付结果 |
| GET | `/payments/latest` | 获取订单最新待支付记录 |

关键规则：

- 订单标识统一使用字符串 `order_no`，不再依赖订单自增 ID。
- 订单预览/创建请求通常包含 `items`、可选 `coupon_code`、`manual_form_data`、`affiliate_code`。
- `items[]` 至少需要 `product_id` 和正整数 `quantity`；具体 SKU 字段以部署版本的官方文档为准。
- `GET /orders/:order_no` 返回的订单可能包含 `fulfillment` 和 `children`，子订单也可能有独立交付信息。
- 支付创建使用 `order_no` 与 `channel_id`；支付状态应以服务端最终状态为准。
- 交付下载接口可能返回敏感账号、卡密或其他交付数据，必须保护响应和下载链接。

### 1.6 游客订单与支付接口（无需 Bearer Token）

游客订单访问凭证为 `email + order_password`。

| Method | Path | 说明 |
| --- | --- | --- |
| POST | `/guest/orders/preview` | 游客订单金额预览 |
| POST | `/guest/orders` | 游客创建订单 |
| GET | `/guest/orders` | 游客订单列表（需游客凭证参数） |
| GET | `/guest/orders/:order_no` | 游客订单详情 |
| GET | `/guest/orders/:order_no/fulfillment/download` | 游客下载交付内容 |
| POST | `/guest/payments` | 游客创建支付单 |
| POST | `/guest/payments/:id/capture` | 游客捕获支付结果 |
| GET | `/guest/payments/latest` | 游客获取最新待支付记录 |

游客订单创建/预览请求通常包含：

```json
{
  "email": "buyer@example.com",
  "order_password": "replace-with-private-password",
  "items": [
    {
      "product_id": 1001,
      "quantity": 1,
      "fulfillment_type": "manual"
    }
  ],
  "coupon_code": "OPTIONAL",
  "manual_form_data": {}
}
```

游客查询接口需要邮箱、订单查询密码及订单号等参数。请勿在 URL、代理日志或公开截图中暴露查询密码。

### 1.7 官方前台文档中涉及的推广接口

| Method | Path | 认证 | 说明 |
| --- | --- | --- | --- |
| POST | `/public/affiliate/click` | 无需登录 | 上报推广点击 |
| POST | `/affiliate/open` | 用户 Bearer Token | 开通推广 |
| GET | `/affiliate/dashboard` | 用户 Bearer Token | 推广看板 |
| GET | `/affiliate/commissions` | 用户 Bearer Token | 佣金记录 |
| GET | `/affiliate/withdraws` | 用户 Bearer Token | 提现记录 |
| POST | `/affiliate/withdraws` | 用户 Bearer Token | 申请提现 |
| GET | `/affiliate/products/:id/rates` | 用户 Bearer Token | 查询商品及 SKU 生效返利比例 |

下单相关接口可带 `affiliate_code` 进行推广归因。佣金状态、提现状态和比例规则以官方文档及商城后台设置为准。

### 1.8 官方前台文档中的管理后台接口（仅列出该文档明确公开的子集）

管理接口需要管理员 Token，部分接口还要求 `system_admin` 权限。

| Method | Path | 说明 |
| --- | --- | --- |
| GET | `/admin/settings/telegram-auth` | 获取 Telegram 登录配置 |
| PUT | `/admin/settings/telegram-auth` | 更新 Telegram 登录配置 |
| POST | `/admin/products` | 创建商品（支持多 SKU） |
| PUT | `/admin/products/:id` | 更新商品（支持多 SKU） |
| GET | `/admin/settings/affiliate` | 获取推广设置 |
| PUT | `/admin/settings/affiliate` | 更新推广设置 |
| GET | `/admin/affiliates/users` | 推广用户列表 |
| GET | `/admin/affiliates/commissions` | 佣金记录列表 |
| GET | `/admin/affiliates/withdraws` | 提现申请列表 |
| POST | `/admin/affiliates/withdraws/:id/reject` | 拒绝提现申请 |
| POST | `/admin/affiliates/withdraws/:id/pay` | 标记提现已打款 |
| GET | `/admin/settings/google-auth` | 获取 Google 登录配置 |
| PUT | `/admin/settings/google-auth` | 更新 Google 登录配置 |

**范围限制：** 以上不是完整的管理后台 API 清单。官方前台 API 页面只补充列出这些管理接口；商品、订单、支付、用户、系统设置等其他后台管理路由，应以对应版本源码路由注册为准，本文不猜测未公开路径。

## 2. 站点集成 Open API（上游采购）

官方文档：[Site Integration Open API](https://dujiao-next.com/en/api/integration-open-api)

该 API 用于站点 A 从站点 B 采购上游商品。基础路径：

```
https://<upstream-site-domain>/api/v1/upstream
```

### 2.1 认证方式

请求头：

| Header | 说明 |
| --- | --- |
| `Dujiao-Next-Api-Key` | 上游站点生成并审核启用的 API Key |
| `Dujiao-Next-Timestamp` | Unix 时间戳（秒） |
| `Dujiao-Next-Signature` | HMAC-SHA256 小写十六进制签名 |

签名原文：

```text
{METHOD}\n{PATH}\n{TIMESTAMP}\n{BODY_MD5}
```

计算规则：

1. 对请求体原始字节计算 MD5，得到小写十六进制；空请求体使用空字符串的 MD5。
2. PATH 是完整请求路径（含 `/api/v1/upstream`），不包含域名和 Query。
3. 按方法、路径、时间戳、Body MD5 的顺序以 LF 换行拼接。
4. 使用 API Secret 作为 HMAC-SHA256 密钥，输出小写十六进制。

官方文档说明时间戳容差为 ±60 秒，API Key 必须处于审核通过且启用状态，关联用户也必须处于正常状态。

### 2.2 上游采购接口

| Method | Path（相对 upstream 根路径） | 说明 |
| --- | --- | --- |
| POST | `/ping` | 连通性检查，同时返回站点、协议版本、钱包余额、币种及会员等级 |
| GET | `/categories` | 获取上游商品分类 |
| GET | `/products` | 获取上游商品列表 |
| GET | `/products/:id` | 获取上游商品详情 |
| POST | `/orders` | 创建采购订单并自动使用上游钱包支付 |
| GET | `/orders/:id` | 查询上游采购订单 |
| POST | `/orders/:id/cancel` | 取消上游采购订单 |

### 2.3 下游回调接口

| 方向 | Method | Path | 说明 |
| --- | --- | --- | --- |
| 上游站点 B → 下游站点 A | POST | `/api/v1/upstream/callback` | 推送上游订单状态及交付内容 |

回调内容和签名/校验规则必须按官方站点集成文档实现，不要把回调 URL 与上游 API 请求地址混用。

### 2.4 关键业务约束

- 上游采购发生在支付后，应异步处理，不要阻塞终端用户结账。
- 映射上游商品必须等待上游回调完成交付，不允许下游擅自进行本地人工/自动交付。
- 取消操作应先向上游确认；上游不可取消或取消失败时，不应在下游擅自取消/退款。
- 上游采购失败时，应将下游订单标记为异常并交由管理员处理，不应自动本地取消/退款。
- 使用同一 API Key 和同一 `downstream_order_no` 创建订单应具备幂等性，重复请求返回已有订单信息。

### 2.5 上游订单状态

| 状态 | 说明 |
| --- | --- |
| `pending_payment` | 待支付 |
| `paid` | 已支付，等待履约 |
| `fulfilling` | 履约中 |
| `partially_delivered` | 部分交付 |
| `delivered` | 已交付 |
| `completed` | 已完成 |
| `canceled` | 已取消 |

上游回调中 `delivered/completed` 会映射为下游已交付，`canceled` 映射为下游已取消；其他状态按协议传递。

### 2.6 常见错误

| error_code | HTTP | 说明 |
| --- | --- | --- |
| `missing_auth_headers` | 401/403 | 缺少认证头 |
| `invalid_timestamp` | 401/403 | 时间戳格式错误 |
| `timestamp_expired` | 401/403 | 时间戳超出允许范围 |
| `invalid_signature` | 401/403 | 签名验证失败 |
| `invalid_api_key` | 401/403 | API Key 无效或已禁用 |
| `user_disabled` | 401/403 | API Key 关联用户被禁用 |
| `bad_request` | 400 | 参数错误 |
| `invalid_callback_url` | 400 | 回调 URL 不合法 |
| `sku_unavailable` | 400 | SKU 不存在或不可用 |
| `product_unavailable` | 400 | 商品不可用 |
| `product_not_found` | 404 | 商品不存在 |
| `order_not_found` | 404 | 订单不存在 |
| `insufficient_balance` | 402 | 钱包余额不足 |
| `insufficient_stock` | 409 | 库存不足 |
| `payment_failed` | 200 | 钱包支付失败，响应中 `ok=false` |

Open API 使用 `{ "ok": true, ... }` / `{ "ok": false, "error_code": "...", "error_message": "..." }` 响应格式，不使用前台 API 的 `status_code/data` envelope。

## 3. 本 Telegram Bot 使用的 Channel API 适配接口

> 本节是当前仓库 `channel_api.go` 中的适配实现说明，不代表它属于官方公开的 User Frontend API 或 Site Integration Open API。

基础路径：

```
{MALL_BASE_URL}/api/v1/channel
```

环境变量：

| 变量 | 说明 |
| --- | --- |
| `MALL_BASE_URL` | 商城根地址 |
| `MALL_CHANNEL_KEY` | Channel Key |
| `MALL_CHANNEL_SECRET` | Channel Secret |
| `BOT_LICENSE_KEY` | 预留授权字段；当前适配器未实现许可证验证 |

当前代码使用的路径：

| Method | Path | 说明 |
| --- | --- | --- |
| GET | `/telegram/config` | 同步 Telegram Bot 后台配置 |
| POST | `/telegram/heartbeat` | 上报 Bot 心跳 |

认证头：

- `Dujiao-Next-Channel-Key`
- `Dujiao-Next-Channel-Timestamp`
- `Dujiao-Next-Channel-Signature`

签名原文格式与上游 Open API 类似：

```text
{METHOD}\n{REQUEST_PATH}\n{TIMESTAMP}\n{BODY_MD5}
```

其中 REQUEST_PATH 为 `/api/v1/channel/...`。当前适配器使用 Channel Secret 进行 HMAC-SHA256。

心跳上报字段包括 `bot_version`、`webhook_status`、`machine_code`、`license_status`、`license_expires_at`、`warnings`。当前代码在未配置授权字段时报告 `not_configured`；配置了 `BOT_LICENSE_KEY` 也只报告 `unverified`，因为尚未实现许可证验证端点。心跳成功不代表授权验证成功。

## 4. 本 Bot 已调用的前台接口补充说明

当前仓库 `mall_api.go` 实际调用的用户前台接口包括：

| Method | Path | Bot 用途 |
| --- | --- | --- |
| POST | `/auth/telegram/login` | Telegram 用户登录 |
| GET | `/me` | 获取用户资料 |
| GET | `/orders` | 订单列表 |
| GET | `/orders/:order_no` | 订单详情 |
| POST | `/orders/preview` | 订单预览 |
| POST | `/order/payment-channels` | 查询订单支付渠道 |
| POST | `/orders/create-and-pay` | 创建订单并支付 |
| POST | `/payments` | 创建支付 |
| POST | `/payments/:id/capture` | 捕获支付 |
| GET | `/wallet` | 钱包余额 |
| GET | `/wallet/transactions` | 钱包交易记录 |
| POST | `/wallet/payment-channels` | 钱包充值渠道 |
| POST | `/wallet/recharge` | 创建钱包充值 |
| POST | `/wallet/recharge/payments/:id/capture` | 捕获充值支付 |
| POST | `/gift-cards/redeem` | 兑换礼品卡 |
| GET | `/affiliate/dashboard` | 推广看板 |
| POST | `/affiliate/open` | 开通推广 |
| GET | `/affiliate/commissions` | 佣金记录 |
| GET | `/affiliate/withdraws` | 提现记录 |
| POST | `/affiliate/withdraws` | 申请提现 |
| GET | `/public/config` | 获取站点配置 |
| GET | `/public/categories` | 商品分类 |
| GET | `/public/products` | 商品列表 |
| GET | `/public/products/:slug` | 商品详情 |

**兼容性提示：** 上表中钱包、礼品卡、部分支付渠道及创建支付组合接口是当前 Bot 代码所使用的路径。它们不一定全部出现在官方当前公开的 User Frontend API 页面中；请以你安装的 Dujiao-Next 版本实际路由和接口说明为准，不要仅凭本 Bot 的调用代码推断所有版本均支持。

## 5. 版本变更与兼容性

官方前台 API 文档记录的 2026-03-31 变更包括：

- 订单、订单项和履约记录不再向 Public API 返回自增 ID，统一以 `order_no` 作为订单标识。
- 订单详情从旧的 ID 路由改为 `GET /orders/:order_no`。
- 订单取消改为 `POST /orders/:order_no/cancel`。
- 交付下载改为 `GET /orders/:order_no/fulfillment/download`。
- 游客订单详情及下载路由同步使用 `order_no`。
- `POST /payments`、`GET /payments/latest` 使用 `order_no`，不再使用 `order_id`。
- 部分内部字段从公开 DTO 中移除，并新增会员折扣、钱包支付、线上支付、退款金额等字段。

升级客户端前应阅读官方变更日志，避免依赖已移除字段或旧路由。

## 6. 安全要求

- 不要公开 Telegram Bot Token、用户 Bearer Token、Channel Secret、上游 API Secret、管理员 Token。
- 不要将订单交付内容、卡密、邮箱密码、礼品卡码、提现账户等敏感数据写入公开日志或 Git 仓库。
- 生产环境使用 HTTPS。
- 上游 API Secret、Channel Secret 只能放在服务端安全配置中。
- 对登录、验证码、订单创建、支付、提现及回调实施适当的频率限制和审计。
- 支付成功、退款、订单取消和交付完成必须以服务端确认结果为准。

## 7. 官方参考资料与源码

| 资料 | 地址 | 用途 |
| --- | --- | --- |
| User 前台 API 文档（简体中文） | https://dujiao-next.com/api/frontend-api | 前台公开 API、认证、订单、支付、游客及部分 Admin 接口 |
| Site Integration Open API | https://www.dujiao-next.com/en/api/integration-open-api | 站点间上游采购、签名、回调 |
| Dujiao-Next 主项目 | https://github.com/dujiao-next/dujiao-next | 后端、前台、管理后台源码 |
| Dujiao-Next 文档仓库 | https://github.com/dujiao-next/document | 官方文档源码 |
| 本 Bot 前台 API 客户端 | ../mall_api.go | 本 Bot 实际使用的商城前台接口 |
| 本 Bot Channel API 适配 | ../channel_api.go | 本 Bot 的 Channel 配置同步和心跳实现 |
| 本项目 README | ../README.md | 部署与配置说明 |

---

**范围声明：** “完整”在本文中指官方当前公开 API 文档所覆盖的接口家族与本 Bot 已使用接口的完整索引，不等于 Dujiao-Next 后端所有内部路由的穷举。若要生成某个具体版本的全部路由清单，需要以该版本 `api/internal/router/router.go` 及各 handler 注册代码为准。
