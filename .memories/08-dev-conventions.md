# 开发约定

总入口AGENTS.md，按范围显式读.agents/rules/engineering.md、go.md、verification.md。业务改动触发.agents/skills/dateme-booking-change/SKILL.md；MCP未连接，客户端自动发现未验证。

GORM Transaction、参数化、统一 Status、context、UTC、固定锁顺序和有界整事务重试。隐私字段在服务器投影裁剪，React 以文本渲染用户内容。服务端通知文案在 web/messages，前端文案由同级 DateMe_frontend 管理。

改重要业务后同步真实MySQL回归与.memories事实；需求来源/验收保留，取舍ADR，证据.tasks。不提交.env/.local/bin，不记录真实邮箱、私密行程、DSN或凭据。

正式界面在独立仓库 DateMe_frontend，业务和鉴权在 internal/。用户原型确认范围和历史入口见 docs/requirements/source/prototype-approval-2026-11-26.md。
