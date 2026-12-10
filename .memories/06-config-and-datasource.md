# 配置与数据库

内置日历精灵由后端 `AI_API_KEY/AI_BASE_URL/AI_MODEL/AI_TIMEOUT_SECONDS/AI_CHAT_RATE_LIMIT` 配置；默认关闭，密钥只在服务端。模型需支持 OpenAI 兼容 function tools。实际服务连通尚待部署者配置验证；配置校验见 `config.go`，方案见 ADR-0005。

侧栏补充版本要求兼容模型同时支持 SSE `stream=true`；代理需逐片转发，不缓存或缓冲。未新增配置或迁移；接口非流式 JSON 模式仍兼容既有客户端。

.env.example、internal/config/config.go为字段依据，cmd入口加载.env且OS优先；测试不自动读.env。scripts/init-local.py仅补缺失配置/随机APP_SECRET，不输出值。

| 配置 | 作用 |
| --- | --- |
| HTTP_ADDR/PUBLIC_URL | 默认本机8080；公开origin，支持http/https，远程HTTPS要求COOKIE_SECURE=true |
| MYSQL_HOST/PORT/DATABASE/USER/PASSWORD/TLS | 普通启动必需；远程TLS=true；UTC/utf8mb4池在database/mysql.go |
| APP_SECRET | 至少32字节，验证码HMAC所需；本地生成，不提交、不轮换重启 |
| COOKIE_SECURE | 远程true，回环HTTP开发false |
| OIDC_ISSUER_URL/CLIENT_ID/CLIENT_SECRET/PROVIDER_NAME | Optional single-provider OpenID Connect email login; the first three must be configured together and the exact callback is derived from PUBLIC_URL |
| AI_TRUST_NGROK_PROXY | Trust a local ngrok agent for AI endpoints. Requires a loopback IP, an HTTPS public origin, and Secure cookies. See `internal/config/config.go` and `internal/httpserver/agent.go`. |
| SMTP_HOST/PORT/FROM/TLS/USER/PASSWORD | 默认回环Mailpit1025；远程TLS或STARTTLS验证证书 |
| MYSQL_ROOT_PASSWORD | 可选Compose建库用，应用不读 |
| DATEME_MYSQL_TEST | 显式1启用真实集成，只允许*_test库 |

本机独立MySQL127.0.0.1:13316，.local/mysql-data；dateme为正常空业务库，dateme_test/dateme_e2e_test为合成联调，dateme_service_test为可清理fixture集成。正常账号无DDL、测试库权限独立，不连接团队生产数据。

Schema version 9 adds `oauth_logins.client_mode`/`app_challenge` and `oauth_handoffs` for PKCE-bound native app OIDC handoff (`dateme://auth/callback` + `POST /api/auth/oidc/exchange`).
Schema version 8 adds `push_devices` and `push_tasks` for optional Firebase Cloud
Messaging (FCM HTTP v1) offline mobile push delivery (`FCM_CREDENTIALS_FILE` or
`FCM_PROJECT_ID` / `FCM_CLIENT_EMAIL` / `FCM_PRIVATE_KEY`; disabled when unset).
Schema version 7 adds friend alias columns on `friendships`; schema version 6
adds `system_notifications` and `email_notifications` user preferences (both
default `FALSE`) and makes `notices.mail_id` nullable when email notifications
are disabled. Startup checks the schema version. Region and default visibility
are user preferences. External TLS database access remains untested.
