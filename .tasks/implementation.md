# 正式应用实现与验证

完成日期：2026-11-26（Asia/Kuala_Lumpur）。工作目录：`C:\Users\v_fytyou-PF6FMJYB\me\project\DateMe`。

## 来源、范围与落地

用户：「这个原型我很满意 就按照这个原型的效果实现」。保留 `prototypes/DateMe-v0.3.html` 作历史基线，原文件SHA-256仍为c264aee4e28b662590918d190911182a587d0be07f2c02bb9c00cb182cafd684；需求原始快照仍为e00800659f0646df094c0ba7f946371792164ad628e979944d00e980a4317070。来源与确认边界见docs/requirements/source/prototype-approval-2026-11-26.md，正式需求v0.4。

1. 原型效果已转到web/templates/app.html、web/static/、web/messages/，真实API/服务器时钟/会话，无演示身份或业务localStorage。verify：实际Chrome桌面与390px手机8场景通过，截图已核对。
2. internal/service/实现邮箱认证、好友接受、活动权限、开放、预约竞争、改期/取消审批、追加版本链。verify：真实MySQL业务7组集成场景、9个API场景通过。
3. Notice和MailTask与业务原子提交，SMTP worker租约、失败退避/本人重试。verify：真实Mailpit验证码和业务邮件收到；失败、越权重试和过期OTP租约恢复另有数据库回归。
4. README、AGENTS、rules/skill/MCP状态、需求与.memories已同步真实实现。verify：脚本、建表、运行、检查、构建均实际执行，旧基础首页移入docs/history，不再嵌入正常应用。

未实施好友解除、自建活动编辑/删除、待确认预约编辑、密码找回、账号删除或数据清理。未连接公网邮件、HTTPS部署或备份平台；不将未展示政策当作用户已确认。

## 实际验证结果

| 验证 | 结果及证据 |
| --- | --- |
| scripts/dev.ps1 check | 通过：gofmt、go vet、go test ./...；默认集成跳过，不能用这一行代替真实库结果 |
| scripts/dev.ps1 integration | 在dateme_service_test通过：临时表UTF-8/UTC/回滚探针 + TestApplicationMySQLIntegration的7组业务场景 |
| 业务并发/回归 | 跨角色并发确认、无权字段投影/参与者必需权限、审批重启/版本链/幂等、通知持久化失败整事务回滚、开始瞬间到期/禁止取消、outbox失败及租约恢复、OTP用途/次数/过期/一次性/会话/Argon2id |
| 并发稳定性 | 首轮发现外键检查死锁1213后加入有界整事务重试；前6组整套连续5次通过，每轮4组并发确认。最终含outbox的7组再次通过 |
| 显式迁移 | dateme、dateme_test、dateme_service_test、dateme_e2e_test实际建表，服务测试再次执行迁移通过；正常dateme账号保持无DDL |
| scripts/check-api.py | 在独立dateme_e2e_test的真实HTTP/MySQL/Mailpit上9场景通过，无接口mock；5个合成账号注册随机验证码、双向好友、五角色隐私、竞争/幂等、改期和取消、CSRF/越权、登出后密码登录 |
| scripts/check-browser.cjs | 真实Chrome桌面1440x1080/手机390x844，共8场景通过，无route.fixture拦截：密码登录、好友忙碌隐私、自建持久化、预约确认、改期v2、手机布局、取消审批/历史、消息已读/登出 |
| 页面截图 | docs/screenshots/app-desktop.png（100535字节）、app-mobile.png（68239字节），来自真实后端合成测试数据，人工视觉核对；历史原型未改动 |
| 进程重启 | 停止并重新启动同一测试应用后重新登录，账号、自建活动、取消状态、两版链、双方通知及sent邮件状态仍在 |
| SMTP | 实际向本机Mailpit发送注册验证码及业务事件，重启后本人各通知email=sent；只表示本机SMTP接受，未验证公网投递 |
| JS/时区 | node --check全部正式JS和browser脚本通过；上海/吉隆坡/伦敦夏令时转换、伦敦不存在/重复时间5个断言通过 |
| 构建/依赖 | scripts/dev.ps1 build、go mod verify通过；独立bin/dateme.exe含前端/文案/tzdata；x/crypto固定v0.59.0 |
| 正式协作 | dateme-booking-change技能quick_validate通过；MCP示例JSON可解析且为空，无外部MCP连接 |
| 最终启动 | bin/dateme.exe在正常dateme库的8080已启动，/与healthz/readyz均200，未登录state401；无库preview的ready503与写503也验证通过，验证后测试/preview进程已停止 |
| 本机启动脚本 | scripts/local.ps1 -ServicesOnly通过，端口TCP探测确认已运行依赖，不重复启动；mysqladmin ping通过 |

