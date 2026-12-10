# 显式数据库迁移

Normal startup requires schema version 9 and checks it through `migrate.go`.
Apply the numbered SQL migrations explicitly. Migration 0002 adds
`availability_rules` and preserves existing users and dated intervals.
Migration 0003 adds token, audit, and idempotency tables and allows notices
without a booking reference for token lifecycle events.
Migration 0004 adds short-lived OAuth login transactions and stable hashed
OpenID Connect identity bindings. It stores no provider access or refresh token.
Migration 0005 adds expiring registration records for verified OpenID Connect
emails before users set their DateMe password.
Migration 0006 adds per-user `system_notifications` and `email_notifications`
preference columns (both defaulting to `FALSE`) and allows `notices.mail_id` to
be `NULL` when email notifications are disabled.
Migration 0007 adds per-user friend alias columns (`alias_a`, `alias_b`) on `friendships`.
Migration 0008 adds `push_devices` (FCM device tokens per user) and `push_tasks` (outbox queue for remote push notifications).
Migration 0009 adds `client_mode` and `app_challenge` columns on `oauth_logins` and the short-lived `oauth_handoffs` table for PKCE-bound native mobile OIDC login/registration handoff.
An empty `day` identifies the daily default, while `YYYY-MM-DD` identifies an
owner-local date override. Apply explicitly with the migration account before
starting the updated application.

1. 管理员创建 utf8mb4/InnoDB 数据库和迁移账号。迁移账号需要建表、索引/外键等 DDL 和记录版本的 CRUD；运行账号只需业务表 SELECT/INSERT/UPDATE/DELETE。
2. 用迁移账号的 MYSQL_* OS环境执行 `go run ./cmd/dateme -migrate`（或 `scripts/dev.ps1 migrate`），执行完退出，不启动HTTP。
3. 清除管理员环境，切回应用账号执行 `go run ./cmd/dateme`。

本机 dateme/dateme_test/dateme_service_test/dateme_e2e_test 已迁移；正常 dateme 运行账号没有 DDL 权限。可选 Compose 开发用户拥有该开发库权限，可直接完成首次迁移；生产应拆分账号。

MySQL DDL隐式提交，执行器在同连接命名锁保护下逐条运行可重入的CREATE语句，成功后写版本；中断后可用迁移账号重跑。不能把DDL当作可事务回滚。没有自动down；回退前先评估数据/备份，不通过删除表回退。

0001已经应用，后续变更加递增迁移并更新执行器及检查，不回改历史SQL。现有简单分号拆分只支持当前无存储过程/含分号字符串的DDL；需要复杂SQL时先修改执行方式。真实集成测试只允许*_test数据库，显式迁移并清理自己创建的fixture，不触碰正常库或清空整库。
