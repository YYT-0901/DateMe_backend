# 日历精灵 v1.11.3

日期：2026-11-30。前后端分支：`dev_1.11.3`。
需求：[SPR-001～010](../docs/requirements/calendar-sprite-v1.11.3.md)。设计：[ADR-0005](../docs/decisions/0005-calendar-sprite.md)。

| 步骤 | verify |
| --- | --- |
| 后端兼容模型接口、内置知识、只读工具 | httptest 验证协议、上下文、未知工具、循环上限、异常脱敏；历史角色/大小验证 |
| 签名草稿和真实操作 | 签名/跨账号/期限；真实 MySQL 中并发重复、冲突、隐私、预约 Pending、开放时间和时区变化 |
| 精灵聊天界面和配置 | TypeScript、Vite；桌面/手机浏览器实际点击、问答、确认/取消、清空、焦点和溢出 |
| 回归和文档 | gofmt/vet/test/build、既有 MySQL 和 HTTP 回归、diff 检查、更新知识/配置说明 |

## 验证进展

- `npm.cmd run build`：通过 TypeScript 和 Vite 生产构建；构建工具需允许读取父目录。
- 本机 Go 1.26.11：gofmt、go vet、go test 全部通过（默认不启用 MySQL）。
- 真实 MySQL 8.4.13：在本轮新建 `dateme_sprite_113_test` 中通过数据库探针及全部12组应用集成场景，包括新增精灵确认/隐私/冲突场景；没有使用现有开发库。
- README 的旧测试账号与测试库在当前本机不可用，改用本轮独立账号，仅授予本轮测试库权限；本地 MySQL 通过容器端口映射，账号按实际来源地址授权。
- 尚未配置实际提供商的模型/地址/Key，不调用外部付费 API；真实 AI 服务连通和自然语言效果仍待实际配置后验证。

- `scripts/check-api.py`：全部15项真实 HTTP/MySQL/Mailpit 回归通过，包含既有令牌、权限、预约版本链等。
- `scripts/check-assistant.cjs`：7组真实 Chrome/HTTP/MySQL 检查通过。模型协议使用本地19083端口模拟服务，验证系统上下文、工具查询、准备后不写入、确认持久化、取消、文本转义、上游异常脱敏、未配置提示；桌面1440px、手机375px均通过。截图在忽略目录 `.local/sprite-qa/sprite-desktop.png` 和 `sprite-mobile.png`。
- 截图复核发现初版输入区随内容溢出，现已改为独立消息滚动和固定输入区，手机发送按钮坐标也有浏览器断言；精灵入口保持挂载，关闭可恢复键盘焦点。卡片显示完整年份与时区。
- 追加上游重定向不转发鉴权、请求取消及真实持久化限流测试后，再次通过全量 Go 单元检查及精灵 MySQL 场景。
- 初版 `npm.cmd run build`、gofmt、go vet、go test、Go二进制构建与前后端 `git diff --check` 通过。`.env` 与本地测试凭据/产物确认被 Git 忽略；该阶段无新依赖/数据库迁移，后续 Markdown 依赖见下。
- 额外尝试既有 `scripts/check-browser.cjs`：第一组登录与桌面渲染通过，第二组因旧脚本的“关闭”按钮选择器同时匹配顶部按钮和底部按钮而停止，不能报告该整套浏览器回归通过。本轮专用7组检查均已通过，未改动无关旧脚本。

验收后停止本轮专用应用进程，删除本轮创建的 `dateme_sprite_113_test` 与 `dateme_sprite_qa` 测试账号。保留忽略目录内截图/验证记录；现有开发库、凭据和共享 MySQL/Mailpit 服务保持原状。

## 2026-11-30 侧栏、流式和 Markdown 调整

用户追加：入口只保留图案；右侧滑入侧栏，电脑调宽、手机全屏；真实流式打字机；Markdown 样式。对应 SPR-007～010。

- `SpriteDrawer.tsx` 使用 Radix 焦点管理和开关动画，移除原 Modal 调用和入口文字。桌面鼠标/键盘调宽，375px 手机精确覆盖整个视口。
- HTTP 按 Accept 提供 SSE（原 JSON 客户端仍兼容）；模型请求 stream=true，逐片 Flush。拼接 tool_calls 参数并等 finish_reason+[DONE] 才生成卡片；截断无卡片，停止/关闭取消上游。
- 前端 ReadableStream 增量 UTF-8 解码，基于码点逐字更新 Markdown；跟随实际消息高度滚动，上滚阅读时暂停跟随。初始设计排除未完成轮次，现已按下方“中断上下文修复”改为保留上下文。
- 新增并固定 `react-markdown@10.1.0`、`remark-gfm@4.0.1` 及 lockfile；禁用原始 HTML/图片，默认安全链接，覆盖标题/粗体/列表/代码/表格。
- gofmt、go vet、go test 全量通过，新增 SSE 首片提前到达、逐字节 UTF-8、参数分片、无结束标记、异常数据、请求取消和错误事件测试。Go 二进制及前端 TypeScript/Vite 构建通过。
- 真实 MySQL 12组应用集成及原有15项 HTTP 回归通过，数据库为本次专用 `dateme_sprite_stream_test`，权限仅授予该库。
- 更新的 `scripts/check-assistant.cjs` 全部11组通过：实际 Chrome/HTTP/MySQL + 本地SSE模拟模型，验证结束前已有文本、Markdown样式、拖动/键盘调宽、停止向上游传递、断流无卡片、权限/写入/取消、桌面/手机、配置提示和不安全内容。模拟器完成标志与浏览器内容一起断言，证明不是完整返回后的假流式。
- 桌面与手机截图已实际复核：`.local/sprite-stream-qa/sprite-stream-desktop.png`、`sprite-stream-mobile.png`，完整结果 `sprite-results.json`。仍未连接实际外部模型，不能把模拟服务验收视为外部模型联调。
- 验收后清理本次应用进程、测试库和账号，保留忽略目录内截图和结果；不改开发库/凭据。原初版旧浏览器脚本的选择器冲突未纳入本次修改。

## 中断上下文修复

2026-11-30：用户反馈填写标题、日期、时间、地点后，中断回复再补充“自己的”会丢失上下文。
根因是 conversation() 将不完整回复连同对应用户提问一起过滤；未收到任何片段时也会撤销该用户消息。
修复为始终保留该轮原始提问及已收到回复（无文字时保留中断占位），传给模型时标记“未完成、未执行”，不附带工具调用或操作卡片。标记计入每条4000码点及既有历史字节上限。
同步原浏览器验收脚本的相关断言；按用户要求不运行测试，只做 TypeScript、脚本语法和 diff 格式检查。
