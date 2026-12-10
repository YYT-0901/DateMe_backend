# DateMe 已实现架构

2026-11-26，需求 v0.4。源码为准，关键取舍见 ADR-0002，验证见 `.tasks/implementation.md`。

`cmd/dateme → config/database/migrations → service → httpserver`。Go 提供 API，同源托管同级 `DateMe_frontend` 的 React 构建。状态及权限在服务器维护，MySQL 是业务事实源。通知文案、Agent Skill 与 tzdata 随 Go 二进制嵌入。见 [ADR-0004](decisions/0004-react-frontend.md)。

## 模块与数据

| 路径 | 已实现职责 |
| --- | --- |
| internal/service/models.go | 统一 Status、14 类业务模型 |
| auth.go / oauth.go | 注册、密码/OTP登录、可选OIDC验证邮箱登录、持久会话、限流 |
| friends.go | 既有账号邮箱邀请、受邀者确认、规范用户对好友 |
| calendar.go / availability.go | Activities, grants, occupancy; shared availability resolver, daily defaults and date overrides |
| booking.go | 提交/确认/拒绝/撤回、冲突失效、改期/取消提案和批准版本 |
| state.go | 首页/页面级只读资源、忙闲安全投影、参与者预约详情 |
| notification.go | 双方 Notice、SMTP outbox、租约/失败恢复/本人重试、到时过期 |
| internal/httpserver/api.go | JSON边界、认证Cookie、Origin/CSRF、状态码 |
| migrations/ | 显式SQL、版本检查/执行器，无AutoMigrate |

Core tables remain users, sessions, verifications, auth_buckets, friendships,
invitations, availabilities, bookings, activities, activity_grants,
booking_versions, proposals, mail_tasks, and notices. OIDC adds `oauth_logins`
for short-lived browser-bound transactions, `oauth_identities` for hashed
issuer/subject account bindings, `oauth_registrations` for verified emails
while a new user chooses a password, and `oauth_handoffs` for PKCE-bound
single-use tickets returning native mobile OAuth results to `dateme://auth/callback`.
Provider tokens are discarded. The migration SQL defines the foreign keys,
unique constraints, and indexes.

Migration 0002 adds `availability_rules` (owner/date primary key). Empty date
stores daily defaults; explicit dates support custom hours or closure. Effective
windows are calculated on demand in the owner's current timezone, using date
rules, legacy dated intervals, then daily defaults in that order. Calendar state
and booking validation share this resolver. Preferences and date writes lock the
same owner row used by booking transactions. No future rows are generated.

2026-11-27交互调整：注册事务为新账号写入09:00–21:00默认开放规则；偏好中关闭默认开放
仍保存起止分钟，状态接口返回原值供继续编辑。首页不展示开放方式选择，直接提交当天自定义
区间或关闭状态，优先级不变。无需新增迁移；已有用户明确配置不批量覆盖。

## 核心不变量

- 好友关系仅接受后建立、双向且不传递；活动详情授权不能代替好友关系。
- 日历无详情权只返回 busy/公开名称与起止；私有字段和另一参与者不发送。网页日历的已授权预约活动内提供预约人显示名，预约人不需要是查看者的好友。主人与该预约人必需详情权不可撤销；只有主人可改授权成员。
- 待确认无占用；确认/批准改期锁双方用户保护行、再查双方全部角色占用，区间 `[start,end)`，确认后使冲突待确认失效。原子写正式版本、占用、历史消息和发件任务。
- MySQL 外键死锁1213有界重试整个事务。并发测试覆盖同一用户在两次预约中分别作为主人/预约人。
- 改期提案单独持久化，一次一条，基于当前版本；批准重新验冲突后追加 previous_id 版本链。取消提案不释放时间，批准且尚未开始才释放，预约和版本历史保留。
- 用户地区IANA时区、UTC入库；可09:30开始、持续整小时，不设产品时长/天数上限。前端识别DST不存在/歧义时间并拒绝含糊输入，服务器最终校验时刻与占用。
- 每个已提交业务事件都给双方建立站内/邮件记录，后续状态不能吞掉先前邮件；SMTP失败不回滚业务。OTP过期/消费不再发送，SMTP已接收仍存在极小重复窗口，不承诺严格一次投递。

