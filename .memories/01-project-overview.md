# 项目概览

DateMe为熟人协调见面，每个用户既管理自己的日程又能约朋友/接受朋友预约；主人与预约人是单次关系角色。依据 `docs/requirements/project.md` v0.4、U1～U9/R1～R3及原型确认。

已实现：注册与同账号两种邮箱登录、邀请接受后双向好友、个人/好友周日历与手机日程列表、开放范围、两类活动、逐活动详情权限和公开名称、待确认竞争、双方占用、改期/取消审批、不可变版本链、持久站内消息和 SMTP outbox。源码见 internal/service/、internal/httpserver/ 与同级 DateMe_frontend/src/。

v1.12.1 adds an optional OpenID Connect verified-email login for existing
accounts. It uses Authorization Code plus PKCE/state/nonce, stores a stable
hashed issuer/subject binding, and never stores provider tokens. See ADR-0006.

v1.12.2 adds Simplified Chinese (`zh-CN`, default) and English (`en`) bilingual
support with a topbar language switcher (signed-out and signed-in) and a
Settings language selector stored in browser `localStorage` (no database table
or server-side language storage). Browser requests send `X-DateMe-Language` so
server reads, request-triggered emails/notices, and the calendar sprite follow
the browser's selected language.

技术：Go 标准 HTTP、MySQL 8.4 LTS、GORM、Argon2id，React + TypeScript + Vite 前端在同级 DateMe_frontend。Go 同源托管构建产物，见 ADR-0004。业务事实由服务器维护。

真实测试证据在.tasks/implementation.md；本机邮件由Mailpit捕获，公网投递/HTTPS部署/免费服务商、数据保留/删除/备份未验收。未展示的好友删除、自建删除、密码找回等仍不提供，见open-questions.md。
