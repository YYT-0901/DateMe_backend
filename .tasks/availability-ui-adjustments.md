# 预约时间设置调整

日期：2026-11-27（Asia/Kuala_Lumpur）。分支：`feat/dev_1.11.0`。
依据：本轮用户三项反馈，关联REQ-003。

## 规则与范围

1. 开始、结束统一为24小时制文本输入，使用一致的高度、字号与格式提示；调整卡片与间距。
2. 偏好改为“不开放预约时间”，勾选后不禁用时间框，保存关闭状态时也保留所填时间。
3. 新注册账号默认不勾选，09:00–21:00开放；注册事务同时保存默认规则。
4. 首页移除“当天开放方式”下拉框，直接保存当天起止时间；保留当天不开放，优先于默认设置。

已有用户明确设置不批量改写；不新增迁移，不改预约版本、提案或活动权限。
主人只能编辑自己的偏好；好友继续只获得有效区间；已有忙碌仍限制双方预约。

## 实现位置

- `web/messages/ui-zh-CN.js`、`web/static/app.css`：统一控件、卡片布局与直接覆盖表单。
- `internal/service/auth.go`：新注册账号在同一事务保存09:00–21:00默认规则。
- `internal/service/availability.go`、`state.go`：关闭默认开放仍保留并返回填写时间。
- `integration_test.go`、`scripts/check-api.py`、`check-browser.cjs`：真实持久化、注册默认值和交互回归。

## 验证

- `scripts/dev.ps1 check`通过；`build`在允许访问Go缓存后通过。正式JS及浏览器脚本语法检查通过。
- 独立MySQL 8.4.13数据库探针及8组业务集成通过，新增验证关闭默认开放仍保存09:30–21:30，
  且当天显式区间能覆盖默认关闭；原有并发、权限、版本及通知回归通过。
- `scripts/check-api.py`的9组真实接口场景通过，5个真实注册账号均返回默认开放09:00–21:00。
- 原有8组浏览器场景通过；更新后的默认时间场景独立通过：初始不勾选、控件类型一致、
  勾选后可编辑、保存后重载保留时间、取消勾选恢复开放、首页无方式下拉框、当天关闭及自定义覆盖。
- 已查看`.local/browser-qa/availability-desktop.png`、`availability-mobile.png`、
  `availability-date.png`；桌面及390px手机布局无横向溢出，两框高度对齐。
- 浏览器脚本导航增加等待保存结束，避免保存期间点击导航被忽略。
- 使用任务专用临时容器`dateme-hours-test-1127`、`dateme-hours-mail-1127`，测试服务端口18086。
  完成后停止测试进程及容器，移除临时合成数据；没有修改用户正在使用的数据库或服务进程。
- `git diff --check`通过。本轮不新增迁移，已有迁移0002仍为运行前提。

## 2026-11-29 · React time picker

Both REQ-003 forms now share the 24-hour hour-and-minute picker in
`DateMe_frontend/src/components/ui.tsx`. The end hour alone offers 24
and submits `24:00`. The payload and availability rules are unchanged.

Frontend build and backend checks passed. An isolated browser fixture
covered keyboard selection, saving and reloading paused defaults, and
the date override payload `14:37–24:00` at 375 px. The existing live
browser scenario was updated for the new controls. Live persistence was
outside the fixture check.

The user clarified that both forms should use an analog clock face. The shared
React picker now uses two hour rings, a minute dial with single-minute
adjustment, and a separate end-of-day option. Browser fixture coverage includes
keyboard focus, Escape closing the picker inside the date dialog, and reopening
a saved 14:37–24:00 date override at 375 px.

Both clock controls now open a compact modal outside the form layout.
Browser fixture checks verified stable form geometry on desktop and at
375 px, focus returning to the clock trigger, and Escape dismissing only
the clock when opened from the calendar availability dialog.
