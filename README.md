# Dujiao-Next Telegram Bot

> <strong>⚠️ 项目状态：开发中（WIP）</strong>
>
> 本项目目前尚未开发完成，仍处于持续开发和调整阶段。**项目尚未经过全面、完整的测试，可能存在 Bug、功能异常、兼容性问题及其他未发现的问题。** README 中列出的功能不代表所有功能均已完成或验证可用。
>
> - 请勿将当前版本视为稳定版本。
> - 不建议未经充分测试就部署到正式生产环境。
> - 如需试用，请先在测试环境部署，并提前备份数据库及重要数据。
> - 使用过程中如遇到问题，欢迎提交 Issue 反馈；修复和功能完善将持续进行。

**作者：ChatGPT**


面向 [Dujiao-Next](https://github.com/dujiaoshop/dujiao-next) 商城的独立 Telegram Bot 集成项目，使用 Go 开发，通过 Telegram Bot API 与 Dujiao-Next 商城接口交互。

> 本项目是独立的社区实现，并非 Dujiao-Next 官方付费 Telegram Bot 产品。实际功能取决于商城版本、后台配置、API 可用性及支付服务商。

## 👨‍💻 作者与项目状态

- **作者：** ChatGPT
- **当前状态：** 尚未完成，仍在开发中。
- **测试状态：** 尚未完成全面测试，部分功能尚未经过真实环境验证。
- **已知风险：** 可能存在 Bug、功能不完整、接口兼容性问题及其他未知问题。
- **使用建议：** 当前版本仅建议用于开发、测试或体验。正式使用前请自行完成全面测试，并做好数据库和配置备份。

项目功能、文档和实现可能随开发进度发生变化。欢迎通过 GitHub Issues 反馈 Bug、提出建议或参与改进。

## ✨ 功能介绍

### 1. 首页与语言
- 首次使用 `/start` 时选择简体中文、繁体中文或 English。
- 选择语言后进入商城首页。
- 首页可展示商城名称、简介、欢迎语、封面图。
- 展示用户钱包余额、已完成订单数和累计消费。
- 首页封面图片来自后台 Telegram Channel 同步配置中的 `basic.cover_url`；也可使用环境变量 `SHOP_COVER_URL` 作为本地备用配置。
- 封面图片需为 Telegram 服务器可访问的公开 HTTP/HTTPS 图片地址。图片发送失败时会回退为文字消息。

### 2. 商品浏览与下单
- 浏览商品分类和分页商品列表；商品总数少于 5 个时隐藏分页栏，达到 5 个及以上时显示页码及可用的翻页按钮。
- 查看商品详情、价格、库存及 SKU。
- 已开通会员等级的用户登录后，商品列表、SKU 和下单确认页按商城返回的会员等级价格展示会员价。
- 库存展示遵循商城的精确数量、隐藏库存、区间库存（如 10-50、100+）配置，并支持 SKU 独立库存展示。
- 遵循商品最小购买数量和可用库存限制；库存不足起购数量时阻止继续下单。
- 人工交付商品与自动发货商品使用相同的商品浏览、规格选择、数量确认和下单流程，可直接在 Bot 内购买。
- 如果人工交付商品配置了 `manual_form_schema`，Bot 会按后台字段逐项收集用户资料；未配置表单的人工交付商品仍可直接下单。
- 表单文案支持简体中文、繁体中文和 English；字段支持必填校验，以及文本、电话、邮箱、数字、下拉选择、单选和多选等类型。
- 保存填写进度，支持上一步、修改及恢复会话；提交时将 `manual_form_data` 一并传给商城。
- 人工交付订单处理完成并且商城写入交付资料后，Bot 会自动推送交付结果；订单详情也支持查看父订单及子订单的交付内容。
- 调用商城接口获取订单预览并创建订单。
- 支付方式遵循商城后台配置：钱包余额支付或当前商品允许的在线支付渠道；仅允许余额支付的商品不展示在线渠道。
- 二维码支付会在聊天中发送二维码图片；USDT 支付同时展示收款地址、链上应付金额和网络信息。
- 跳转支付提供支付按钮，并支持查询支付状态、取消待支付订单；支付完成或取消后自动清理支付消息。
- 自动发货完成后自动推送交付资料；交付内容较多时以 TXT 文件发送。

### 3. 我的订单
- 查看真实商城订单，支持分页。
- 支持「全部」「代支付」「已完成」筛选。
- 订单列表展示商品名称、订单状态、金额和订单号。
- 点击订单进入订单状态页面，查看订单号、金额和当前状态。
- 可点击「🔄🔍查看订单状态」重新查询商城最新订单状态。
- 对支持的待支付订单，可刷新支付状态或重新选择支付方式。
- 支付提醒任务会持久化检查进度，并在符合条件的订单状态变化时发送 Telegram 通知。

### 4. 钱包与充值
- 查询商城真实钱包余额。
- 提供固定金额充值：¥10、¥20、¥50、¥100、¥200、¥500。
- 支持自定义充值金额，最多两位小数。
- 充值支付渠道由商城 `/wallet/payment-channels` 接口动态返回，不在 Bot 中写死支付渠道。
- 支持创建充值订单及查询充值支付状态。
- 查看钱包交易记录，包含充值、订单支付、退款、余额调整、礼品卡兑换等类型；支持分页。

### 5. 推广返利
- 查询推广开通状态，并支持申请开通。
- 展示联盟 ID、邀请链接、点击数、有效订单、转化率及佣金数据。
- 支持佣金记录、提现记录和申请提现流程。
- 支持通过 Bot 推广链接携带 `aff_推广码`；即使商城开启邀请码注册，推广归因仍保留并随订单提交。
- 「分享邀请链接」按钮直接打开 Telegram 分享界面，可选择好友或群组发送邀请链接，并使用当前用户的专属推广链接及多语言分享文案。
- 商城未启用推广返利时，点击「立即开通」会在聊天中发送「无权限访问」提示；推广开关状态读取商城公开配置。
- 商城开启邀请码注册时，新用户首次进入 Bot 需要提交邀请码；支持 `/start inv_邀请码` 邀请链接自动带入，也可发送 `/cancel` 取消。
- 已有网站账号可先在网站「个人中心 → 账号安全」绑定 Telegram，之后直接使用 Bot 登录，无需邀请码。
- 推广链接格式：`https://t.me/<Bot用户名>?start=aff_<推广码>`。
- 邀请码链接格式：`https://t.me/<Bot用户名>?start=inv_<邀请码>`，打开后自动带入邀请码完成注册。
- 推广归因和佣金结算以商城后端实际处理结果为准。
- 最低提现金额和可用提现渠道从商城公开配置动态读取，不在 Bot 中写死；最终审核以商城后台规则为准。

### 6. 礼品卡
- 提供礼品卡兑换入口。
- 通过商城已认证接口提交兑换请求。
- 兑换结果和余额变动以商城接口返回为准。

### 7. 后台 Channel 配置与帮助中心
- 使用商城 Telegram Channel Key 和 Secret 对 Channel API 请求进行签名认证。
- 定期同步后台 Telegram Bot 配置并上报心跳。
- 读取后台配置的商城名称、简介、封面、欢迎语、菜单及帮助中心内容。
- 帮助中心可读取后台设置的标题、介绍、帮助条目、启用状态和排序。
- 首页菜单按钮由后台配置生成；内置菜单动作以代码中的动作映射为准，不支持的动作不会自动变成可用功能。
- 从首页点击开始购物、我的订单、我的钱包、推广返利、礼品卡、切换语言和帮助中心等菜单时，支持在当前 Telegram 消息中更新页面，减少重复消息。
- Mini App 按钮可读取后台 `telegram_auth.mini_app_url` 配置；后台菜单项也可提供独立的 Web App URL。
- 当前适配器尚未实现授权许可证验证接口，因此日志中的 `license=not_configured` 或 `license=unverified` 不代表许可证已验证通过。

## 🧰 环境要求

- Ubuntu、Debian 或其他支持 Docker 的 Linux 系统
- Docker Engine
- Docker Compose 插件（使用 `docker compose` 命令）
- Telegram Bot Token（通过 [@BotFather](https://t.me/BotFather) 创建）
- Dujiao-Next 商城地址
- Go 1.23 或更高版本（仅本地非 Docker 运行需要）

## 🚀 Ubuntu VPS 部署（Docker Compose）

以下以 Ubuntu VPS 为例。

### 1. 安装 Docker

如果服务器尚未安装 Docker，请参考 [Docker 官方安装文档](https://docs.docker.com/engine/install/) 安装 Docker Engine 和 Compose 插件。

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

如果你已经将项目放在 VPS 的 `/opt/dujiao-bot` 目录，可直接进入该目录继续操作。当前部署也可使用 GHCR 预构建镜像：`ghcr.io/xiaoxingmian/dujiao-nextbot:latest`。

### 3. 配置环境变量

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
DATABASE_PATH=./data/bot.db
```

变量说明：

| 变量 | 是否必需 | 说明 |
| --- | --- | --- |
| `TELEGRAM_BOT_TOKEN` | 是 | 从 @BotFather 获取的 Telegram Bot Token |
| `MALL_BASE_URL` | 商城功能需要 | Dujiao-Next 商城根地址，例如 `https://shop.example.com` |
| `MALL_CHANNEL_KEY` | 可选 | 商城后台 Telegram Channel 专用 Key |
| `MALL_CHANNEL_SECRET` | 可选 | 商城后台 Telegram Channel 专用 Secret |
| `BOT_LICENSE_KEY` | 预留 | 授权配置；当前适配器未实现许可证验证接口 |
| `SHOP_NAME` | 可选 | 商城名称备用值 |
| `SHOP_DESCRIPTION` | 可选 | 商城简介备用值 |
| `SHOP_COVER_URL` | 可选 | 公开可访问的封面图片备用地址 |
| `CURRENCY_SYMBOL` | 可选 | 货币符号，默认 `¥` |
| `DATABASE_PATH` | 可选 | SQLite 数据库路径；Docker Compose 中容器使用 `/app/data/bot.db` |

注意：
- `MALL_BASE_URL` 填写商城网站根地址，不要在末尾添加 `/api/v1`。
- `MALL_CHANNEL_KEY` 和 `MALL_CHANNEL_SECRET` 必须使用商城后台为 Telegram Channel 集成提供的专用凭据，不是前端 API Token。
- `SHOP_NAME`、`SHOP_DESCRIPTION`、`SHOP_COVER_URL` 是本地备用配置；成功同步的后台配置可覆盖相应展示内容。
- 首页封面图优先检查后台 Channel 配置的 `basic.cover_url` 是否有值，以及该图片链接能否被 Telegram 从公网访问。
- Docker Compose 会将项目的 `./data` 目录挂载到容器的 `/app/data`，数据库保存在该持久化目录。
- 不要将 `.env`、Token 或 Secret 提交到 GitHub。

### 4. 启动机器人

```bash
docker compose up -d --build
```

### 5. 查看日志

```bash
docker compose logs -f --tail=100
```

按 `Ctrl+C` 只会退出日志查看，不会停止容器。

### 6. 更新机器人

进入项目目录执行：

```bash
cd /opt/dujiao-bot
git pull --ff-only
docker compose up -d --build
```

如果项目放在其他目录，请替换为实际路径。更新前建议先备份数据库。若使用 GHCR 预构建镜像更新，可在项目目录执行：

```bash
docker compose pull
docker compose up -d --force-recreate --no-build
```

该方式会拉取最新镜像并重建容器，不会主动删除 `./data` 数据目录。

### 7. 停止机器人

```bash
docker compose down
```

此命令不会删除项目目录中的 `data` 数据。不要随意删除该目录，否则可能丢失用户语言、会话和提醒记录。

### 8. 重启机器人

```bash
docker compose restart
```

## 🖥️ 后台配置说明

### 首页与封面
在 Dujiao-Next 后台的 Telegram Channel 配置中维护首页内容。首页封面对应同步配置字段 `basic.cover_url`。建议使用完整的 HTTPS 图片地址，并确认无需登录即可公开访问。

### 菜单与帮助中心
- 在后台配置 Telegram Bot 菜单项目、按钮标题和动作。
- 帮助中心标题、介绍和帮助条目由后台配置同步。
- 帮助条目可配置启用状态和显示顺序。
- 只有代码已映射的内置菜单动作才会触发 Bot 对应功能。

### Mini App
在后台 Telegram 认证配置中设置 `telegram_auth.mini_app_url`。后台菜单项使用 Web App 动作且没有单独 URL 时，Bot 会尝试使用该配置作为 Mini App 地址。

## 🗄️ SQLite 数据备份

Docker Compose 将主机目录 `./data` 挂载到容器的 `/app/data`。数据库和 Bot 运行状态保存在该目录。

建议定期备份：

```bash
cd /opt/dujiao-bot
mkdir -p backups
cp data/bot.db "backups/bot-$(date +%Y%m%d-%H%M%S).db"
```

备份文件包含用户资料、登录凭据及会话等敏感数据，请限制文件权限并妥善保管。迁移服务器时，应在停止 Bot 或使用 SQLite 一致性备份方式后再复制数据库。

## ❓ 常见问题与故障排查

### 容器启动后立即退出

```bash
docker compose logs --tail=100
```

检查日志中的环境变量缺失、数据库路径和配置错误。

### 更新后编译失败

```bash
git pull --ff-only
docker compose build --no-cache
```

根据日志中的 Go 文件和行号定位问题，不要直接删除功能代码绕过编译错误。

### Bot 无法连接商城

检查：
1. `MALL_BASE_URL` 是否为商城根地址。
2. VPS 是否能通过 HTTPS 访问商城。
3. 商城 API 是否正常，以及当前商城版本是否提供对应接口。
4. Bot 是否已完成用户登录授权。

### Channel 配置无法同步

确认 `MALL_BASE_URL`、`MALL_CHANNEL_KEY`、`MALL_CHANNEL_SECRET` 正确，并查看：

```bash
docker compose logs --tail=100 | grep -i channel
```

同时检查 VPS 系统时间是否准确。Channel 认证成功和心跳正常不等于许可证验证成功。

### 首页封面图不显示

- 检查后台同步配置的 `basic.cover_url` 是否为空。
- 检查图片 URL 是否为完整的 HTTP/HTTPS 地址。
- 确认 Telegram 服务器可从公网直接访问图片，无需登录、Cookie 或内网代理。
- 检查图片格式和 Telegram API 返回的错误日志。
- 如果后台没有配置封面，可在 `.env` 中设置 `SHOP_COVER_URL` 作为备用值。

### 钱包充值渠道没有显示

充值渠道由商城接口动态返回。请确认商城后台已启用支付渠道，并检查商城接口及 Bot 日志；Bot 不会凭空创建支付渠道。

### 数据库无法打开或写入

确认主机上的 `data` 目录存在且容器有权限读写：

```bash
mkdir -p data
docker compose logs --tail=100
```

不要在没有备份的情况下删除或覆盖数据库文件。

### 查看最近错误日志

```bash
docker compose logs --since=10m
```

## 🔌 API 集成说明

项目通过 Dujiao-Next 前端 API（`/api/v1`）及独立的 Telegram Channel API 与商城交互：

- 前端 API：商品分类、商品详情、订单查询、钱包余额、钱包交易记录、支付渠道等公开或用户认证接口。
- Channel API：使用 Channel Key、Secret 和 HMAC-SHA256 签名进行后台配置同步、心跳等集成操作。
- 人工交付表单：读取商品的 `manual_form_schema`，并在订单预览和结账流程中提交 `manual_form_data`。
- 订单、钱包充值、推广返利和礼品卡等业务结果，以商城后端实际响应为准。

详细接口说明：[`docs/api.md`](./docs/api.md)

参考资料：
- [Dujiao-Next 前端 API 文档](https://dujiao-next.com/api/frontend-api)
- [Dujiao-Next 项目仓库](https://github.com/dujiaoshop/dujiao-next)

不同商城版本、服务端配置和支付渠道可能存在差异。若接口不可用，或商城要求 CAPTCHA 等额外验证，相关操作可能需要在商城网页端完成。

## 🧪 开发与检查

本地开发环境需要 Go 1.23 或更高版本：

```bash
gofmt -w .
go test ./...
go build ./...
```

## 🔐 安全提示

- 不要将 `.env`、Telegram Bot Token、Channel Secret、用户 Token 或其他认证凭据提交到公开仓库。
- 生产环境建议使用 HTTPS。
- 限制 VPS SSH、数据库文件和备份文件的访问权限。
- 定期备份 `data` 目录，并确认备份可以恢复。
- 公开日志或截图前，先检查并遮挡 Token、用户信息和订单隐私数据。
- 请勿将生产数据库和备份文件放入公开 Web 目录。

## ⭐ 推荐购买官方正版 Telegram Bot 授权

如果你希望使用官方维护的 Telegram Bot 产品，建议优先购买 Dujiao-Next 官方正版授权，以获得官方持续更新与功能迭代支持。

**官方购买地址：** https://dujiao-next.com/services/telegram-bot

### 售价与服务周期

| 项目 | 说明 |
| --- | --- |
| 售价 | **288 USDT** |
| 授权类型 | 一次性授权 |
| 服务周期 | 一次性授权 |
| 更新支持 | 一次性授权，支持持续更新、功能迭代与版本升级 |

购买前请前往官方页面确认最新价格、授权范围及购买条款。官方正版授权与本仓库的独立社区实现是不同的产品；本仓库并不包含官方产品授权，也不代表官方产品的交付或售后服务。

## 免责声明

本项目为独立社区实现，与 Dujiao-Next 官方付费 Telegram Bot 产品无隶属或授权关系。使用者需自行确认商城 API、支付服务及相关业务流程符合适用法律和服务条款。

## 📄 许可证

本项目采用 **GNU 通用公共许可证第 3 版（GNU GPL v3.0，SPDX 标识：GPL-3.0-only）** 发布。

你可以依据 GPL-3.0 的条款使用、复制、修改和再分发本项目；分发本项目或其修改版本时，必须遵守 GPL-3.0 的要求，包括保留版权与许可证声明，并按许可证要求提供对应源代码。许可证完整条款请查看仓库根目录的 [LICENSE](./LICENSE) 文件。

- [GNU GPL v3.0 官方英文文本](https://www.gnu.org/licenses/gpl-3.0.html)
- [GPL v3.0 许可证说明](https://www.gnu.org/licenses/gpl-3.0-faq.html)