## API

| 方法/路径 | 作用 |
| --- | --- |
| GET /、/assets/… | React 页面与编译后的静态资源 |
| GET /healthz、/readyz | 存活、真实MySQL就绪 |
| POST /api/auth/code | 用途绑定的邮箱发码，只回challenge，不回验证码 |
| POST /api/auth/register、password、verify、logout | 注册、两种登录、退出（完整路径均为/api/auth/…） |
| GET /api/auth/methods、/api/auth/oidc/start、/api/auth/oidc/callback | Discover the optional OIDC method, start Authorization Code plus PKCE (web or `client=app` with `app_challenge`), and sign in, begin signup, or redirect native handoff ticket to `dateme://auth/callback` |
| POST /api/auth/oidc/exchange | Exchange a short-lived single-use native OIDC handoff `ticket` + `verifier` for a DateMe session cookie or pending OIDC registration cookie |
| GET and POST /api/auth/oidc/register | Read the verified signup email or set a display name and password using the short-lived signup cookie |
| GET /api/home | 会话、当前用户、日历成员名称和导航待处理计数 |
| GET /api/calendars/{id}?week=YYYY-MM-DD | 仅本人或所选好友的单周日历、开放时间；本人日历附页面所需偏好和下一次预约摘要 |
| GET /api/bookings | 本人预约列表摘要与提案；不含版本、备注和活动 ACL 详情 |
| GET /api/bookings/{id} | 仅参与者的正式预约/版本详情 |
| GET /api/friends | 好友页面资料与邀请记录 |
| GET /api/notifications | 最新 200 条站内消息与邮件状态 |
| GET /api/settings | 本人账号资料与日程偏好 |
| POST /api/friends/invite、/api/friends/reply | 邀请与受邀者确认/拒绝 |
| POST /api/activities、/api/activities/update、/api/activities/delete | 创建自建活动，主人编辑或删除尚未开始的自建活动 |
| POST /api/activities/visibility | 主人修改逐活动权限/公开名 |
| POST /api/availability、/api/preferences | Date override (`day`, `mode`: inherit/custom/closed, local `start`/`end`); timezone, visibility and optional `defaultAvailability` (enabled/start/end) |
| POST /api/bookings、/api/bookings/reply、/api/bookings/withdraw | 创建请求、主人处理、预约人撤回 |
| POST /api/proposals、/api/proposals/reply | 发起与另一方审批改期/取消 |
| POST /api/notifications/read、/api/notifications/retry | 本人已读/本人失败邮件重试 |

请求字段在 `service.Command`，前端通过同级 `DateMe_frontend/src/api/client.ts` 调用功能接口。登录后写入必须带 X-CSRF-Token；浏览器 Cookie 为 HttpOnly。错误只返回机器码，由前端集中本地化。输入 32 KiB 上限，未知字段拒绝。

浏览器先读取 `/api/home`，再按当前导航读取页面资源；好友日历只在选中该好友后查询。日历成员名称不随周数据重复传输，写操作只刷新首页计数和当前页面。日历按周查，预约/提案历史目前全量返回本人相关摘要，通知最新200条；首版未做分页、大规模性能验收或保留清理。扩展用户规模前需要分页/监控与恢复设计，不能将当前测试视为生产容量承诺。

## Agent API v1

`/api/v1` authenticates Bearer tokens and checks scopes before delegating to
`internal/service`. Session and CSRF protection apply to the separate
`/api/ai` token settings routes. Agent reads reuse the calendar and booking
privacy projections with bounded ranges and signed keyset pagination.
Successful writes and their idempotency results commit together. See
[ADR-0003](decisions/0003-agent-api.md) for the transaction and trust boundaries.
