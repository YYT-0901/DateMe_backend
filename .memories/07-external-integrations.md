# 外部连接状态

已验证本机原生MySQL8.4.13.1及Mailpit1.34.0（SMTP1025，HTTP8025，全回环）。注册验证码经真实SMTP进入本机收件箱，业务发件任务实际投递；Mailpit不向公网转发。官方来源和版本见ADR-0001/0002。

实际业务发件在service/notification.go，pending/sending/sent/failed/skipped与租约保存在MySQL；SMTP已接受不等于最终入箱，崩溃窗口可能重复。远程SMTP TLS/STARTTLS配置有校验，但公网服务商、域名、免费额度/部署仍未连接或验收。没有启用收费服务。

HTTPS代理、备份恢复、数据保留/删除尚未验收。Compose配置本机未执行；项目已推送至GitHub main，Actions结果未核验，不记通过。没有MCP连接；用户后续授权创建私有GitHub仓库 https://github.com/YYT-0901/DateMe ，本项目origin与模板分离，已完成main推送并比对远程提交，验证见.tasks/github-publication.md。未使用任何团队库、CLS或团队秘密；.agents/mcp/README.md有清单。

2026-11-28 implemented AI Integration v1.11.1 through scoped personal access
tokens, the `/api/v1` REST contract, and a credential-free Skill ZIP. Local
HTTP validation uses a generic caller with MySQL 8.4 and Mailpit. Public HTTPS,
vendor-specific clients, and the optional MCP adapter remain future work.
See `docs/requirements/ai-integration-v1.11.1.md` and the matching task record.

2026-12-03 added an optional standards-based OpenID Connect client. Local tests
cover discovery, token exchange, PKCE, JWKS validation, and claims with an
in-process provider. No real provider application, credentials, or public HTTPS
callback has been configured or verified.
