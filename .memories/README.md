# DateMe 项目知识索引

状态：需求 v0.4，正式业务位于 internal/service/ 与 internal/httpserver/，前端位于同级 DateMe_frontend，MySQL 显式迁移。React 迁移见 `.tasks/react-frontend.md`，原业务验收见 `.tasks/implementation.md`。

日历精灵 v1.11.3 的系统问答、操作确认和配置见 `.tasks/calendar-sprite-v1.11.3.md`、ADR-0005；无新增迁移，真实模型服务需部署者配置后验证。

| 文件 | 读取时机 |
| --- | --- |
| 01-project-overview.md | 目标、范围、已实现与限制 |
| 02-architecture.md | 分层、事务、API、权限 |
| 03-directory-structure.md | 真实文件职责 |
| 04-development-guide.md | 安装、运行、验证 |
| 05-core-business.md | 业务不变量与待明确事项 |
| 06-config-and-datasource.md | 环境、数据库和密钥 |
| 07-external-integrations.md | SMTP/工具/部署的真实连接状态 |
| 08-dev-conventions.md | 规则与技能 |

长期事实附代码或需求依据；重要变更后更新相关知识，过程放.tasks/、取舍放docs/decisions/。历史原型保留在 Git 历史中。
