# DateMe 协作文件

AGENTS.md 为总入口，rules 保存约束，skills 保存重复工作流，.memories/ 保存项目事实。

| 能力 | 状态与加载 |
| --- | --- |
| AGENTS | 已提供，当前会话显式读取；以后先读根入口 |
| rules | 由 AGENTS.md 按路径显式加载，不声称客户端自动扫描 |
| dateme-booking-change | 已提供，可按路由读取 SKILL.md |
| 客户端自动发现/UI | 未单独验证；不影响显式路由，没有修改用户级配置 |
| MCP | 无连接，servers.example.json 是合法空配置 |

新增技能须有具体重复用途，不照搬初始化过程。需要外部工具时再记录提供方、版本、权限与只读调用证据，配置存在不代表已经连接。
