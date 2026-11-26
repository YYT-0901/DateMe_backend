# 2026-11-26 业务答复同步

状态：完成，文档与工程验证通过。范围：仅同步已确认需求、架构、规则技能、项目知识与基础首页的一句好友说明，未开发业务API/模型/迁移。

## 来源与变化

- 用户U1～U9原文：docs/requirements/source/clarifications-2026-11-26.md。
- 三项R1～R3边界答复：docs/requirements/source/clarifications-followup-2026-11-26.md。
- 当前正式基线：docs/requirements/project.md v0.3，保留REQ-001～018，增加REQ-019～021。
- 替换旧建议：好友接受后双向授权；确认占用双方时间；待确认允许重叠；活动级详情权限/参与者保护；修改请求持久化、批准后正式版本链；取消需对方同意且仅未来活动；非整点开始/整小时持续；名称只向好友公开，详情另行授权。
- 首版中文、地区时区、六类事件双方站内+邮件、免费服务目标已确认；数据保留/删除/备份仍待定。
- 不改父目录project.md和原始0.2快照，不覆盖初始化历史证据，不连接邮件/部署或推送远程。

## 步骤与验证目标

| 步骤 | verify | 状态 |
| --- | --- | --- |
| 来源与需求 | 用户答复有原文、确认状态/验收与编号可追溯；无旧建议冒充现行政策 | 通过：来源原文/哈希、REQ与确认状态核对 |
| 设计与知识 | 权限、时间、版本链/取消审批在架构、skill、知识和开发任务中一致 | 通过：现行文档不再保留已解决项的旧待定表述 |
| 最小展示一致性 | 首页好友说明改为接受邀请后双向查看忙闲；功能仍明确未开放 | 通过：构建产物真实HTTP首页含新文案且保留开发状态 |
| 验证 | 文档链接/来源字节、skill格式、JSON、diff、Go检查及构建 | 通过：实际结果如下 |

剩余细则集中见docs/requirements/open-questions.md；本轮没有声称完整业务通过测试。

## 实际验证结果

日期2026-11-26，工作目录C:/Users/v_fytyou-PF6FMJYB/me/project/DateMe。本轮Go使用已有的.local/go、.local/gomodcache、.local/gocache工作区缓存，不修改系统配置。

| 命令/操作 | 结果 |
| --- | --- |
| powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 check | 退出码0，gofmt、go vet、go test通过；默认真实MySQL集成项跳过 |
| powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 build | 退出码0，生成更新嵌入文案的bin/dateme.exe |
| python -X utf8（skill-creator的quick_validate.py）.agents/skills/dateme-booking-change | Skill is valid，不代表客户端自动发现已经验证 |
| 现行Markdown/相对链接核对 | 30份文档、48个本地链接无缺失；原始project.md与0.2快照逐字节一致，U1～U9来源哈希一致 |
| 旧政策扫描、JSON解析与工具边界 | 不再残留“邀请方向/双方占用/持久化仍未确认”等旧结论；页面JSON合法、MCP仍为空、git remote仍为空 |
| 启动本轮exe -preview（独立.local工作目录、回环18081端口） | 首页200且含接受好友邀请后双向忙闲说明；仍显示开发基础版本；readyz为503 database_disabled；验证后结束进程 |
| git diff --check | 通过，无空白错误 |

本轮没有改后端行为、依赖或数据库结构，没有重跑真实MySQL、邮件、云部署、移动设备或远程CI；不宣称这些检查本轮通过。这里只完成需求落档与一致性同步，全部预约/权限/审批/版本链仍待开发。

原始9项及3项补充均已确认落档；仅保留未答复的实现/产品细则，不重新询问已解决问题。当前后续入口仍是根AGENTS.md与next-development.md。
