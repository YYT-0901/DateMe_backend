# DateMe AI 协作入口

DateMe 是熟人间的日程与预约网页项目。根目录是独立 Go 模块 `dateme`，不是 CreatorHub 子项目。

## 开始工作

1. 先读 [.memories/README.md](.memories/README.md)。
2. 读 [正式需求](docs/requirements/project.md) 的相关 REQ 编号，以及 [.tasks/README.md](.tasks/README.md) 中对应任务。
3. 按下表显式读取规则，不依赖客户端自动加载 rules。
4. 不把草案建议当作已确认业务规则；集中澄清影响当前功能的业务歧义，其余工作继续。

## 路由

| 触发条件 | 来源与范围 |
| --- | --- |
| 代码、配置或架构变更 | [.agents/rules/engineering.md](.agents/rules/engineering.md)，全仓库 |
| Go、HTTP、GORM 变更 | [.agents/rules/go.md](.agents/rules/go.md)，cmd/、internal/、web/embed.go |
| 预约、邀请、日历、权限、通知开发或排错 | [.agents/skills/dateme-booking-change/SKILL.md](.agents/skills/dateme-booking-change/SKILL.md) |
| 验证与交付 | [.agents/rules/verification.md](.agents/rules/verification.md)，所有任务 |
| 外部工具接入 | [.agents/mcp/README.md](.agents/mcp/README.md)，当前无 MCP 连接 |

## 工程边界

- Go 1.26.11、标准库 HTTP、MySQL 8.4 LTS、GORM。React 前端的分离与部署方式见 [ADR-0004](docs/decisions/0004-react-frontend.md)。
- cmd/dateme 装配生命周期，internal/config 读配置，internal/database 连接数据库，internal/httpserver 处理 HTTP 并托管前端构建，web/ 存放嵌入的通知文案和 Agent Skill。
- 业务已在 internal/service/ 按关注点文件划分，边界见 [架构](docs/architecture.md) 和 ADR-0002，不预建空层或通用 repository。
- 命令见 [README](README.md)。普通模式必须连接 MySQL；-preview 只允许回环地址，/readyz 为 503。
- 启动不运行 AutoMigrate，业务 DDL 按 [迁移规范](migrations/README.md) 审查。
- 不复用其他项目环境或凭据；仅操作本任务明确指定的 DateMe 资源。本机 MySQL/Mailpit SMTP 已连接；公网邮件与部署尚未接入。
- 正式前端在独立仓库 DateMe_frontend。已确认的虚拟评审原型保留在 Git 历史中。
- .env、.local/ 与构建产物不得提交，不记录密码、DSN、邮箱、私人行程或凭据。
- 只改任务有关内容，保留既有工作；按用户已有授权持续完成可验证工作。

重要变更检查受影响的 .memories/；长期事实附代码或需求依据，过程放 .tasks/，取舍放 docs/decisions/。初始化已经结束，历史资料不属于正常开发入口。
