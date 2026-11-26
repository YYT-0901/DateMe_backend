# DateMe 项目知识索引

状态：已按用户确认的HTML原型实现可运行的本地真实应用。需求v0.4，正式业务位于internal/service/、internal/httpserver/api.go、web/，MySQL显式迁移。实际验证与未验证项见 `.tasks/implementation.md`，不再把业务写成“待开始”。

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

长期事实附代码或需求依据；重要变更后更新相关知识，过程放.tasks/、取舍放docs/decisions/。历史原型在prototypes/，不作为正式后端，不再读取模板或重复初始化。