额外前端fixture合同测试9场景曾通过，仅作组件合同证据，不与真实后端浏览器8场景混算。所有联调邮箱都是example.test合成数据，未向公网发信，正常dateme库无演示种子。

## 重跑真实联调

先创建独立的空 `*_test` 数据库和该库迁移权限。单独终端以此库运行真实应用（MAIL配置为本机Mailpit），例如：

```powershell
$env:MYSQL_DATABASE='dateme_e2e_test'
$env:HTTP_ADDR='127.0.0.1:18080'
$env:PUBLIC_URL='http://127.0.0.1:18080'
go run ./cmd/dateme -migrate
go run ./cmd/dateme
```

另一个终端：

```powershell
$env:MYSQL_DATABASE='dateme_e2e_test'
python -X utf8 scripts/check-api.py
npm install --prefix .local/browser-qa --no-save playwright@1.65.1
$env:NODE_PATH=Join-Path $PWD '.local/browser-qa/node_modules'
$env:CHROME_PATH='C:/Program Files/Google/Chrome/Application/chrome.exe'
node scripts/check-browser.cjs
```

MYSQL_*其余配置按README/.env准备，测试服务器必须连接指定测试库。可选DATEME_E2E_BASE/DATEME_E2E_MAIL覆盖回环地址；脚本拒绝非本机应用。check-api每次生成新的fixture到忽略的.local/live-fixtures.json，然后check-browser使用该批账号；再次运行浏览器前重新生成fixture，避免上次活动占用影响结果。

这套HTTP联调会保留合成记录作为证据，数据库集成测试会清理自己的fixture。实际限流不被测试绕过，短时间反复完整注册会得到429；使用另一个专用空测试库或等待窗口，不能禁用生产限流。浏览器/Prettier只安装在忽略的.local目录，不是运行依赖。

## 未执行或剩余限制

- 本机无Docker，compose.yaml包含MySQL/Mailpit但容器路径未执行；GitHub CI配置已更新，未推送或触发。
- 远程MySQL TLS、SMTP TLS/STARTTLS、公网投递/域名信誉、真实HTTPS代理与部署未验证。Mailpit为零费用本机捕获，不能替代外部邮箱验收。
- 首版预约/提案历史全量返回、通知最新200条，尚未做大规模分页/负载/容量验收。
- SMTP接受后进程崩溃可能重复投递；保留Message-ID，不承诺exactly-once。
- 备份恢复、数据保留、账号删除仍待用户明确；未自动清理业务数据。浏览器兼容实测只含本机Chrome和手机宽度模拟。
- 原始父目录project.md在本轮检查时已不存在，但库内需求来源快照哈希保持一致，没有重建或覆盖父目录文件。

正式启动/开发入口为README、AGENTS、rules/skill/.memories及需求v0.4，不再使用模板初始化流程。没有commit、push、发布外部网站或操作团队资源。

后续用户已授权创建GitHub仓库并推送；该操作及结果独立记录在[github-publication.md](github-publication.md)，不改变以上业务实现时点的历史记录。
