# Dujiao-Next 官方 API 文档

本文档独立整理 **Dujiao-Next 官方公开 API**，不描述本 Telegram Bot 自己的业务 API。官方 API 会随商城版本变化，使用前请对照官方文档及你部署版本的源码。

## 1. API 家族与范围

| API 家族 | Base Path | 用途 | 认证 |
| --- | --- | --- | --- |
| 用户前台 API | `/api/v1` | 商城用户前台、移动端、第三方客户端 | 公开接口或用户 Bearer Token |
| 站点集成 Open API | `/api/v1/upstream` | Dujiao-Next 站点之间的上游采购、订单与回调 | API Key + HMAC-SHA256 |
| 管理后台 API | `/api/v1/admin` 等 | 管理后台操作 | 管理员认证；仅官方文档明确公开的接口在本文列出 |

**重要：** 官方公开的 User Frontend API 文档覆盖前台 API，并只额外列出部分管理接口；它并未声称列出管理后台全部内部路由。因此本文件不会凭空编造未公开的 Admin API。完整管理端路由需针对具体版本检查官方后端源码的路由注册和 handler。

## 2. 用户前台 API

官方文档：[Dujiao-Next User 前台 API（简体中文）](https://dujiao-next.com/api/frontend-api)

### 2.1 通用约定

- Base URL：`https://<shop-domain>/api/v1`
- 用户认证：`Authorization: Bearer <user_token>`
- JSON 请求：`Content-Type: application/json`
- 成功业务码：`status_code = 0`
- 分页参数：`page`、`page_size`；官方通用约定默认 page=1、page_size=20，最大 100。
- 分页响应可能包含 `pagination.page`、`page_size`、`total`、`total_page`。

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
    "request_id": "REQUEST_ID"
  }
}
```

必须同时检查 HTTP 状态码与 `status_code`。业务失败时读取 `msg`，并记录 `data.request_id` 用于排查。

### 2.2 公共接口（无需登录）

| Method | Path | 说明 | 参数 |
| --- | --- | --- | --- |
| GET | `/public/config` | 站点公开配置：语言、币种、联系方式、脚本、支付渠道、验证码、Telegram/Google 登录公开配置等 | 无 |
| GET | `/public/products` | 商品列表 | `page`、`page_size` 及官方文档列出的筛选参数 |
| GET | `/public/products/:slug` | 商品详情 | Path：`slug` |
| GET | `/public/posts` | 文章/公告列表 | `page`、`page_size`、`type=blog/notice` |
| GET | `/public/posts/:slug` | 文章/公告详情 | Path：`slug` |
| GET | `/public/banners` | Banner 列表 | 位置、数量等参数以文档为准 |
| GET | `/public/categories` | 商品分类 | 无 |
| GET | `/public/captcha/image` | 图片验证码挑战 | 无 |
| POST | `/public/affiliate/click` | 推广点击上报 | `affiliate_code`、`visitor_key`、`landing_path`、`referrer` |

商品对象可能包含多语言标题/描述、价格、图片、标签、购买限制、交付类型、库存、SKU、活动价和会员价格。具体字段以当前官方 DTO 为准。

### 2.3 认证接口（无需已有用户 Token）

| Method | Path | 说明 |
| --- | --- | --- |
| POST | `/auth/send-verify-code` | 发送邮箱验证码 |
| POST | `/auth/register` | 邮箱注册 |
| POST | `/auth/login` | 邮箱密码登录 |
| POST | `/auth/login/verify-2fa` | 完成登录 TOTP 二次验证 |
| POST | `/auth/forgot-password` | 忘记密码/发起重置 |
| POST | `/auth/reset-password` | 提交密码重置 |
| POST | `/auth/telegram/login` | Telegram 登录 |
| POST | `/auth/google/login` | Google 登录 |
| POST | `/auth/google/redirect/intent` | 创建 Google Redirect 登录意图 |
| POST | `/auth/google/redirect/callback` | Google form_post 回调 |
| POST | `/auth/google/redirect/exchange` | 交换 Redirect 登录结果 |

验证码、密码、Google/Telegram 参数按官方字段定义传递。Google Redirect 流程依赖一次性 state/handoff 与同源 Cookie；不要跳过服务端身份验证。

### 2.4 用户资料与账号管理（需要 Bearer Token）

| Method | Path | 说明 |
| --- | --- | --- |
| GET | `/me` | 当前用户资料 |
| GET | `/me/login-logs` | 登录日志 |
| GET | `/me/telegram` | Telegram 绑定状态 |
| POST | `/me/telegram/bind` | 绑定 Telegram |
| DELETE | `/me/telegram/unbind` | 解绑 Telegram |
| POST | `/me/email/send-verify-code` | 更换邮箱前发送验证码 |
| POST | `/me/email/change` | 更换/绑定邮箱 |
| PUT | `/me/password` | 修改密码 |
| GET | `/me/google` | Google 绑定状态 |
| POST | `/me/google/bind` | 绑定 Google |
| DELETE | `/me/google/unbind` | 解绑 Google |

### 2.5 用户订单与支付（需要 Bearer Token）

| Method | Path | 说明 |
| --- | --- | --- |
| POST | `/orders/preview` | 订单价格预览 |
| POST | `/orders` | 创建订单 |
| GET | `/orders` | 订单列表；支持分页及官方列出的状态/订单号筛选 |
| GET | `/orders/:order_no` | 订单详情 |
| POST | `/orders/:order_no/cancel` | 取消订单 |
| GET | `/orders/:order_no/fulfillment/download` | 下载交付内容 |
| POST | `/payments` | 创建支付单 |
| POST | `/payments/:id/capture` | 捕获/确认支付结果 |
| GET | `/payments/latest` | 查询订单最新待支付记录 |

订单创建/预览常用字段：

- `items`：商品项，含 `product_id`、`quantity`，SKU 等字段按官方 DTO。
- `coupon_code`：优惠码，可选。
- `manual_form_data`：人工交付表单提交值，可选。
- `affiliate_code`：推广联盟 ID，可选。

支付创建使用 `order_no` 和 `channel_id`。支付状态需由服务端确认，不应只凭支付页面跳转判定成功。

订单详情可能包含父订单及 `children` 子订单；父订单和子订单都可能包含 `fulfillment`。交付数据属于敏感信息。

### 2.6 游客订单与支付（无需 Bearer Token）

游客订单访问凭证为 `email + order_password`。

| Method | Path | 说明 |
| --- | --- | --- |
| POST | `/guest/orders/preview` | 游客订单预览 |
| POST | `/guest/orders` | 游客创建订单 |
| GET | `/guest/orders` | 游客订单列表 |
| GET | `/guest/orders/:order_no` | 游客订单详情 |
| GET | `/guest/orders/:order_no/fulfillment/download` | 游客下载交付内容 |
| POST | `/guest/payments` | 游客创建支付单 |
| POST | `/guest/payments/:id/capture` | 游客捕获支付结果 |
| GET | `/guest/payments/latest` | 游客最新待支付记录 |

游客创建/预览通常需提交邮箱、订单查询密码和商品项。查询密码应妥善保管，不要写入 URL 日志或公开截图。

### 2.7 推广返利接口

| Method | Path | 认证 | 说明 |
| --- | --- | --- | --- |
| POST | `/public/affiliate/click` | 无 | 推广点击上报 |
| GET | `/affiliate/dashboard` | Bearer | 推广看板 |
| POST | `/affiliate/open` | Bearer | 开通推广 |
| GET | `/affiliate/commissions` | Bearer | 佣金记录 |
| GET | `/affiliate/withdraws` | Bearer | 提现记录 |
| POST | `/affiliate/withdraws` | Bearer | 申请提现 |
| GET | `/affiliate/products/:id/rates` | Bearer | 查询商品及 SKU 的有效返利比例 |

订单预览/创建接口可附带 `affiliate_code`。推广功能开启、用户状态、商品参与条件和返利比例优先级以官方规则为准。

### 2.8 管理后台接口（官方前台 API 文档明确列出的子集）

以下接口使用管理员 Token；部分操作要求 `system_admin` 权限。

| Method | Path | 说明 |
| --- | --- | --- |
| GET | `/admin/settings/telegram-auth` | 获取 Telegram 登录配置 |
| PUT | `/admin/settings/telegram-auth` | 更新 Telegram 登录配置 |
| POST | `/admin/products` | 创建商品（支持多 SKU） |
| PUT | `/admin/products/:id` | 更新商品（支持多 SKU） |
| GET | `/admin/settings/affiliate` | 获取推广设置 |
| PUT | `/admin/settings/affiliate` | 更新推广设置 |
| GET | `/admin/affiliates/users` | 推广用户列表 |
| GET | `/admin/affiliates/commissions` | 佣金记录 |
| GET | `/admin/affiliates/withdraws` | 提现申请 |
| POST | `/admin/affiliates/withdraws/:id/reject` | 拒绝提现 |
| POST | `/admin/affiliates/withdraws/:id/pay` | 标记提现已付款 |
| GET | `/admin/settings/google-auth` | 获取 Google 登录配置 |
| PUT | `/admin/settings/google-auth` | 更新 Google 登录配置 |

这不是完整 Admin API 清单。Dujiao-Next 后台还包含其他管理业务，但其完整路由需按指定版本源码核对。

## 3. 站点集成 Open API（上游采购）

官方文档：[Site Integration Open API](https://www.dujiao-next.com/en/api/integration-open-api)

### 3.1 基础地址与响应

Base URL：

```
https://<upstream-site-domain>/api/v1/upstream
```

成功：

```json
{
  "ok": true
}
```

失败：

```json
{
  "ok": false,
  "error_code": "error_code_here",
  "error_message": "human readable message"
}
```

与前台 API 的 `status_code/data` 响应格式不同。

### 3.2 认证与签名

请求头：

| Header | 说明 |
| --- | --- |
| `Dujiao-Next-Api-Key` | 上游站点发放的 API Key |
| `Dujiao-Next-Timestamp` | Unix 时间戳（秒） |
| `Dujiao-Next-Signature` | HMAC-SHA256 小写十六进制 |

签名原文：

```text
{METHOD}\n{PATH}\n{TIMESTAMP}\n{BODY_MD5}
```

- METHOD：大写 HTTP 方法。
- PATH：完整请求路径，不含域名和 Query，例如 `/api/v1/upstream/products`。
- TIMESTAMP：与请求头完全一致。
- BODY_MD5：请求体原始字节的 MD5 小写十六进制；空请求体使用空字符串 MD5。
- 使用 API Secret 作为 HMAC-SHA256 密钥。
- 官方文档要求时间戳偏差在 ±60 秒内，API Key 已审核启用，关联用户状态正常。

### 3.3 上游端点

| Method | Path | 说明 |
| --- | --- | --- |
| POST | `/ping` | 连接检查，返回站点、协议版本、API 用户钱包余额、币种及会员等级 |
| GET | `/categories` | 上游分类 |
| GET | `/products` | 上游商品列表 |
| GET | `/products/:id` | 上游商品详情 |
| POST | `/orders` | 创建采购订单并从上游钱包扣款 |
| GET | `/orders/:id` | 查询采购订单 |
| POST | `/orders/:id/cancel` | 取消采购订单 |

这些路径均相对于 `/api/v1/upstream`。

### 3.4 下游回调

| 方向 | Method | Path | 说明 |
| --- | --- | --- | --- |
| 上游站点 → 下游站点 | POST | `/api/v1/upstream/callback` | 推送采购订单状态与交付信息 |

回调请求字段、签名校验和重试规则请严格按官方站点集成 API 文档和具体版本实现。

### 3.5 业务约束

- 用户支付后，上游采购异步执行，不阻塞下游结账。
- 映射商品必须等待上游回调交付，禁止本地再进行人工/自动履约。
- 取消采用 upstream-first：上游取消失败或不允许取消时，下游不得擅自取消或退款。
- 采购失败应标记异常并交由管理员处理，不应自动本地取消/退款。
- 同一 API Key 和同一 `downstream_order_no` 应支持幂等创建。

### 3.6 上游订单状态

| 状态 | 说明 |
| --- | --- |
| `pending_payment` | 待支付 |
| `paid` | 已支付 |
| `fulfilling` | 履约中 |
| `partially_delivered` | 部分交付 |
| `delivered` | 已交付 |
| `completed` | 已完成 |
| `canceled` | 已取消 |

### 3.7 常见错误码

| error_code | 说明 |
| --- | --- |
| `missing_auth_headers` | 缺少认证头 |
| `invalid_timestamp` | 时间戳格式错误 |
| `timestamp_expired` | 时间戳过期 |
| `invalid_signature` | 签名错误 |
| `invalid_api_key` | API Key 无效/禁用 |
| `user_disabled` | API Key 关联用户不可用 |
| `bad_request` | 请求参数错误 |
| `invalid_callback_url` | 回调 URL 不合法 |
| `sku_unavailable` | SKU 不可用 |
| `product_unavailable` | 商品不可用 |
| `product_not_found` | 商品不存在 |
| `order_not_found` | 订单不存在 |
| `insufficient_balance` | 上游钱包余额不足 |
| `insufficient_stock` | 库存不足 |
| `payment_failed` | 上游钱包扣款失败 |

## 4. 版本兼容与安全

### 4.1 订单标识变更（2026-03-31）

官方前台 API 变更：

- Order、OrderItem、Fulfillment 不再公开自增 ID，使用 `order_no`。
- 订单详情改为 `GET /orders/:order_no`。
- 取消订单改为 `POST /orders/:order_no/cancel`。
- 交付下载改为 `GET /orders/:order_no/fulfillment/download`。
- 游客订单详情及下载路由同样使用 `order_no`。
- 支付创建和 latest 查询参数由 `order_id` 改为 `order_no`。
- DTO 移除若干内部字段，并新增会员折扣、钱包支付、线上支付、退款金额等字段。

### 4.2 安全建议

- 不要公开用户 Bearer Token、管理员 Token、API Key、API Secret。
- 交付内容、订单查询密码、卡密和个人资料均应按敏感数据处理。
- 生产环境必须使用 HTTPS。
- 支付、取消、退款和履约状态以服务端最终结果为准。
- 不要依赖旧版订单 ID 路由或已移除的 DTO 字段。

## 5. 官方资料

- [Dujiao-Next User 前台 API 文档（简体中文）](https://dujiao-next.com/api/frontend-api)
- [Dujiao-Next Site Integration Open API](https://www.dujiao-next.com/en/api/integration-open-api)
- [站点对接说明](https://dujiao-next.com/api/integration-guide)
- [Dujiao-Next 主项目源码](https://github.com/dujiao-next/dujiao-next)
- [Dujiao-Next 官方文档仓库](https://github.com/dujiao-next/document)

> 本文“官方 API”范围是当前官方公开文档覆盖的前台 API、站点集成 Open API，以及公开文档明确列出的部分 Admin 接口。未公开的内部/完整 Admin 路由必须按目标版本源码审计，不能仅凭接口命名推测。
