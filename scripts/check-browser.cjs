// Run check-api.py first against an isolated local *_test application.
const { chromium } = require("playwright");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const root = path.resolve(__dirname, "..");
const fixture = JSON.parse(
  fs.readFileSync(path.join(root, ".local/live-fixtures.json")),
);
const results = [];
const output = path.join(root, ".local/browser-qa");
const contexts = [];
const errors = [];
const title = "一起逛逛新书店 " + Date.now();
let browser;

async function check(name, fn) {
  await fn();
  results.push({ name, status: "passed" });
  console.log("PASS", name);
}
async function login(key, mobile = false) {
  const context = await browser.newContext({
    viewport: mobile
      ? { width: 390, height: 844 }
      : { width: 1440, height: 1080 },
  });
  contexts.push(context);
  const page = await context.newPage();
  page.setDefaultTimeout(10000);
  page.on("pageerror", function (error) {
    errors.push(error.message);
  });
  await page.goto(fixture.base);
  await page.getByLabel("邮箱", { exact: true }).fill(fixture.users[key].email);
  await page.getByLabel("密码", { exact: true }).fill(fixture.password);
  await page.getByRole("button", { name: "进入我的日程" }).click();
  await page.locator(".profile").waitFor({ state: "attached" });
  return page;
}
async function nav(page, name) {
  await page
    .locator(".nav")
    .getByRole("button", { name: new RegExp("^" + name) })
    .click();
}
async function refreshed(page) {
  await page.reload();
  await page.locator(".profile").waitFor();
}
async function state(page) {
  return page.evaluate(async function (week) {
    return (await fetch("/api/state?week=" + week)).json();
  }, fixture.week);
}
function card(page, id) {
  return page.locator('[data-booking="' + id + '"]');
}
async function fillRange(page, time) {
  await page.getByLabel("日期", { exact: true }).fill(fixture.day);
  await page.getByLabel("开始时间", { exact: true }).fill(time);
  await page.getByLabel("时长（小时）", { exact: true }).fill("1");
}
async function commit(page, endpoint, button) {
  const response = page.waitForResponse(function (value) {
    return (
      value.url().endsWith(endpoint) && value.request().method() === "POST"
    );
  });
  await page.getByRole("button", { name: button, exact: true }).click();
  assert.equal((await response).status(), 200, endpoint);
  await page.locator("#dialog").waitFor({ state: "hidden" });
}
async function main() {
  assert.ok(
    (process.env.MYSQL_DATABASE || "").endsWith("_test"),
    "explicit isolated test database required",
  );
  assert.ok(
    ["127.0.0.1", "localhost"].includes(new URL(fixture.base).hostname),
    "local test server required",
  );
  fs.mkdirSync(output, { recursive: true });
  browser = await chromium.launch({
    headless: true,
    ...(process.env.CHROME_PATH
      ? { executablePath: process.env.CHROME_PATH }
      : {}),
  });
  try {
    const a = await login("a");
    const b = await login("b");
    await check(
      "real password sessions render the approved desktop interface",
      async function () {
        assert.equal(await a.locator(".prototype-bar").count(), 0);
        assert.equal(
          await a.evaluate(function () {
            return localStorage.length;
          }),
          0,
        );
        assert.ok(
          (await a.locator(".profile").innerText()).includes(
            fixture.users.a.email,
          ),
        );
      },
    );
    await check(
      "friend busy projection hides private title and details in the real DOM",
      async function () {
        await a.getByRole("button", { name: "查看陈知夏的日历" }).click();
        await a.getByRole("button", { name: "下一周", exact: true }).click();
        await a
          .locator(".calendar-event.private")
          .filter({ hasText: "忙碌" })
          .first()
          .click();
        const text = await a.locator("#dialog").innerText();
        assert.ok(!text.includes("和顾川喝茶") && !text.includes("青山茶室"));
        await a.getByRole("button", { name: "关闭弹窗" }).click();
      },
    );
    await check(
      "self activity persists through a page reload",
      async function () {
        await nav(a, "我的日程");
        await a.getByRole("button", { name: "新增活动", exact: true }).click();
        await a.getByLabel("活动名称", { exact: true }).fill("留一点时间读书");
        await fillRange(a, "09:30");
        await commit(a, "/api/activities", "保存自建活动");
        await a
          .locator(".calendar-event")
          .filter({ hasText: "留一点时间读书" })
          .waitFor();
        await refreshed(a);
        assert.ok(
          (await state(a)).calendars[fixture.users.a.id].some(function (x) {
            return (
              x.title === "留一点时间读书" && x.start.startsWith(fixture.day)
            );
          }),
        );
      },
    );
    let bookingID;
    await check(
      "request submission and counterparty acceptance use real MySQL state",
      async function () {
        await nav(a, "预约");
        await a.getByRole("button", { name: "发起预约", exact: true }).click();
        await a.getByLabel("想约哪位朋友").selectOption(fixture.users.b.id);
        await a.getByLabel("一起做点什么").fill(title);
        await fillRange(a, "15:30");
        await a.getByLabel("地点", { exact: false }).fill("转角书店");
        await a
          .getByRole("button", { name: "发送预约请求", exact: true })
          .click();
        await a.locator(".booking-card").filter({ hasText: title }).waitFor();
        const pending = (await state(a)).bookings.find(function (x) {
          return x.title === title;
        });
        assert.equal(pending.status, "pending");
        bookingID = pending.id;
        await refreshed(b);
        await nav(b, "预约");
        await card(b, bookingID)
          .getByRole("button", { name: "接受预约" })
          .click();
        await refreshed(a);
        await nav(a, "预约");
        await a.getByRole("button", { name: "全部预约", exact: true }).click();
        await card(a, bookingID)
          .getByRole("button", { name: "查看详情" })
          .click();
        assert.ok(
          (await a.locator("#dialog").innerText()).includes("正式版本 v1"),
        );
      },
    );
    await check(
      "persisted modification is approved by the other account and creates v2",
      async function () {
        await a.getByRole("button", { name: "申请改期", exact: true }).click();
        await fillRange(a, "17:30");
        await commit(a, "/api/proposals", "发送修改申请");
        assert.equal(
          (await state(a)).bookings.find(function (x) {
            return x.id === bookingID;
          }).revision,
          1,
        );
        await refreshed(b);
        await nav(b, "预约");
        await card(b, bookingID)
          .getByRole("button", { name: "查看申请" })
          .click();
        await commit(b, "/api/proposals/reply", "同意改期");
        await refreshed(a);
        await nav(a, "我的日程");
        await a.getByRole("button", { name: "下一周", exact: true }).click();
        await a.locator(".calendar-event").filter({ hasText: title }).waitFor();
        assert.equal(
          (await state(a)).bookings.find(function (x) {
            return x.id === bookingID;
          }).revision,
          2,
        );
        await a.screenshot({
          path: path.join(output, "live-desktop.png"),
          fullPage: true,
        });
      },
    );
    await check(
      "mobile account view fits the viewport with real persisted appointments",
      async function () {
        const mobile = await login("a", true);
        await mobile
          .getByRole("button", { name: "下一周", exact: true })
          .click();
        assert.equal(
          await mobile.evaluate(function () {
            return document.documentElement.scrollWidth > innerWidth;
          }),
          false,
        );
        assert.equal(await mobile.locator(".agenda").count(), 1);
        await mobile.screenshot({
          path: path.join(output, "live-mobile.png"),
          fullPage: true,
        });
      },
    );
    await check(
      "cancellation remains occupied until counterparty approval then retains history",
      async function () {
        await nav(a, "预约");
        await a.getByRole("button", { name: "全部预约", exact: true }).click();
        await card(a, bookingID)
          .getByRole("button", { name: "查看详情" })
          .click();
        await a.getByRole("button", { name: "申请取消", exact: true }).click();
        await commit(a, "/api/proposals", "发送取消申请");
        assert.equal(
          (await state(a)).bookings.find(function (x) {
            return x.id === bookingID;
          }).status,
          "confirmed",
        );
        await refreshed(b);
        await nav(b, "预约");
        await card(b, bookingID)
          .getByRole("button", { name: "查看申请" })
          .click();
        const approved = b.waitForResponse(function (response) {
          return (
            response.url().endsWith("/api/proposals/reply") &&
            response.request().method() === "POST"
          );
        });
        await b.getByRole("button", { name: "同意取消", exact: true }).click();
        assert.equal((await approved).status(), 200);
        const s = await state(a);
        const booking = s.bookings.find(function (x) {
          return x.id === bookingID;
        });
        assert.equal(booking.status, "cancelled");
        assert.equal(booking.versions.length, 2);
        assert.ok(
          !s.calendars[fixture.users.a.id].some(function (x) {
            return x.bookingId === bookingID;
          }),
        );
      },
    );
    await check(
      "real notifications and session revocation are visible in the UI",
      async function () {
        await refreshed(a);
        await nav(a, "消息");
        await a.locator(".message-card").first().waitFor();
        assert.ok(
          (await a.locator(".message-card").allTextContents()).some(
            function (t) {
              return t.includes("邮件已发送") || t.includes("邮件等待发送");
            },
          ),
        );
        await a
          .getByRole("button", { name: "全部标为已读", exact: true })
          .click();
        await a
          .locator(".message-card.unread")
          .first()
          .waitFor({ state: "detached" });
        await a.getByRole("button", { name: "退出登录", exact: true }).click();
        await a
          .getByRole("heading", { name: "好久不见，欢迎回来。" })
          .waitFor();
        assert.equal(
          await a.evaluate(async function () {
            return (await fetch("/api/state")).status;
          }),
          401,
        );
      },
    );
    assert.deepEqual(errors, [], "browser page errors");
  } catch (error) {
    for (let i = 0; i < contexts.length; i++)
      for (const page of contexts[i].pages())
        await page
          .screenshot({
            path: path.join(output, "live-failure-" + i + ".png"),
            fullPage: true,
          })
          .catch(function () {});
    throw error;
  } finally {
    fs.writeFileSync(
      path.join(output, "live-results.json"),
      JSON.stringify(results, null, 2),
    );
    await browser.close();
  }
}
main().catch(function (error) {
  console.error(error);
  process.exitCode = 1;
});
