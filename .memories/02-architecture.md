# 架构

正式详细入口 `docs/architecture.md`、`docs/decisions/0002-application-implementation.md`。

cmd/dateme装配config/database/migrations/service/httpserver；业务采用internal/service按文件分职责，避免循环包与空抽象；web静态HTML加载真实API，不使用SPA构建或跨域服务。migrations/0001_initial.sql含14张业务表及schema版本执行器，正常启动不改表。

确认/改期锁排序后的双方用户行、校验全部角色占用，原子写正式版本/占用/冲突失效/双方Notice+MailTask。MySQL1213整事务最多额外重试3次；实际并发复现与回归见service/integration_test.go。

state.go在服务器输出权限投影，无权不发私人详情/另一参与者/ACL；原型的纯客户端权限逻辑已替换。auth.go保存会话摘要、Argon2id密码、用途绑定OTP及限流；HTTP有Origin/CSRF和体积边界。

notification.go用MySQL outbox与租约恢复；SMTP在事务外，每个业务事件保留，失效OTP跳过。单机测试已完成，公网TLS链路、性能和恢复容量未验收。
