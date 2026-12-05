# 架构

v1.11.3 内置精灵：`internal/httpserver/assistant.go` 使用浏览器会话/CSRF，`service/assistant*.go` 服务端调用兼容模型及白名单工具；只读复用授权 Agent 投影，写工具返回本人绑定签名卡片，确认后复用 ApplyAgentWrite。知识嵌入 `web/assistant.md`；无新表。依据 ADR-0005 与 SPR-001～006。

补充 SPR-007～010：右侧可调宽/手机全屏侧栏；fetch SSE → Go逐片Flush → 模型stream=true。`assistant_stream.go` 拼接工具增量并等待合法finish和[DONE]；取消沿context传递。中断轮次保留原始提问及部分回复，并标记未完成/未执行，以便继续补充；无可执行卡片。前端 Markdown 安全渲染和逐字效果见 `features/assistant/`。

正式详细入口 `docs/architecture.md`、`docs/decisions/0002-application-implementation.md`。

cmd/dateme 装配 config/database/migrations/service/httpserver。业务采用 internal/service 按文件分职责。React 构建产物通过 Go 同源加载 API，开发时由 Vite 代理。migrations/0001_initial.sql 含初始业务表及 schema 版本执行器，正常启动不改表。

确认/改期锁排序后的双方用户行、校验全部角色占用，原子写正式版本/占用/冲突失效/双方Notice+MailTask。MySQL1213整事务最多额外重试3次；实际并发复现与回归见service/integration_test.go。

state.go按首页、单成员日历、预约摘要、好友、消息和设置输出页面资源；首页只有成员名称和待处理计数，选择好友后才查询其当周日历。权限投影仍在服务器执行，无权不发私人详情/另一参与者/ACL；原型的纯客户端权限逻辑已替换。auth.go保存会话摘要、Argon2id密码、用途绑定OTP及限流；HTTP有Origin/CSRF和体积边界。

notification.go用MySQL outbox与租约恢复；SMTP在事务外，每个业务事件保留，失效OTP跳过。单机测试已完成，公网TLS链路、性能和恢复容量未验收。

`oauth.go` provides OpenID Connect discovery, Authorization Code with PKCE,
state and nonce verification, and account linking by verified email. An
existing user receives a first-party session at the callback. For a new user,
`oauth_registration.go` exchanges an expiring registration cookie and
the chosen password and display name for an account and session. Migrations
0004 and 0005 define the related tables.

`language.go` provides stateless per-request language resolution (`zh-CN` / `en`,
default `zh-CN`) via `context.Context` populated from the `X-DateMe-Language`
HTTP header in `httpserver/server.go`; language preference is stored in browser
`localStorage` rather than MySQL (no new migration). `web.Catalogs()` embeds
`web/messages/zh-CN.json` and `web/messages/en.json`, and
`web.AssistantKnowledgeFor(lang)` selects between `web/assistant.md` and
`web/assistant.en.md`.
