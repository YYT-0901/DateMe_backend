# ADR-0005：内置日历精灵

日期：2026-11-30。对应 [v1.11.3](../requirements/calendar-sprite-v1.11.3.md)。

## 决定

在既有 Go 单体内增加浏览器会话接口，不要求用户创建外部 AI 访问令牌。
React 精灵沿用主题，CSS 绘制纯图案入口。聊天使用右侧滑入的侧栏，桌面可拖动或用方向键调宽（360px～min(1000px, 视口宽度-48px)），手机≤600px时全屏。沿用 Radix Dialog 的焦点管理，侧栏关闭归还焦点。
Markdown 使用固定版本 `react-markdown@10.1.0` 和 `remark-gfm@4.0.1`，支持粗体、列表、代码和表格，不启用原始 HTML，禁用图片，链接使用库的安全 URL 转换。依据：[react-markdown 官方文档](https://github.com/remarkjs/react-markdown)。

模型使用服务端调用的 OpenAI 兼容 Chat Completions `/chat/completions` 和 function tools。
协议依据：[官方工具调用文档](https://developers.openai.com/api/docs/guides/function-calling)。
API Base URL、Key、模型、整轮超时和每用户每分钟请求数均由 `.env` 注入。
Key 不进入浏览器或业务 API，禁止重定向携带鉴权，上游响应体不作为错误日志或回包。
远程模型地址要求 HTTPS，本机服务允许回环 HTTP。默认禁用，Key/模型需同时填写。

## 知识和工具

`web/assistant.md` 随二进制嵌入已实现的系统知识；改业务时一起维护。
模型只见用户基本昵称/ID/时区、当前时刻、当前对话，以及主动工具查询的权限投影。
不注入仓库文件、内部文档、环境变量、邮箱或完整 State。工具数据可能含个人信息，页面先提示。
允许的四个工具：list_records、read_calendar、prepare_schedule、prepare_availability。
查询复用 AgentProfile/Friends/Calendar/Bookings/Notices；列表最多50条，日历每次最多31天。
历史仅允许交替 user/assistant 角色，最多16条和24KB文本，不接收 system/tool/工具调用历史。
每轮最多5次模型往返，每次至多4个工具；模型响应256KB、工具结果64KB，超限明确失败。

## 操作确认

模型写工具只准备操作，不执行。卡片把 operation、Command、本人ID、IANA时区、随机 nonce、15分钟有效期一起用 APP_SECRET 的独立域 HMAC 签名。
确认端点只接收 token，不接收可变操作字段；校验签名/本人/期限/白名单/当前时区后，复用 ApplyAgentWrite。
同一 nonce 复用已有 agent_writes 记录保证重复和并发确认只执行一次，业务错误也幂等记录。
执行再次校验冲突、好友、未来时间和开放时间，预约保持 Pending，不通过模型批准。
个人日程默认不公开名称且不授予额外详情权限。
用户继续聊天会在界面停用旧卡片，取消不发送确认；不持久记录草稿撤销状态，签名在过期前仍有效。

## 取舍

不增加向量库或聊天持久化；系统知识规模小，直接嵌入可维护且易验证。
兼容服务需支持工具调用、parallel_tool_calls 和 SSE stream；模型质量和真实服务联调由实际配置后验收。
生成文本不能取代已执行状态，界面以操作卡片的真实确认响应显示成功。
现有鉴权/Origin/CSRF/HTTPS策略继续生效；同一账号聊天和确认共用持久化限流（默认10次/分钟）。

## 流式协议（2026-11-30 补充需求）

浏览器 POST `/api/assistant/chat`，`Accept: text/event-stream`；服务端向模型发送 `stream=true`，逐片解析 Chat Completions `choices[].delta`。依据：[官方流式文档](https://developers.openai.com/api/docs/guides/streaming-responses?api-mode=chat)。未请求流式的既有客户端仍使用 JSON。

服务端发送 SSE `data:` JSON 事件：start → reset/delta → done 或 error。delta 包含增量文本；工具往返前 reset 清除上一轮的临时说明；done 包含完整回复及可选签名卡片；error 只包含 DateMe 错误码和状态，不透传上游原文。
HTTP 设置 `X-Accel-Buffering: no` 和 `Cache-Control: no-cache, no-transform`，每片 Flush，保持整轮截止时间；反向代理也须允许流式转发。

工具参数按 index 拼接，只在 finish_reason 正确且收到 `[DONE]` 后解析和生成卡片；截断或异常流不能返回可执行卡片。原有签名/本人/期限/幂等机制不变。
浏览器用 fetch ReadableStream 增量解码 UTF-8，以字符码点逐字展示 Markdown；关闭侧栏、退出或“停止生成”均取消请求，上游沿 context 取消。中断轮次的原始提问和部分回复仍加入后续对话上下文，回复前添加“未完成、未执行操作”标记；即使尚未收到文字，也保留原始提问和中断占位。中断上下文包含标记后最多4000码点，并继续遵守原有历史轮数/字节限制。不生成半截工具调用的卡片，不自动重试写入。
消息区跟随最后一条消息的实际高度变化滚动；用户往上阅读后暂停跟随。旧的已完成消息重开侧栏时直接显示，不重播打字动画。
