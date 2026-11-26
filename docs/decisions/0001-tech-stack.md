# ADR-0001：Go 服务端渲染单体

状态：已确定并落地。核实日期：2026-11-26。用户指定 Go/GORM/MySQL，其他工程技术自主决定；本次只初始化。

## 依据与选择

REQ-003～005/016 要求手机与电脑网页，整体是熟人预约闭环，无离线应用、复杂拖拽和独立客户端约束。选择标准 HTTP、HTML 模板、响应式 CSS，以一个构建工具/进程/数据库开始。相比 React/Vue SPA，省去 Node 和跨域会话管理；复杂交互以后按需求增量加 JS，若需要离线/复杂日历组件再决策。

| 组件 | 固定版本 | 用途与兼容性 |
| --- | --- | --- |
| Go | 1.26.11，go.mod | 受支持的 1.26 补丁；net/http、html/template、embed、slog、testing；工具链已实际运行 |
| MySQL | 8.4 LTS，本机 8.4.13.1 | InnoDB 事务/行锁支撑未来预约与通知；主版本显示 8.4.13，日志另报 update 8.4.13.1 |
| GORM | v1.31.2 | 用户约束，模型/context/Transaction；声明 Go 1.18+ |
| GORM MySQL driver | v1.6.0 | 官方 dialect，Go 1.18+；与选定版本实际连接验证 |
| go-sql-driver/mysql | v1.10.2 | 显式 DSN、UTC、超时/TLS，直接使用 NewConfig，故为直接依赖 |
| godotenv | v1.5.1 | 入口加载 .env，OS 变量优先，避免自写解析器 |
| Docker Compose | 可选 | mysql:8.4.13；本机没有 Docker，容器路径未执行 |

依赖由 go.mod/go.sum 固定。GORM 自身测试的 SQLite 依赖可能出现在校验文件；DateMe 无 SQLite 连接或回退路径。

当前不采用独立 SPA、Redis、JWT 库、微服务、消息中间件、通用仓库层或迁移执行器。MySQL outbox 可支持首版可靠通知设计；模型/执行器后续按需实现。邮件商和部署平台尚未选择。

## 官方资料

- [Go 发布/支持政策](https://go.dev/doc/devel/release)、[工具链](https://go.dev/doc/toolchain)：本机原始 1.23.6 不作为项目支持基线，实际使用 1.26.11。
- [net/http](https://pkg.go.dev/net/http)、[html/template](https://pkg.go.dev/html/template)：HTTP 和上下文转义。
- [MySQL LTS](https://dev.mysql.com/doc/refman/8.4/en/mysql-releases.html)、[发布记录](https://dev.mysql.com/doc/relnotes/mysql/8.4/en/)、[Windows 下载](https://dev.mysql.com/downloads/mysql/8.4.html)。
- [GORM 发布](https://github.com/go-gorm/gorm/releases/tag/v1.31.2)、[连接文档](https://gorm.io/docs/connecting_to_the_database.html)、[MySQL dialect](https://github.com/go-gorm/mysql/tree/v1.6.0)。
- [MySQL Go driver](https://github.com/go-sql-driver/mysql/tree/v1.10.2)、[godotenv](https://github.com/joho/godotenv/tree/v1.5.1)。版本另以 go list -m 与 go mod tidy 解析。

业务以 docs/requirements/project.md v0.3和用户后续答复为准：两种邮箱登录、双向好友、双方占用与审批版本链已确认，技术栈保持不变；本ADR只负责工程选型，剩余细则见open-questions.md。
