# 项目概览

DateMe为熟人协调见面，每个用户既管理自己的日程又能约朋友/接受朋友预约；主人与预约人是单次关系角色。依据 `docs/requirements/project.md` v0.4、U1～U9/R1～R3及原型确认。

已实现：注册与同账号两种邮箱登录、邀请接受后双向好友、个人/好友周日历与手机日程列表、开放范围、两类活动、逐活动详情权限和公开名称、待确认竞争、双方占用、改期/取消审批、不可变版本链、持久站内消息和SMTP outbox。源码internal/service/、internal/httpserver/api.go、web/。

技术：Go1.26.11标准HTTP/HTML/原生JS、MySQL8.4LTS、GORM1.31.2、Argon2id，单二进制；ADR-0001/0002。原型效果延续到真实接口，没有演示身份、固定验证码或localStorage业务事实。

真实测试证据在.tasks/implementation.md；本机邮件由Mailpit捕获，公网投递/HTTPS部署/免费服务商、数据保留/删除/备份未验收。未展示的好友删除、自建删除、密码找回等仍不提供，见open-questions.md。
