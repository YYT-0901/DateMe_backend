# Go / HTTP / MySQL

范围：cmd/**/*.go、internal/**/*.go、web/embed.go 和迁移 SQL。

- 使用 gofmt、go vet、testing；日志用 slog，错误不含秘密和私人内容。
- HTTP 绑定输入并返回结果，业务逻辑属于业务包；查询传递 context，外部 IO 有超时。
- GORM 优先用 model 推导表名，SQL 参数化，禁止 Raw(fmt.Sprintf(...)) 或拼接输入；更新零值时显式声明列。
- 多步骤写入用 db.WithContext(ctx).Transaction(...)，不手动 Begin/Commit；状态在协议/业务/存储间复用统一类型。
- 普通唯一索引不能阻止时间段重叠，预约确认须覆盖同主人竞争与双方跨角色占用；改期批准须校验当前正式版本与双方新时间，取消申请不得提前释放占用。
- datetime 按 UTC 存取，展示用 IANA 时区；端点与 DST 按确定规则测试，time/tzdata 已嵌入。
- 启动不改表结构，迁移有序且可审查，运行账号与迁移账号权限分离。
- 单元测试无须 MySQL；真实集成测试显式启用，只连接独立 *_test 库，不把 skipped 算通过。

verify：go fmt ./...、go vet ./...、go test ./... 和 build；持久化修改另跑真实 MySQL 测试。
