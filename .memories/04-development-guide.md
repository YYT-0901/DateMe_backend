# 开发与验证

实际完整命令见根README。首次go mod download、python scripts/init-local.py；准备MySQL和SMTP，迁移账号运行go run ./cmd/dateme -migrate，然后普通账号go run ./cmd/dateme。本机已有原生依赖，可scripts/local.ps1运行，应用8080、邮件收件箱8025。

scripts/dev.ps1支持install/init/migrate/preview/run/fmt/check/test/integration/build；check=格式+vet+test，build生成bin/dateme.exe。默认测试跳过数据库项；显式MYSQL_*指向独立*_test库、DATEME_MYSQL_TEST=1启用database/service集成，自动迁移仅在测试中执行。测试不读.env，结束清除OS覆盖。

scripts/check-api.py针对独立本机测试应用+Mailpit创建合成fixture，scripts/check-browser.cjs再通过真实Chrome操作。需要可选Playwright和CHROME_PATH，步骤/实际结果见.tasks/implementation.md；无fixture响应拦截。业务运行不依赖这些开发工具。

-preview不连库，只能看登录界面，ready503和写503属预期；不能声称业务可用。Docker Compose和远程CI未在本机执行，不把配置存在当作通过。
