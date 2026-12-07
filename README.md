# Dujiao-Next Telegram Bot

面向 [Dujiao-Next](https://github.com/dujiao-next/dujiao-next) 商城的独立 Telegram Bot 集成项目，使用 Go 开发，通过 Telegram Bot API 与商城接口交互。

**作者：ChatGPT**

> **项目状态：开发中（WIP）**
>
> 本项目尚未完成全面测试，可能存在 Bug 或兼容性问题。建议仅在测试环境体验；用于正式环境前，请自行验证功能并备份数据库。

## 🖼️ 界面预览

<p align="center">
  <img src="https://i.ibb.co/LX07jrZZ/Screenshot-2026-1207-103529.png" alt="Telegram Bot 界面预览 1" width="420">
  <br>
  <img src="https://i.ibb.co/m55dpCG8/Screenshot-20261207-103600.jpg" alt="Telegram Bot 界面预览 2" width="420">
</p>

## ✨ 主要功能

- **多语言**：简体中文、繁体中文、English。
- **商品与下单**：分类浏览、商品详情、SKU、库存、会员价及订单创建。
- **人工交付**：支持自定义表单收集资料，订单完成后自动推送交付结果。
- **自动发货**：自动推送交付内容，内容较多时可发送 TXT 文件。
- **订单管理**：订单列表、状态查询、支付状态刷新及取消待支付订单。
- **钱包**：余额查询、固定或自定义金额充值、交易记录。
- **推广返利**：推广数据、邀请链接分享、佣金记录及提现申请。
- **礼品卡**：在 Bot 内提交礼品卡兑换。
- **后台配置**：同步商城名称、简介、封面、菜单和帮助中心内容。
- **Mini App**：支持读取后台配置的 Mini App 地址。
- **消息体验**：主要菜单页面支持原地编辑消息，减少重复消息。

实际可用功能取决于商城版本、后台配置及支付渠道。

## 🧰 环境要求

- Ubuntu / Debian 或其他 Linux 系统
- Docker Engine 和 Docker Compose
- Telegram Bot Token（通过 [@BotFather](https://t.me/BotFather) 创建）
- Dujiao-Next 商城地址

## 🚀 Docker 部署

### 1. 获取项目

```bash
git clone https://github.com/xiaoxingmian/Dujiao-NextBot.git
cd Dujiao-NextBot
```

### 2. 配置环境变量

```bash
cp .env.example .env
nano .env
```

至少配置：

```dotenv
TELEGRAM_BOT_TOKEN=你的Telegram_Bot_Token
MALL_BASE_URL=https://你的商城域名

MALL_CHANNEL_KEY=
MALL_CHANNEL_SECRET=

SHOP_NAME=
SHOP_DESCRIPTION=
SHOP_COVER_URL=
CURRENCY_SYMBOL=¥
DATABASE_PATH=./data/bot.db
```

说明：
- `MALL_BASE_URL` 填写商城根地址，不要添加 `/api/v1`。
- `MALL_CHANNEL_KEY` 和 `MALL_CHANNEL_SECRET` 使用商城后台提供的 Telegram Channel 专用凭据。
- 不要将 Token、Secret 或 `.env` 提交到 GitHub。

### 3. 启动

```bash
docker compose up -d --build
```

查看日志：

```bash
docker compose logs -f --tail=100
```

### 4. 更新

使用源码构建：

```bash
cd /opt/dujiao-bot
git pull --ff-only
docker compose up -d --build
```

使用 GHCR 预构建镜像：

```bash
cd /opt/dujiao-bot
docker compose pull
docker compose up -d --force-recreate --no-build
```

### 常用命令

```bash
docker compose ps       # 查看运行状态
docker compose restart  # 重启
docker compose down     # 停止并移除容器
```

数据库保存在项目的 `data` 目录。更新或迁移前请先备份，不要随意删除该目录。

## ⚙️ 商城后台配置

在 Dujiao-Next 后台配置 Telegram Channel、菜单、帮助中心及 Mini App。

- 首页封面使用 `basic.cover_url`，也可通过 `SHOP_COVER_URL` 设置备用图片。
- 推广返利开关、最低提现金额和提现渠道由商城公开配置提供。
- 人工交付商品可配置 `manual_form_schema`，由 Bot 收集下单资料。
- 菜单功能以当前 Bot 已支持的动作映射为准。

接口说明见 [docs/api.md](./docs/api.md)。

## 🔐 安全与数据

- 请妥善保管 Telegram Bot Token、Channel Secret 和用户数据。
- 建议定期备份 `data` 目录及 SQLite 数据库。
- 公开日志或截图前，请遮挡 Token、用户资料和订单隐私信息。
- 本项目当前未实现授权许可证验证接口；相关日志不代表许可证验证通过。

## ⭐ 官方正版授权

如需使用官方维护的 Telegram Bot 产品，建议购买 Dujiao-Next 官方正版授权：

**[官方购买页面](https://dujiao-next.com/services/telegram-bot)**

| 项目 | 说明 |
| --- | --- |
| 售价 | 288 USDT |
| 授权类型 | 一次性授权 |
| 更新支持 | 持续更新、功能迭代与版本升级 |

价格及授权条款以官方页面为准。本仓库是独立社区实现，不包含官方产品授权，也不代表官方产品的交付或售后服务。

## 📄 许可证

本项目采用 **GNU GPL v3.0（GPL-3.0-only）** 发布。使用、修改和再分发时请遵守许可证条款，详见 [LICENSE](./LICENSE)。

## 免责声明

本项目为独立社区实现，与 Dujiao-Next 官方付费 Telegram Bot 产品无隶属或授权关系。使用者应自行确认商城 API、支付服务及业务流程符合适用法律和服务条款。
