# DateMe 初始化交付记录

状态：完成工程初始化，业务开发待开始。日期：2026-11-26，Asia/Kuala_Lumpur。工作目录：C:/Users/v_fytyou-PF6FMJYB/me/project/DateMe。

需求：父目录 project.md 的 0.2 草案，原文与 SHA 见 docs/history/provenance.md；本次用户指定 Go/GORM/MySQL、其余技术自主确定、仅工程骨架。目录原先为空，没有覆盖旧实现。

## 阶段验收

| 阶段 | verify | 结果与证据 |
| --- | --- | --- |
| 需求梳理 | 来源、范围、REQ 编号、验收和问题分开 | 完成，docs/requirements/project.md、source/project-v0.2.md、open-questions.md |
| 技术选型 | 约束、固定版本、官方来源、实际兼容性 | 完成，ADR-0001、go.mod/go.sum；Go 1.26.11 与 GORM/MySQL 已实际运行 |
| 工程骨架 | 安装、格式/静态检查、单测、真实 DB、构建、HTTP | 通过，实际结果如下；没有实现完整业务 |
| AI 配置 | 正式入口、规则、skill 和空 MCP 配置可读取 | 文件路由与技能格式验证通过；自动发现/UI 未单独验证；无 MCP，故无连接检查 |
| 项目知识 | 八份知识与真实路径/状态一致 | 完成，.memories/README.md 索引；业务设计标注未实现 |
| 开发接续 | 正式 README、不再依赖初始化流程 | 完成，.tasks/next-development.md；模板快照只在 docs/history/template/ |

## 实际执行结果

以下命令在上述工作目录运行。受当前工作区文件权限限制，本次 Go 使用 .local/go、.local/gomodcache、.local/gocache 作为 GOPATH/GOMODCACHE/GOCACHE，使用公开 Go proxy/checksum 服务；未修改系统级 Go 配置，也未导入团队秘密。

| 命令或操作 | 实际结果 |
| --- | --- |
| git clone --depth 1（本次 http.sslBackend=openssl） | 获取模板 d53a9c80d05296551b46ae6270e7c4d05af82e0f；git remote remove origin 后无远程 |
| 保存原文并核对 SHA-256 | 源文件与快照一致，原始父目录 project.md 未改动；来源快照禁用 Git 换行转换以保留原始字节 |
| 正式文档/入口复核 | 27 份活跃 Markdown、36 个本地链接无误，未发现模板占位或编码损坏；MCP 合法空配置、git remote 为空 |
| go version（所选工具链） | go1.26.11 windows/amd64；本机原始默认 Go 1.23.6 不是项目支持基线 |
| go mod tidy、脚本 install（go mod download） | 退出码 0，固定直接/传递依赖与 go.sum |
| go mod verify | all modules verified |
| go fmt ./... | 已执行并格式化；随后 check 验证无未格式化文件 |
| powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 check | 退出码 0，gofmt/ go vet / go test 通过；默认集成项跳过 |
| 设置 MYSQL_* 指向本机 dateme_test，DATEME_MYSQL_TEST=1；go test ./internal/database -run TestMySQLIntegration -count=1 -v | PASS，真实 MySQL；验证 GORM 创建/查询临时记录、中文/emoji、UTC 往返与 Transaction 回滚后 count=0 |
| powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 build | 退出码 0，生成 bin/dateme.exe，页面/CSS/文案/tzdata 随包 |
| python -X utf8（skill-creator 的 quick_validate.py）.agents/skills/dateme-booking-change | Skill is valid；不代表客户端 UI 自动发现已测 |
| python -X utf8 .local/smoke.py | 退出码 0，真实构建产物 HTTP 场景全部通过，摘要如下 |

## 真实 HTTP 验证

- 普通模式，127.0.0.1:18080：/ → 200 且含 DateMe/开发状态/viewport，/static/app.css → 200，/healthz → 200 alive，/readyz → 200 ready，未知路径 → 404。
- 预览模式，127.0.0.1:18081：从 .local 工作目录运行同一独立 exe，首页 200（不依赖源码相对资源），/readyz → 503 database_disabled。
- 实际关闭 MySQL 后，普通模式 /readyz → 503 database_unavailable，/healthz 仍为 200。
- 数据库停止后重新启动普通模式，进程非零退出，无静默预览回退。
- MySQL shutdown 命令可能先确认后再关闭既有连接，测试采用最多 15 秒的有界等待；初次即时断言失败后已修正验证时序并完整重跑。
- 临时 HTTP 进程均已结束，MySQL 已正常关闭；没有安装系统服务。继续使用本机隔离数据库可运行 README 中 .local/start-mysql.ps1。
- 本地可复核日志：.local/http-smoke-results.json、.local/http-18080.log、.local/http-18081.log 和 .local/mysql.stderr.log；这些是忽略的环境证据，不是源码运行依赖。

## 本地 MySQL 环境

使用官方 mysql-8.4.13.1-winx64.zip，下载页面 MD5 d05e97a33b1bb0f49d88f09447bc3f9c 已匹配；mysqld 主版本 8.4.13、update 8.4.13.1。独立数据目录 .local/mysql-data，绑定回环 13316，关闭 MySQL X 协议；创建 dateme 和 dateme_test，无业务表。

正式本地开发账号对 dateme 只有 CRUD 权限；测试库额外允许临时表。初始化时短暂的空 root 密码已在建立本地账号后替换为本机示例密码。配置和数据均在忽略目录；没有访问任何团队测试/生产数据库。

## 未执行与非阻塞限制

| 项目 | 状态与影响 |
| --- | --- |
| Docker Compose 启动、容器镜像拉取 | 本机无 Docker；compose.yaml 未实跑。原生 MySQL 已验证相同应用链路，容器路径需在有 Docker 环境验证 |
| GitHub Actions | 仅生成配置，官方 action tag SHA 已查询锁定；无新远程、未推送、未触发 CI |
| Linux/macOS runtime、make 命令 | 本机 Windows，未运行；Windows 任务入口已实跑 |
| 浏览器实机/移动设备、键盘和屏幕阅读器验收 | 未执行；页面/CSS/HTTP 和响应式规则已检查，不宣称真实终端兼容通过 |
| 远程 MySQL TLS、邮件/部署/备份恢复 | 没有目标或连接，不在本次基础验收范围，真实试用前必须完成 |
| 完整预约、并发防冲突、越权、DST、幂等、通知恢复 | 业务尚未开发，不把基础测试当作业务验收 |
| 业务答复 | open-questions.md 保持待确认；不阻塞工程基础，但阻塞对应功能实现 |

工程初始化完成不代表产品已可发布。后续入口为根 AGENTS.md、正式需求、.memories/ 与 next-development.md，无须重复读取模板或重新初始化。
