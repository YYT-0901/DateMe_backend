# 架构

正式详细入口 `docs/architecture.md`、`docs/decisions/0002-application-implementation.md`。

cmd/dateme 装配 config/database/migrations/service/httpserver。业务采用 internal/service 按文件分职责。React 构建产物通过 Go 同源加载 API，开发时由 Vite 代理。migrations/0001_initial.sql 含初始业务表及 schema 版本执行器，正常启动不改表。

确认/改期锁排序后的双方用户行、校验全部角色占用，原子写正式版本/占用/冲突失效/双方Notice+MailTask。MySQL1213整事务最多额外重试3次；实际并发复现与回归见service/integration_test.go。

state.go按首页、单成员日历、预约摘要、好友、消息和设置输出页面资源；首页只有成员名称和待处理计数，选择好友后才查询其当周日历。权限投影仍在服务器执行，无权不发私人详情/另一参与者/ACL；原型的纯客户端权限逻辑已替换。auth.go保存会话摘要、Argon2id密码、用途绑定OTP及限流；HTTP有Origin/CSRF和体积边界。

notification.go用MySQL outbox与租约恢复；SMTP在事务外，每个业务事件保留，失效OTP跳过。单机测试已完成，公网TLS链路、性能和恢复容量未验收。
