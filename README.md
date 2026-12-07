# DateMe

给熟人留出见面时间。已按确认的 HTML 原型实现真实应用：邮箱密码/验证码登录、好友邀请确认、个人与好友日历、活动权限、开放时间、双方预约、改期版本链、取消审批、站内消息及 SMTP 发件箱。

后端使用 Go 1.26.11 标准 HTTP、MySQL 8.4 LTS 和 GORM 1.31.2。React + TypeScript + Vite 前端位于独立仓库 [DateMe_frontend](https://github.com/YYT-0901/DateMe_frontend)，构建产物由 Go 同源托管。前端构建需要 Node，Go 运行时读取生成的静态文件。见 [ADR-0004](docs/decisions/0004-react-frontend.md)。

## 构建前端

在后端目录运行以下命令。前端开发模式、端口配置与目录说明见同级 `DateMe_frontend/README.md`。

```powershell
# Run the clone command once if the sibling checkout is missing.
# git clone https://github.com/YYT-0901/DateMe_frontend.git ../DateMe_frontend
Push-Location ../DateMe_frontend
npm ci
npm run build
Pop-Location
```

从后端目录启动时自动使用同级前端的 `dist/`。部署时可指定 `-frontend <path-to-dist>`。后端每次打开页面时读取当前 `index.html`，原目录内重新构建完成后刷新页面即可。首次生成 `dist/`、替换整个目录或切换构建目录后需要重新启动 Go。

## 在这台机器启动

如果本机已准备好 `.env`、独立 MySQL（13316）、业务表和 Mailpit，可保留现有配置，在后端目录运行：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/local.ps1
```

打开 http://127.0.0.1:8080 。首次自行注册，在 http://127.0.0.1:8025 查看邮件中的真实随机验证码。邀请的朋友需先注册并接受邀请；可用两个浏览器窗口分别登录两个账号体验。新账号初始没有业务记录；联调虚拟数据只写入独立测试库，没有硬编码演示身份。

Ctrl+C 停止前台应用；本机数据库和 Mailpit 独立运行。`scripts/local.ps1 -ServicesOnly` 只准备依赖。此脚本使用忽略目录 `.local/` 中本机已下载的工具；其他机器按下一节准备。若 8080 已启动，直接打开即可。

Mailpit 只捕获本机开发邮件，不向公网发信。正式免费邮件商、域名、部署平台仍待选择；没有注册云服务或启用收费资源。

## 从干净环境安装

需要 Go 1.26.11、MySQL 8.4、SMTP；Python 3 仅用于生成本地密钥和测试。以下均在项目根目录执行：

```powershell
go mod download
python -X utf8 scripts/init-local.py
```

脚本在不存在时复制 `.env.example`，生成随机 APP_SECRET，不覆盖已有值或打印密钥。编辑 `.env` 的 MYSQL_*。保留密钥，重启不应重新生成。示例密码仅供回环开发。

可选 Docker Compose：

```powershell
docker compose up -d --wait mysql mailpit
go run ./cmd/dateme -migrate
go run ./cmd/dateme
```

Compose 的数据库用户对开发库有建表权限，可执行首次迁移。使用已有 MySQL 时，先由管理员建 utf8mb4 库及迁移账号，以该账号的 MYSQL_* 环境运行 `go run ./cmd/dateme -migrate`；随后切回仅有业务表 CRUD 权限的运行账号。参见 [迁移说明](migrations/README.md)。本机 dateme 库已经迁移，运行账号没有建表权限，无需再次迁移。

本分支增加迁移`0002_availability_rules.sql`。首次运行新版本前，使用迁移账号执行
`go run ./cmd/dateme -migrate`。迁移保留既有用户、活动和按日期开放区间。
新注册用户默认每天09:00–21:00开放。在偏好中勾选“不开放预约时间”可暂停默认开放，
两个时间框仍可编辑并保存。首页直接设置某一天的时间，优先于默认值，也支持当天关闭。

不使用 Docker 时可安装 [官方 Mailpit](https://mailpit.axllent.org/docs/install/)，本机运行示例：

```powershell
mailpit --smtp 127.0.0.1:1025 --listen 127.0.0.1:8025
```

正常启动必须有数据库、迁移和 APP_SECRET；缺失即退出，不降级为模拟。`-preview` 只供无数据库查看登录界面，不能注册/保存，`/readyz` 为503。正常模式 `/healthz` 为200，`/readyz` 真实探测数据库。远程运行需配置 PUBLIC_URL、HTTPS/Secure Cookie、MySQL TLS 和 SMTP TLS，当前没有验证公网部署。

## Firebase Cloud Messaging (FCM) 离线推送

DateMe 后端内置可选的 FCM HTTP v1 推送发送器（纯标准库 RS256 服务账号 JWT 鉴权，无额外外部 Go 依赖）与 `push_tasks` 发件箱队列。

在后端 `.env` 配置以下任一方式后重启 Go 即可启用：

```dotenv
# 推荐：指定从 Firebase Console 下载的服务账号私钥 JSON 文件（不要提交到仓库）
FCM_CREDENTIALS_FILE=.local/firebase-service-account.json

# 或直接通过环境变量注入
# FCM_PROJECT_ID=your-firebase-project-id
# FCM_CLIENT_EMAIL=firebase-adminsdk-xxx@your-firebase-project-id.iam.gserviceaccount.com
# FCM_PRIVATE_KEY="-----BEGIN PRIVATE KEY-----\n...\n-----END PRIVATE KEY-----\n"
```

启动新版本前，请先使用迁移账号执行 `go run ./cmd/dateme -migrate` 应用迁移 0008（创建 `push_devices` 与 `push_tasks` 表）。所有 FCM 配置留空时功能自动禁用，不影响正常启动与 WebSocket 实时推送。

## OpenID Connect login and registration v1.12.1

DateMe can expose one optional OpenID Connect provider for sign-in and
registration. Register the exact callback `<PUBLIC_URL>/api/auth/oidc/callback`
and set the issuer and client credentials on the backend. The provider name
controls the button label.

```dotenv
OIDC_ISSUER_URL=https://identity.example.com
OIDC_CLIENT_ID=<provider-client-id>
OIDC_CLIENT_SECRET=<provider-client-secret>
OIDC_PROVIDER_NAME=<login-button-label>
```

The provider must support discovery, Authorization Code flow, PKCE `S256`, and
an ID token containing `email` and `email_verified=true`. Configure an issuer
that is authoritative for the email addresses it asserts. A matching DateMe
account signs in directly. A new user chooses a display name and a DateMe
password (at least 6 characters) on a completion form that expires after 10
minutes. Subsequent sign-ins use the issuer and subject binding. With Google,
first-time linking and registration accept Gmail and verified Google Workspace
addresses. Other addresses can use DateMe's email-code flow.

Apply migration 0005 before starting the updated backend. The same client
credentials and callback URL apply to both flows.

## 日历精灵 v1.11.3

登录后点击右下角日历精灵图案，打开从右侧滑入的聊天侧栏（桌面可拖动左边缘调宽，手机全屏）。
小历以流式 Markdown 逐字回答，支持粗体、列表、代码和表格，可停止生成。可多轮询问系统功能、查询授权日历/好友/预约/消息，
并生成个人日程、好友预约、默认或当天开放时间的操作卡片。核对后点击“确认执行”才保存；
预约仍需好友确认。同卡片重复确认不会重复创建。聊天仅保留在当前页面内存。

在后端 `.env` 填写支持工具调用的 OpenAI 兼容服务配置，重启 Go：

```dotenv
AI_API_KEY=<在本机填写服务密钥>
AI_BASE_URL=https://your-provider.example/v1
AI_MODEL=<支持工具调用的模型名>
AI_TIMEOUT_SECONDS=40
AI_CHAT_RATE_LIMIT=10
```

Base URL 填 API 前缀，服务端自动追加 `/chat/completions`。模型需支持 function tools 和
`parallel_tool_calls=false` 和 `stream=true` 的 SSE 响应。远程服务必须 HTTPS，本机回环服务允许 HTTP。Key 与模型同时留空
时功能禁用并提示配置；已有环境变量优先于 `.env`。聊天和确认共用每账号每分钟限流。
只在后端配置密钥，不放入前端 `VITE_*`。对话和所需的授权查询数据会发给配置的 AI 服务；
模型可能出错，操作必须经卡片确认。详细方案见 [ADR-0005](docs/decisions/0005-calendar-sprite.md)。

聊天使用 `Accept: text/event-stream` 请求；反向代理需允许逐片转发，避免缓存或缓冲响应。
中断时保留已收到内容并标记未完成，不会将半截工具调用转换为操作卡片。

精灵浏览器验收脚本为 `scripts/check-assistant.cjs`，使用既有 `check-api.py` 在独立
`*_test` 库生成的 fixture。测试应用的 `AI_BASE_URL` 指向 `http://127.0.0.1:19083/v1`，
`AI_MODEL=sprite-tool-fixture`，Key 使用任意非空公开测试值。脚本自带本地模型协议模拟器，
不测试外部模型效果；需要可用的 Playwright、Chrome 和 `DATEME_E2E_DIR`，测试记录见
[v1.11.3 验证](.tasks/calendar-sprite-v1.11.3.md)。

## AI Integration v1.11.1

Apply migration 0003 using the migration account before starting the new
binary. Sign in and open **偏好设置 → AI 接入** to create a scoped token with an
email code and download the Skill ZIP. Configure the API base URL and the
token in the client’s secure secret facility. Call `GET /api/v1/me` to verify
the token, then use the OpenAPI contract shipped in the ZIP. A token-free ZIP
download is available from the same settings tab.

Loopback HTTP is supported for local development. For an HTTPS deployment that
terminates TLS at a loopback reverse proxy, bind DateMe to loopback, set the
HTTPS `PUBLIC_URL` and `COOKIE_SECURE=true`, enable
`AI_TRUST_LOOPBACK_PROXY=true`, and have the proxy overwrite
`X-Forwarded-Proto` and `X-Real-IP` while preserving the public Host header.
Optional rate limits and the token verifier key are documented in
`.env.example`. Keep the verifier key stable to preserve issued tokens.

For a local ngrok HTTP tunnel, set `AI_TRUST_NGROK_PROXY=true` in place of
`AI_TRUST_LOOPBACK_PROXY`. Keep DateMe bound to a loopback IP, use the ngrok
HTTPS origin for `PUBLIC_URL`, and preserve the public Host in ngrok. Restart
DateMe after changing these settings. DateMe uses the scheme and client IP
that ngrok appends to the forwarded headers.

## 检查与构建

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 check
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 build
.\bin\dateme.exe
```

等价命令：`go fmt ./...`、`go vet ./...`、`go test ./...`、`go build -trimpath -o bin/dateme.exe ./cmd/dateme`。脚本还支持 install/init/migrate/preview/run/test/integration。Linux/macOS 可用 Makefile，产物 `bin/dateme`。

默认 `go test` 跳过真实 MySQL 项。运行业务集成测试前，提供独立、以 `_test` 结尾的空库和仅限该测试库的 DDL/CRUD/CREATE TEMPORARY TABLES 权限，然后显式设置 OS 环境（测试不加载 .env）：

```powershell
$env:MYSQL_HOST='127.0.0.1'
$env:MYSQL_PORT='13316'
$env:MYSQL_DATABASE='dateme_service_test'
$env:MYSQL_USER='dateme'
$env:MYSQL_PASSWORD='dateme_local_only' # 仅本机公开开发示例
$env:MYSQL_TLS='false'
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 integration
```

集成测试显式迁移测试库，写入并清理自己创建的记录，验证真正的并发确认、字段权限、审批/版本链、回滚、开始边界、OTP/会话及发件恢复。结束后关闭该终端，避免把测试库配置带入正常启动。

真实 API/浏览器联调入口为 [scripts/check-api.py](scripts/check-api.py)、[scripts/check-browser.cjs](scripts/check-browser.cjs)，步骤见 [验证记录](.tasks/implementation.md)。浏览器验证才需要可选 Playwright；不作为应用运行依赖。项目已推送到 [GitHub](https://github.com/YYT-0901/DateMe)，远程 CI 以 [Actions](https://github.com/YYT-0901/DateMe/actions) 实际结果为准。Docker 路径本机未执行。

## 项目入口

| 路径 | 职责 |
| --- | --- |
| [AGENTS.md](AGENTS.md)、[.memories/README.md](.memories/README.md) | 正式 AI 协作和项目知识 |
| [docs/requirements/project.md](docs/requirements/project.md)、[AI Integration v1.11.1](docs/requirements/ai-integration-v1.11.1.md) | v0.4 业务基线与 v1.11.1 AI 接入 |
| [docs/requirements/open-questions.md](docs/requirements/open-questions.md) | 仍待明确的业务及外部接入 |
| [docs/architecture.md](docs/architecture.md) | 已实现架构、数据与 API |
| cmd/dateme/、internal/service/、internal/httpserver/ | 装配、业务事务、HTTP |
| 同级 `DateMe_frontend`、`web/` | React 界面、服务端通知文案与内置 Agent Skill |
| migrations/、scripts/ | 显式建表、运行及验证入口 |
| [.tasks/implementation.md](.tasks/implementation.md) | 本轮实际验证与限制 |
| [历史评审原型](https://github.com/YYT-0901/DateMe/tree/d484b95074e397687ce61f8fffe53170e8cfc3df/prototypes) | Git 历史保留的独立虚拟模拟 |

首版尚不提供密码找回、好友解除、待确认预约编辑、数据清理与账号删除。数据保留和备份政策待定，公网邮件/部署/恢复验收未完成；这些不影响已实现的本机预约闭环。
