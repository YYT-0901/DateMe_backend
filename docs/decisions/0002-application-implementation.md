# ADR-0002：原型落地与可靠业务事务

状态：已实现，2026-11-26。来源：U1～U9、R1～R3、原型确认；实际路径见下文。延续 ADR-0001 的 Go/MySQL/GORM 约束。

## 工程组织与页面

保留标准 HTTP、HTML 入口和原生 JavaScript，不增加 SPA 框架、Node 构建、Redis 或消息中间件。`web/templates/app.html` 加载 `web/static/{model,api,app}.js`、CSS 和 `web/messages/ui-zh-CN.js`。后者集中中文界面、渲染与交互控制，所有用户文本经 HTML 转义；`web/messages/zh-CN.json` 保存服务端通知文案。`model.js` 仅处理日期和服务端投影，没有种子业务数据或写操作。

为让日程、预约、版本、权限和通知共享清楚的事务边界，首版采用 `internal/service`，按 `auth/friends/calendar/booking/state/notification` 文件分职责；替换初始化的五个候选业务包，避免循环依赖和只转发的接口。HTTP 仍独立在 `internal/httpserver/api.go`。日后有实际复杂度时再拆包。

## 数据、并发和审批

`migrations/0001_initial.sql` 明确建表，`-migrate` 由迁移账号运行；正常启动只检查版本、不自动改表。MySQL DDL 隐式提交，因此按可重入语句执行，末尾记录版本，使用同连接命名锁防止迁移并行；不声称整份 DDL 原子回滚。后续加新迁移，不改已应用的 0001。

所有涉及占用的写操作按用户 ID 排序 `SELECT FOR UPDATE` 用户保护行，然后校验当前状态、好友、开放范围和双方活动。区间为 `[start,end)`；任意合法分钟起始，持续正整数小时，UTC DATETIME(6)，IANA 地区显示，不设产品时长/未来天数上限。新活动和预约必须在未来。

确认/改期的冲突失效会通知第三个参与者，InnoDB 外键检查仍可能死锁；实际并发测试复现后，统一对 MySQL 1213 重试整个 GORM Transaction，最多额外 3 次，延迟 10/20/30ms，受 context 限制。不能只重试其中一条 SQL。其它错误不盲重试。

请求用 requester+clientKey 唯一约束和原始请求哈希幂等；批准改期不改原始哈希。正式版本仅追加，previous_id 串联；提案单独保存、一个预约一条待处理提案、批准时检查基准和时间。取消批准才删除活动占用，保留预约、版本和通知历史。

## 认证与权限

密码使用 [Go x/crypto Argon2id](https://pkg.go.dev/golang.org/x/crypto@v0.59.0/argon2)（固定 v0.59.0，Go 1.26 兼容）：64MiB、3 次、并行度 1、随机盐 16 字节、输出 32 字节，哈希并发上限 2。v1.12.1 起，注册密码至少 6 字符，最多 256 字节。OTP 为随机 6 位、10 分钟、至多 5 次、绑定邮箱/用途/challenge，保存带 APP_SECRET 的 HMAC，消费后清空哈希。发码有邮箱/IP 持久限流及 60 秒重发冷却；注册和密码登录也限流。没有密码恢复功能。

会话为随机 opaque token，数据库只存摘要；7 天，HttpOnly/SameSite=Lax，远程配置强制 Secure/HTTPS。已登录 POST 需 CSRF token，校验 Origin；不信任转发来的客户端 IP；JSON 请求体上限 32KiB。名称 80、活动标题 200、地点 500、备注 4000、申请原因 1000 字符，是首版输入边界。

日历 DTO 在服务器裁剪：无详情权只返回占用/已公开名称，不返回私人地点、备注、另一参与者、预约 ID 或其他人的 ACL。预约双方保有详情权；只有活动主人可改权限并获得授权成员清单。好友关系不传递。

## 消息与邮件

业务、版本、双方 Notice 和 MailTask 在同一 [GORM Transaction](https://gorm.io/docs/transactions.html) 提交。每个已提交业务事件都保留并发邮件，后续状态变化不能吞掉之前的提交/接受/拒绝/撤回/取消/过期通知。修改与取消申请、审批、拒绝及过期也双渠道通知。邮件文案标明这是历史事件，最新状态需登录查看。

worker 每秒轮询；发件任务有 1 分钟租约、SKIP LOCKED、多次自动恢复，最多 5 次失败尝试，退避 30/60/120/240/480 秒；本人可重试失败任务。SMTP 成功后清空待发正文；失效或消费后的 OTP 不投递，业务历史事件仍投递。固定 Message-ID 降低重复影响，但 SMTP 接收成功后进程崩溃仍可能重复，不能保证 exactly-once。sent 仅表示 SMTP 接受，不保证最终入箱。

本地使用 [Mailpit v1.34.0 官方发行](https://github.com/axllent/mailpit/releases/tag/v1.34.0)，[官方默认 SMTP1025/UI8025](https://mailpit.axllent.org/docs/install/)，实际绑定回环。它只捕获开发邮件，不向公网转发、不要求付费账号。真实免费服务商、域名与部署仍待定；远程 SMTP 代码要求 TLS/STARTTLS 验证证书，但未做公网实测。

验证与限制：`.tasks/implementation.md`；不引入未约定的清理/删除策略或付费资源。
