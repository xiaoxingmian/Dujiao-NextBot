# Dujiao-Next Telegram Bot

面向 [Dujiao-Next](https://github.com/dujiaoshop/dujiao-next) 商城的独立 Telegram Bot 集成项目，使用 Go 开发，可通过 Telegram 与商城 API 交互。

> 本项目为独立的社区实现，并非 Dujiao-Next 官方付费 Telegram Bot 产品。实际可用功能取决于商城版本、API 配置及支付服务商。

## 功能

### 商城首页与语言
- 首次使用时选择简体中文、繁体中文或英文。
- 首页展示商城名称、简介、欢迎语及封面图。
- 配置封面图时，将图片、首页文字和操作按钮合并为一条 Telegram 消息；图片发送失败时回退为文字消息。
- 展示 Telegram 用户资料、钱包余额、已完成订单数和累计消费。
- 支持从后台 Channel 配置读取首页展示内容。

### 商品与下单
- 浏览商品分类及分页商品列表。
- 查看商品详情并选择 SKU。
- 根据商品的 `manual_form_schema` 动态生成人工交付表单。
- 支持必填校验，以及文本、电话、邮箱、数字、下拉选择、单选和多选等字段。
- 保存表单进度和已填写内容，支持上一步、修改及恢复会话。
- 通过 Dujiao-Next API 获取实时订单预览并创建订单。
- 支持支付渠道选择；在商城接口支持的情况下使用钱包余额抵扣。

### 订单、支付与通知
- 查看订单列表、订单详情和交付内容。
- 对支持的待支付订单刷新支付状态或重新选择支付方式。
- 持久化支付到期提醒。
- 定时检查符合条件的订单状态，并在状态变化时向用户发送 Telegram 通知。

### 钱包与推广
- 支持钱包余额查询及商城接口提供的钱包支付能力。
- 支持推广功能激活及推广数据面板，包括推广码、点击、有效订单、转化和佣金等数据。
- 支持通过已认证的商城接口兑换礼品卡。

### 后台 Channel 配置
- 使用商城 Telegram Channel Key 和 Secret 对 Channel API 请求进行签名认证。
- 定期同步后台 Telegram Bot 配置，并向商城上报心跳。
- 读取后台配置的商城名称、简介、封面、欢迎语及帮助中心内容。
- 帮助中心支持标题、介绍、帮助条目启用状态和排序。
- 根据后台配置生成菜单项；当前支持的菜单动作以代码中的菜单动作映射为准，不能识别的动作不会自动变成可用功能。
- 当前适配器尚未实现授权许可证验证接口，因此日志中的 `license=not_configured` 或 `license=unverified` 不代表许可证已验证通过。

## 环境要求

- Ubuntu、Debian 或其他支持 Docker 的 Linux 系统
- Docker Engine
- Docker Compose 插件（`docker compose` 命令）
- Telegram Bot Token（通过 [@BotFather](https://t.me/BotFather) 创建）
- Dujiao-Next 商城地址
- Go 1.23 或更高版本（仅本地非 Docker 运行需要）

## 使用 Docker Compose 部署

以下以 Ubuntu VPS 为例。

### 1. 安装 Docker

如果服务器尚未安装 Docker，请先按照 [Docker 官方安装文档](https://docs.docker.com/engine/install/) 安装 Docker Engine 和 Compose 插件。

确认安装：

```bash
docker --version
docker compose version
```

### 2. 下载项目

```bash
git clone https://github.com/xiaoxingmian/Dujiao-NextBot.git
cd Dujiao-NextBot
```

### 3. 创建环境配置文件

```bash
cp .env.example .env
nano .env
```

至少填写 Telegram Bot Token 和商城地址：

```dotenv
TELEGRAM_BOT_TOKEN=填写你的Telegram_Bot_Token
MALL_BASE_URL=https://你的商城域名

MALL_CHANNEL_KEY=
MALL_CHANNEL_SECRET=
BOT_LICENSE_KEY=

SHOP_NAME=
SHOP_DESCRIPTION=
SHOP_COVER_URL=
CURRENCY_SYMBOL=¥
DATABASE_PATH=/app/data/bot.db
```

说明：
- `MALL_BASE_URL` 填写商城网站根地址，例如 `https://shop.example.com`，不要在末尾添加 `/api/v1`。
- `MALL_CHANNEL_KEY` 和 `MALL_CHANNEL_SECRET` 应填写商城后台为 Telegram Channel 集成提供的专用凭据，不是前端 API Token。
- `BOT_LICENSE_KEY` 为预留授权配置；当前代码尚未实现许可证验证接口。
- `SHOP_NAME`、`SHOP_DESCRIPTION`、`SHOP_COVER_URL` 是本地展示备用配置。已成功同步的后台配置可覆盖相应展示内容。
- `SHOP_COVER_URL` 应为 Telegram 服务器可访问的公开 HTTP/HTTPS 图片地址。
- `DATABASE_PATH` 在 Compose 部署中由容器环境设置为 `/app/data/bot.db`，数据保存在项目目录的 `data` 文件夹。
- 应妥善保管 `.env`，不要将 Token、Channel Secret 或其他凭据提交到 GitHub。

### 4. 启动机器人

```bash
docker compose up -d --build
```

### 5. 查看运行日志

```bash
docker compose logs -f --tail=100
```

正常启动时应能看到 Telegram Bot 启动日志。配置了 Channel 凭据且认证成功时，还会看到 Channel 认证、配置版本和心跳上报信息。

按 `Ctrl+C` 可以退出日志查看，不会停止容器。

### 6. 更新机器人

进入项目目录执行：

```bash
cd /opt/dujiao-bot
git pull --ff-only
docker compose up -d --build
```

如果项目放在其他目录，请将上面的路径替换为实际目录。

### 7. 停止机器人

```bash
docker compose down
```

此命令不会删除项目目录中的 `data` 数据。不要随意删除该目录，否则可能丢失用户设置、会话和提醒记录。

## 本地运行（不使用 Docker）

```bash
git clone https://github.com/xiaoxingmian/Dujiao-NextBot.git
cd Dujiao-NextBot
cp .env.example .env
```

根据实际环境设置环境变量。程序直接读取进程环境变量，不会自动加载本地 `.env` 文件。可使用 shell 导入：

```bash
set -a
. ./.env
set +a
go mod download
go run .
```

默认 SQLite 数据库路径为 `./data/bot.db`。请确保运行用户有权限创建和写入该目录，并在重启或升级时保留数据目录。

## 环境变量

| 变量 | 是否必需 | 说明 |
| --- | --- | --- |
| `TELEGRAM_BOT_TOKEN` | 是 | 从 @BotFather 获取的 Telegram Bot Token |
| `MALL_BASE_URL` | 商城功能需要 | Dujiao-Next 商城根地址，例如 `https://shop.example.com` |
| `MALL_CHANNEL_KEY` | 可选 | 后台 Telegram Channel 专用 Key |
| `MALL_CHANNEL_SECRET` | 可选 | 后台 Telegram Channel 专用 Secret |
| `BOT_LICENSE_KEY` | 可选/预留 | 授权配置；当前适配器未实现许可证验证 |
| `SHOP_NAME` | 可选 | 商城名称备用值 |
| `SHOP_DESCRIPTION` | 可选 | 商城简介备用值 |
| `SHOP_COVER_URL` | 可选 | 公开可访问的封面图片地址 |
| `CURRENCY_SYMBOL` | 可选 | 货币符号，默认 `¥` |
| `DATABASE_PATH` | 可选 | SQLite 文件路径；Compose 中固定使用 `/app/data/bot.db` |

## Channel API 说明

当以下三个变量均已设置时，程序会启用 Channel 客户端：

- `MALL_BASE_URL`
- `MALL_CHANNEL_KEY`
- `MALL_CHANNEL_SECRET`

客户端通过商城 Channel API 获取 Telegram Bot 配置，并定期上报心跳。请求使用 Channel Key、Unix 时间戳和 HMAC-SHA256 签名。

若日志显示 Channel 认证失败，请检查：
1. 商城域名是否正确，且 VPS 能访问。
2. Key 和 Secret 是否来自商城后台的 Telegram Channel 配置。
3. 商城服务端是否已启用对应 Channel API。
4. VPS 系统时间是否准确。

配置同步成功不等于许可证验证成功。当前适配器没有实现许可证验证端点，不应将心跳成功理解为授权已通过。

## 数据与备份

Docker Compose 将主机目录 `./data` 挂载到容器的 `/app/data`。SQLite 数据库和运行状态保存在该目录中。

建议定期备份：

```bash
cd /opt/dujiao-bot
mkdir -p backups
cp data/bot.db "backups/bot-$(date +%Y%m%d-%H%M%S).db"
```

备份文件同样包含用户及订单会话相关数据，应限制访问权限并妥善保存。

## 常见问题

### 容器启动后立即退出
查看日志：

```bash
docker compose logs --tail=100
```

### 编译失败
先确认代码已更新，再重新构建：

```bash
git pull --ff-only
docker compose build --no-cache
```

请根据日志中的具体 Go 文件和行号定位错误，不要通过删除功能代码来绕过编译错误。

### 封面图片不显示
- 图片地址必须能被 Telegram 服务器从公网访问。
- 检查后台封面配置是否为空或为无效路径。
- 相对路径需要以商城根地址为基础补全；完整 HTTP/HTTPS 地址应保持原样。
- 查看发送日志中的 Telegram API 错误信息。

### Channel 配置无法同步
确认 `MALL_BASE_URL`、`MALL_CHANNEL_KEY`、`MALL_CHANNEL_SECRET` 已正确填写，并查看：

```bash
docker compose logs --tail=100 | grep -i channel
```

### 数据库无法写入
确认主机上的 `data` 目录存在，并且容器运行用户有权限读写。不要在未备份数据库的情况下删除数据目录。

## API 集成

本项目通过 Dujiao-Next 前端 API（`/api/v1`）与商城交互，用户认证流程使用 Telegram 登录相关凭据。商品人工表单从商品的 `manual_form_schema` 读取，并在订单预览及结账流程中提交 `manual_form_data`。

参考资料：
- [Dujiao-Next 前端 API 文档](https://dujiao-next.com/api/frontend-api)
- [Dujiao-Next 项目仓库](https://github.com/dujiaoshop/dujiao-next)

不同商城版本、服务端配置及支付渠道可能存在差异。若某个接口不可用，或商城要求 CAPTCHA 等额外验证，相关操作可能需要在商城网页端完成。

## 开发与检查

```bash
gofmt -w .
go test ./...
go build ./...
```

## 安全提示

- 不要将 `.env`、Telegram Token、Channel Secret、许可证密钥或用户 Token 提交到公开仓库。
- 生产环境使用 HTTPS。
- 限制 VPS、数据库文件和备份文件的访问权限。
- 定期备份 `data` 目录，并验证备份可恢复。
- 不要在公开截图或日志中泄露认证凭据。

## 免责声明

本项目为独立社区实现，与 Dujiao-Next 官方付费 Telegram Bot 产品无隶属或授权关系。使用者需自行确认商城 API、支付服务和相关业务流程符合适用法律及服务条款。

## 许可证

请参阅仓库中的 LICENSE 文件（如有）。
