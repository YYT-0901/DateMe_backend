// Run check-api.py first against an isolated local *_test application.
const { chromium } = require("playwright");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const root = path.resolve(__dirname, "..");
const fixtureDir = process.env.DATEME_E2E_DIR || path.join(root, ".local");
const fixture = JSON.parse(
  fs.readFileSync(path.join(fixtureDir, "live-fixtures.json")),
);
const results = [];
const output = path.join(fixtureDir, "browser-qa");
const contexts = [];
const errors = [];
const title = "一起逛逛新书店 " + Date.now();
let browser;

async function check(name, fn) {
  if (process.env.DATEME_BROWSER_CHECK && !name.includes(process.env.DATEME_BROWSER_CHECK)) return;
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
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await page.getByRole("navigation", { name: "主导航" }).waitFor();
  return page;
}
async function nav(page, name) {
  await page.locator('main[aria-busy="false"]').waitFor();
  if (name === "偏好设置") {
    await page.getByRole("button", { name: "打开偏好设置", exact: true }).click();
    return;
  }
  await page
    .getByRole("navigation", { name: "主导航" })
    .getByRole("link", { name: new RegExp("^" + name) })
    .click();
}
async function refreshed(page) {
  await page.reload();
  await page.getByRole("navigation", { name: "主导航" }).waitFor();
}
async function state(page) {
  return page.evaluate(async function (week) {
    const home = await (await fetch("/api/home")).json();
    const viewer = home.viewer.id;
    const [bookings, friends, settings, notifications, calendars] = await Promise.all([
      fetch("/api/bookings").then(response => response.json()),
      fetch("/api/friends").then(response => response.json()),
      fetch("/api/settings").then(response => response.json()),
      fetch("/api/notifications").then(response => response.json()),
      Promise.all(home.members.map(member =>
        fetch("/api/calendars/" + encodeURIComponent(member.id) + "?week=" + encodeURIComponent(week))
          .then(response => response.json()),
      )),
    ]);
    const people = new Map(home.members.map(person => [person.id, person]));
    for (const person of [settings.person, ...friends.friends, ...friends.people]) {
      people.set(person.id, {...people.get(person.id), ...person});
    }
    return {
      viewer,
      csrf: home.csrf,
      now: home.now,
      week: calendars[0].week,
      people: [...people.values()],
      friendships: home.members.filter(member => member.id !== viewer).map(member => [viewer, member.id]),
      bookings: bookings.bookings,
      proposals: bookings.proposals,
      invites: friends.invitations,
      calendars: Object.fromEntries(calendars.map(calendar => [calendar.owner, calendar.activities])),
      availability: calendars.flatMap(calendar => calendar.availability.map(window => ({...window, owner: calendar.owner}))),
      preferences: {[viewer]: settings.preferences},
      notifications,
    };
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
function clockTrigger(scope, label) {
  return scope.getByRole("button", { name: new RegExp("^" + label + " ") });
}
async function pickAvailabilityTime(page, scope, label, time) {
  const [hour, minute] = time.split(":");
  await clockTrigger(scope, label).click();
  const clock = page.getByRole("dialog", { name: label + "时钟", exact: true });
  if (hour === "24") {
    await clock.getByRole("button", { name: "24:00", exact: true }).click();
    assert.equal(await clock.getByRole("button", { name: "选择分钟，当前 00" }).isDisabled(), true);
  } else {
    await clock.getByRole("button", { name: hour + "时", exact: true }).click();
    const remainder = Number(minute) % 5;
    const mark = String(Number(minute) - remainder).padStart(2, "0");
    await clock.getByRole("button", { name: mark + "分", exact: true }).click();
    for (let index = 0; index < remainder; index++) {
      await clock.getByRole("button", { name: "加一分钟", exact: true }).click();
    }
  }
  await clock.getByRole("button", { name: "完成", exact: true }).click();
}
async function commit(page, endpoint, button) {
  const response = page.waitForResponse(function (value) {
    return (
      value.url().endsWith(endpoint) && value.request().method() === "POST"
    );
  });
  await page.getByRole("button", { name: button, exact: true }).click();
  assert.equal((await response).status(), 200, endpoint);
  await page.getByRole("dialog").waitFor({ state: "hidden" });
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
      "real password sessions render the React desktop interface",
      async function () {
        assert.equal(await a.locator(".prototype-bar").count(), 0);
        assert.equal(
          await a.evaluate(function () {
            return localStorage.length;
          }),
          0,
        );
        await nav(a, "偏好设置");
        await a.getByRole("button", { name: "账号与登录" }).click();
        await a.getByText(fixture.users.a.email, { exact: true }).waitFor();
        await nav(a, "日程");
      },
    );
    await check(
      "friend busy projection hides private title and details in the real DOM",
      async function () {
        const calendarReads = [];
        const recordCalendar = request => {
          const url = new URL(request.url());
          if (request.method() === "GET" && url.pathname.startsWith("/api/calendars/")) calendarReads.push(url.pathname);
        };
        a.on("request", recordCalendar);
        await a.getByRole("button", { name: "陈知夏", exact: true }).click();
        await a.getByRole("button", { name: "下一周", exact: true }).click();
        await a
          .locator(".calendar-event--busy")
          .filter({ hasText: "忙碌" })
          .first()
          .click();
        const text = await a.getByRole("dialog").innerText();
        assert.ok(!text.includes("和顾川喝茶") && !text.includes("青山茶室"));
        await a.getByRole("button", { name: "关闭", exact: true }).click();
        a.off("request", recordCalendar);
        assert.ok(calendarReads.length >= 2);
        assert.ok(calendarReads.every(pathname => pathname === "/api/calendars/" + fixture.users.b.id));
      },
    );
    await check(
      "navigation loads only the selected page resource",
      async function () {
        const reads = [];
        const recordRead = request => {
          const url = new URL(request.url());
          if (request.method() === "GET" && url.pathname.startsWith("/api/")) reads.push(url.pathname);
        };
        a.on("request", recordRead);
        const loaded = a.waitForResponse(response => new URL(response.url()).pathname === "/api/bookings");
        await nav(a, "预约");
        assert.equal((await loaded).status(), 200);
        a.off("request", recordRead);
        assert.ok(reads.includes("/api/bookings"));
        assert.ok(!reads.some(pathname => ["/api/friends", "/api/notifications", "/api/settings"].includes(pathname)));
        assert.ok(!reads.some(pathname => pathname.startsWith("/api/calendars/")));
        await nav(a, "日程");
      },
    );
    await check(
      "self activity persists through a page reload",
      async function () {
        await nav(a, "日程");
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
        const accepted = b.waitForResponse(r => r.url().endsWith("/api/bookings/reply") && r.request().method() === "POST");
        await card(b, bookingID)
          .getByRole("button", { name: "接受预约" })
          .click();
        assert.equal((await accepted).status(), 200);
        await refreshed(a);
        await nav(a, "预约");
        await a.getByRole("button", { name: "全部预约", exact: true }).click();
        await card(a, bookingID)
          .getByRole("button", { name: "查看详情" })
          .click();
        assert.ok(
          (await a.getByRole("dialog").innerText()).includes("正式版本 v1"),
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
        await nav(a, "日程");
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
        const booking = await a.evaluate(async id => {
          const response = await fetch("/api/bookings/" + encodeURIComponent(id));
          return response.json();
        }, bookingID);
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
        await a.locator(".message-row").first().waitFor();
        assert.ok(
          (await a.locator(".message-row").allTextContents()).some(
            function (t) {
              return t.includes("邮件已发送") || t.includes("邮件等待发送");
            },
          ),
        );
        await a
          .getByRole("button", { name: "全部标为已读", exact: true })
          .click();
        await a
          .locator(".message-row--unread")
          .first()
          .waitFor({ state: "detached" });
        await nav(a, "偏好设置");
        await a.getByRole("button", { name: "账号与登录" }).click();
        await a.getByRole("button", { name: "退出登录", exact: true }).click();
        await a
          .getByRole("heading", { name: "登录 DateMe" })
          .waitFor();
        assert.equal(
          await a.evaluate(async function () {
            return (await fetch("/api/home")).status;
          }),
          401,
        );
      },
    );
    await check("daily defaults and date overrides persist through the real UI", async function () {
      const page = await login("a");
      const availabilitySettings = page.getByRole("button", { name: "日程与可见性", exact: true });
      await nav(page, "偏好设置");
      await availabilitySettings.click();
      assert.equal(await page.locator('[name="defaultClosed"]').isChecked(), false);
      assert.equal(await page.locator('[name="defaultStart"]').inputValue(), "09:00");
      assert.equal(await page.locator('[name="defaultEnd"]').inputValue(), "21:00");
      await clockTrigger(page, "开放开始").click();
      const startClock = page.getByRole("dialog", { name: "开放开始时钟", exact: true });
      assert.equal(await startClock.getByRole("button", { name: "24:00", exact: true }).count(), 0);
      await startClock.getByRole("button", { name: "完成", exact: true }).click();
      await page.locator('[name="defaultClosed"]').check();
      assert.equal(await clockTrigger(page, "开放开始").isEnabled(), true);
      assert.equal(await clockTrigger(page, "开放结束").isEnabled(), true);
      await pickAvailabilityTime(page, page, "开放开始", "09:30");
      await pickAvailabilityTime(page, page, "开放结束", "21:30");
      const saved = page.waitForResponse(r => r.url().endsWith("/api/preferences") && r.request().method() === "POST");
      await page.locator('#settings-form button[type="submit"]').click();
      assert.equal((await saved).status(), 200);
      await refreshed(page);
      await nav(page, "偏好设置");
      await availabilitySettings.click();
      assert.equal(await page.locator('[name="defaultClosed"]').isChecked(), true);
      assert.equal(await page.locator('[name="defaultStart"]').inputValue(), "09:30");
      assert.equal(await page.locator('[name="defaultEnd"]').inputValue(), "21:30");
      assert.equal(await page.getByRole("button", { name: "开放开始 09:30", exact: true }).isEnabled(), true);
      await page.locator('[name="defaultClosed"]').uncheck();
      const reopened = page.waitForResponse(r => r.url().endsWith("/api/preferences") && r.request().method() === "POST");
      await page.locator('#settings-form button[type="submit"]').click();
      assert.equal((await reopened).status(), 200);
      const day = new Date(Date.parse(fixture.nextDay + "T12:00:00Z") + 7 * 86400000).toISOString().slice(0, 10);
      async function windows() {
        return page.evaluate(async ({day, owner}) => {
          const calendar = await (await fetch("/api/calendars/" + encodeURIComponent(owner) + "?week=" + encodeURIComponent(day))).json();
          return calendar.availability.filter(w => w.start.startsWith(day));
        }, {day, owner: fixture.users.a.id});
      }
      await nav(page, "日程");
      async function override(mode, start, end) {
        await page.getByRole("button", {name:"开放时间",exact:true}).click();
        const dialog = page.getByRole("dialog", { name: "开放时间", exact: true });
        await dialog.locator('[name="day"]').fill(day);
        assert.equal(await dialog.locator('[name="mode"]').count(), 0);
        await page.locator('[name="dayClosed"]').setChecked(mode === "closed");
        if (mode === "custom") {
          await pickAvailabilityTime(page, dialog, "开放开始", start);
          await pickAvailabilityTime(page, dialog, "开放结束", end);
          await page.screenshot({path:path.join(output,"availability-date.png"),fullPage:true});
        }
        await commit(page, "/api/availability", "保存当天设置");
      }
      assert.equal((await windows())[0].start.slice(11,16), "01:30");
      await override("closed");
      assert.deepEqual(await windows(), []);
      await override("custom", "14:37", "24:00");
      assert.equal((await windows())[0].start.slice(11,16), "06:37");
      assert.equal((await windows())[0].end.slice(11,16), "16:00");
      await nav(page, "偏好设置");
      await availabilitySettings.click();
      await page.screenshot({path:path.join(output,"availability-desktop.png"),fullPage:true});
      await page.setViewportSize({width:390,height:844});
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
      await page.screenshot({path:path.join(output,"availability-mobile.png"),fullPage:true});
    });
    await check("AI settings issue, hide and revoke a credential on desktop and mobile", async function () {
      const page = await login("f");
      await nav(page, "偏好设置");
      await page.getByRole("button", { name: "AI 接入", exact: true }).click();
      const download = page.waitForEvent("download");
      await page.getByRole("link", { name: "下载 Skill v1.11.1" }).click();
      assert.equal((await download).suggestedFilename(), "dateme-skill-v1.11.1.zip");
      await page.getByRole("button", { name: "创建访问令牌", exact: true }).click();
      const dialog = page.getByRole("dialog", { name: "创建访问令牌", exact: true });
      await dialog.getByLabel("权限预设").selectOption("scheduling");
      assert.equal(await dialog.locator('[value="bookings:write"]').isChecked(), true);
      assert.equal(await dialog.locator('[value="bookings:respond"]').isChecked(), false);
      await dialog.getByLabel("权限预设").selectOption("read");
      await dialog.getByLabel("名称", { exact: true }).fill("Browser integration fixture");
      const mail = process.env.DATEME_E2E_MAIL || "http://127.0.0.1:8025";
      const search = mail + "/api/v1/search?query=" + encodeURIComponent("to:" + fixture.users.f.email);
      async function messages() {
        const response = await fetch(search);
        assert.ok(response.ok);
        return (await response.json()).messages || [];
      }
      const before = new Set((await messages()).map(item => item.ID));
      await dialog.getByRole("button", { name: "获取验证码", exact: true }).click();
      await dialog.getByText("验证码已提交发送，请查看邮箱。").waitFor();
      let code;
      for (let attempt = 0; attempt < 40 && !code; attempt++) {
        for (const item of (await messages()).filter(item => !before.has(item.ID))) {
          const body = await (await fetch(mail + "/api/v1/message/" + item.ID)).json();
          code = body.Text.match(/验证码[：:]\s*(\d{6})/)?.[1];
          if (code) break;
        }
        if (!code) await new Promise(resolve => setTimeout(resolve, 250));
      }
      assert.ok(code, "token OTP reached Mailpit");
      await dialog.getByLabel("邮箱验证码", { exact: true }).fill(code);
      await dialog.getByRole("checkbox", { name: /令牌只显示一次/ }).check();
      await dialog.getByRole("button", { name: "创建令牌", exact: true }).click();
      const value = page.getByLabel("访问令牌", { exact: true });
      await value.waitFor();
      assert.equal(await value.getAttribute("type"), "password");
      const secret = await value.inputValue();
      assert.ok(secret.startsWith("dm_live_"));
      const header = { Authorization: "Bearer " + secret };
      const capabilities = await page.request.get(fixture.base + "/api/v1/me", { headers: header });
      assert.equal(capabilities.status(), 200);
      assert.ok((await capabilities.json()).data.scopes.includes("calendar:read"));
      await page.getByRole("button", { name: "关闭", exact: true }).click();
      await value.waitFor({ state: "detached" });
      await page.getByRole("button", { name: "最近操作", exact: true }).click();
      await page.getByText("/api/v1/me", { exact: false }).waitFor();
      await page.setViewportSize({ width: 390, height: 844 });
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
      await page.screenshot({ path: path.join(output, "ai-settings-mobile.png"), fullPage: true });
      await page.getByRole("button", { name: "撤销令牌", exact: true }).click();
      await page.getByRole("button", { name: "确认撤销", exact: true }).click();
      await page.locator(".ai-token").getByText("已撤销", { exact: true }).waitFor();
      const revoked = await page.request.get(fixture.base + "/api/v1/me", { headers: header });
      assert.equal(revoked.status(), 401);
      await page.setViewportSize({ width: 1440, height: 1080 });
      await refreshed(page);
      await nav(page, "偏好设置");
      await page.getByRole("button", { name: "AI 接入", exact: true }).click();
      await page.locator(".ai-token").getByText("已撤销", { exact: true }).waitFor();
      assert.equal(await value.count(), 0);
    });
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
