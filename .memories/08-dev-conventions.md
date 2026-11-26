# 开发约定

总入口AGENTS.md，按范围显式读.agents/rules/engineering.md、go.md、verification.md。业务改动触发.agents/skills/dateme-booking-change/SKILL.md；MCP未连接，客户端自动发现未验证。

GORM Transaction、参数化、统一Status、context、UTC、固定锁顺序和有界整事务重试；不使用AutoMigrate。隐私字段在服务器投影裁剪，用户内容渲染前转义，文案集中web/messages。ui-zh-CN.js目前包含中文UI渲染和交互控制，不应把客户端状态当作授权依据。

改重要业务后同步真实MySQL回归与.memories事实；需求来源/验收保留，取舍ADR，证据.tasks。不提交.env/.local/bin，不记录真实邮箱、私密行程、DSN或凭据。

prototypes/是独立虚拟历史评审材料，保留其AGENTS；正式业务在web/internal，不因原型的localStorage/演示切换而回退真实鉴权。用户原型确认范围见docs/requirements/source/prototype-approval-2026-11-26.md。
