# 真实目录职责

| 路径 | 职责 |
| --- | --- |
| cmd/dateme/main.go | env、migrate/preview参数、装配、HTTP及worker生命周期 |
| internal/config/、internal/database/ | 配置校验、TLS边界、UTC连接池 |
| internal/service/models.go、service.go | 类型、服务、输入/锁/事务重试、命令分发 |
| internal/service/auth.go、friends.go | 注册登录会话限流、确认好友 |
| internal/service/calendar.go、state.go | 活动/开放/ACL、服务器安全DTO |
| internal/service/booking.go、notification.go | 预约/提案/版本、消息/SMTP/到期 |
| internal/service/integration_test.go | 真实MySQL业务与并发回归 |
| internal/httpserver/ | 页面路由、API、鉴权与CSRF边界 |
| 同级 DateMe_frontend/src/ | React 组件、业务界面、类型化 API 与设计令牌 |
| web/messages/*.json、web/assistant*.md、web/skill/ | 服务端中英文邮件/通知文案、中英文精灵知识、Agent Skill 源文件 |
| migrations/ | 显式SQL、schema执行器 |
| scripts/、Makefile、compose.yaml | 运行、检查、原生依赖/可选容器、联调 |
| docs/、.agents/、.memories/、.tasks/ | 需求/ADR/协作/知识/证据 |

.local/ 和 bin/ 忽略。新环境按 README 准备 MySQL/SMTP 和 .env，使用 Node 构建前端，再由 Go 托管 dist/。
