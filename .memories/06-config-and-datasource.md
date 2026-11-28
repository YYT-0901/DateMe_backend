# 配置与数据库

.env.example、internal/config/config.go为字段依据，cmd入口加载.env且OS优先；测试不自动读.env。scripts/init-local.py仅补缺失配置/随机APP_SECRET，不输出值。

| 配置 | 作用 |
| --- | --- |
| HTTP_ADDR/PUBLIC_URL | 默认本机8080；公开origin，远程必须HTTPS/Secure Cookie |
| MYSQL_HOST/PORT/DATABASE/USER/PASSWORD/TLS | 普通启动必需；远程TLS=true；UTC/utf8mb4池在database/mysql.go |
| APP_SECRET | 至少32字节，验证码HMAC所需；本地生成，不提交、不轮换重启 |
| COOKIE_SECURE | 远程true，回环HTTP开发false |
| AI_TRUST_NGROK_PROXY | Trust a local ngrok agent for AI endpoints. Requires a loopback IP, an HTTPS public origin, and Secure cookies. See `internal/config/config.go` and `internal/httpserver/agent.go`. |
| SMTP_HOST/PORT/FROM/TLS/USER/PASSWORD | 默认回环Mailpit1025；远程TLS或STARTTLS验证证书 |
| MYSQL_ROOT_PASSWORD | 可选Compose建库用，应用不读 |
| DATEME_MYSQL_TEST | 显式1启用真实集成，只允许*_test库 |

本机独立MySQL127.0.0.1:13316，.local/mysql-data；dateme为正常空业务库，dateme_test/dateme_e2e_test为合成联调，dateme_service_test为可清理fixture集成。正常账号无DDL、测试库权限独立，不连接团队生产数据。

migrations/0001_initial.sql已应用，启动仅Check。无AutoMigrate。地区/默认可见性是用户表配置，由偏好界面改，不是.env。外部TLS数据库路径未实测。
