# API 文档

本项目提供两份独立 API 文档，请根据用途阅读：

## 1. Dujiao-NextBot 项目 API

[project-api.md](./project-api.md)

说明本 Telegram Bot 项目自身实际调用的 API，包括：

- Bot 如何调用 Dujiao-Next 用户前台接口
- Telegram 登录签名
- 订单、商品、支付、钱包、礼品卡和推广接口
- 本项目适配的 Telegram Channel API
- Channel HMAC-SHA256 签名、配置同步和心跳

## 2. Dujiao-Next 官方 API

[dujiao-next-api.md](./dujiao-next-api.md)

独立整理 Dujiao-Next 官方公开 API，包括：

- 用户前台 API
- 游客订单与支付 API
- 用户账号与推广 API
- 官方文档公开的部分管理后台 API
- 站点集成 Open API（上游采购、订单、回调）
- 认证、签名、版本兼容与安全规范

官方参考：

- [User 前台 API 文档](https://dujiao-next.com/api/frontend-api)
- [Site Integration Open API](https://www.dujiao-next.com/en/api/integration-open-api)

**说明：** Dujiao-Next 官方公开文档没有完整列出全部内部管理后台路由；官方 API 文档会明确标注公开范围，不虚构未公开接口。
