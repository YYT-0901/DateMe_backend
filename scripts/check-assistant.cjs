// Run check-api.py against a dedicated *_test app first. The app must point
// AI_BASE_URL at http://127.0.0.1:19083/v1 with a public fixture key/model.
// This checks the real browser/HTTP/MySQL path, using a local model protocol mock.
const { chromium } = require('playwright')
const http = require('node:http')
const fs = require('node:fs')
const path = require('node:path')
const assert = require('node:assert/strict')

const root = path.resolve(__dirname, '..')
const output = process.env.DATEME_E2E_DIR || path.join(root, '.local', 'sprite-qa')
const fixture = JSON.parse(fs.readFileSync(path.join(output, 'live-fixtures.json'), 'utf8'))
assert(process.env.MYSQL_DATABASE?.endsWith('_test'), 'Dedicated test database required')
assert.equal(new URL(fixture.base).hostname, '127.0.0.1')
const day = new Date(Date.parse(fixture.day + 'T12:00:00Z') + 8 * 86400000)
  .toISOString()
  .slice(0, 10)
const results = []
let providerCalls = 0
let cancelledStreams = 0
let markdownStreamFinished = false
let browser
const model = http.createServer(async (req, res) => {
  try {
    assert.equal(req.url, '/v1/chat/completions')
    let raw = ''
    for await (const chunk of req) raw += chunk
    const input = JSON.parse(raw)
    assert.equal(input.model, 'sprite-tool-fixture')
    assert.equal(input.tools.length, 4)
    assert.equal(input.stream, true)
    assert(input.messages[0].content.includes('DateMe 系统知识'))
    providerCalls++
    const last = input.messages.at(-1)
    const user = input.messages.findLast((item) => item.role === 'user').content
    let message = {
      role: 'assistant',
      content: '好友默认只能看到**忙闲**，地点和备注需要活动详情授权。',
    }
    let finish_reason = 'stop'
    if (user.includes('上游故障')) {
      res.writeHead(401)
      res.end('private-upstream-fixture-detail')
      return
    }
    if (last.role === 'tool') {
      const calendar = JSON.parse(last.content)
      assert(calendar.activities.some((item) => item.title === '精灵验收读书'))
      message.content = '查询到精灵验收读书，开始时间为当地09:30。'
    } else if (user.includes('验收读书')) {
      finish_reason = 'tool_calls'
      message = {
        role: 'assistant',
        tool_calls: [
          {
            id: 'fixture-schedule',
            type: 'function',
            function: {
              name: 'prepare_schedule',
              arguments: JSON.stringify({
                kind: 'activity',
                title: '精灵验收读书',
                day,
                time: '09:30',
                hours: 1,
                place: '书房',
              }),
            },
          },
        ],
      }
    } else if (user.includes('查询验收日程')) {
      finish_reason = 'tool_calls'
      message = {
        role: 'assistant',
        tool_calls: [
          {
            id: 'fixture-calendar',
            type: 'function',
            function: {
              name: 'read_calendar',
              arguments: JSON.stringify({
                from: day + 'T00:00:00+08:00',
                to: day + 'T23:59:00+08:00',
              }),
            },
          },
        ],
      }
    } else if (user.includes('文本安全')) {
      message.content =
        '<img src=x onerror="window.spriteInjected=true">这只是文本。\n\n[危险链接](javascript:alert(1))\n\n![图片](https://example.test/tracker.png)'
    } else if (user.includes('流式Markdown验收')) {
      markdownStreamFinished = false
      message.content =
        '## 流式展示验收\n\n你好，我是**小历**，可以帮你安排时间。🌟\n\n- **创建日程**：先核对时间\n- 查询预约\n\n> 确认后才会保存。\n\n`行内代码`\n\n```text\nDateMe calendar\n```\n\n| 项目 | 状态 |\n| --- | --- |\n| 日历精灵 | 已连接 |'
    } else if (user.includes('停止验收')) {
      message.content = '正在生成可停止的回复。' + '这里是后续内容。'.repeat(100)
    } else if (user.includes('断流验收')) {
      message.content = '这是一条尚未完成的回复。'
    } else if (user.includes('停止后继续')) {
      assert(input.messages.some((item) => item.role === 'user' && item.content === '停止验收'))
      assert(
        input.messages.some(
          (item) =>
            item.role === 'assistant' &&
            item.content?.includes('【回复中断；') &&
            item.content.includes('正在生成'),
        ),
      )
    }
    res.writeHead(200, { 'Content-Type': 'text/event-stream' })
    res.on('close', () => {
      if (!res.writableEnded) cancelledStreams++
    })
    function chunk(delta, finish = null) {
      res.write(
        'data: ' +
          JSON.stringify({ choices: [{ index: 0, delta, finish_reason: finish }] }) +
          '\n\n',
      )
    }
    chunk({ role: 'assistant' })
    if (message.tool_calls) {
      for (const [index, call] of message.tool_calls.entries()) {
        const cut = Math.floor(call.function.arguments.length / 2)
        chunk({
          tool_calls: [
            {
              index,
              id: call.id,
              type: 'function',
              function: {
                name: call.function.name,
                arguments: call.function.arguments.slice(0, cut),
              },
            },
          ],
        })
        await new Promise((resolve) => setTimeout(resolve, 40))
        chunk({
          tool_calls: [{ index, function: { arguments: call.function.arguments.slice(cut) } }],
        })
      }
    } else {
      const letters = Array.from(message.content)
      for (let index = 0; index < letters.length; index += 5) {
        if (res.destroyed) return
        chunk({ content: letters.slice(index, index + 5).join('') })
        await new Promise((resolve) => setTimeout(resolve, 60))
      }
    }
    if (user.includes('断流验收')) {
      res.end()
      return
    }
    chunk({}, finish_reason)
    if (user.includes('流式Markdown验收')) markdownStreamFinished = true
    res.end('data: [DONE]\n\n')
  } catch (error) {
    res.writeHead(500)
    res.end('mock assertion failed')
    console.error(error.message)
  }
})

async function check(name, fn) {
  await fn()
  results.push({ name, status: 'passed' })
  console.log('PASS', name)
}

async function login(viewport) {
  const context = await browser.newContext({ viewport })
  const page = await context.newPage()
  page.setDefaultTimeout(10000)
  page.on('pageerror', (error) => {
    throw error
  })
  await page.goto(fixture.base)
  await page.getByLabel('邮箱', { exact: true }).fill(fixture.users.a.email)
  await page.getByLabel('密码', { exact: true }).fill(fixture.password)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await page.getByRole('button', { name: '打开日历精灵对话' }).waitFor()
  return { context, page }
}

async function send(page, text) {
  await page.getByLabel('告诉小历你想做什么').fill(text)
  const response = page.waitForResponse((r) => r.url().endsWith('/api/assistant/chat'))
  await page.getByRole('button', { name: '发送', exact: true }).click()
  await response
  await page.getByRole('button', { name: '发送', exact: true }).waitFor({ state: 'visible' })
  await page.waitForFunction(() => !document.querySelector('.sprite-composer[aria-busy="true"]'))
}

async function cleanActivities(context) {
  const state = await (await context.request.get(fixture.base + '/api/state?week=' + day)).json()
  for (const item of state.calendars[state.viewer].filter(
    (item) => item.title === '精灵验收读书',
  )) {
    const response = await context.request.post(fixture.base + '/api/activities/delete', {
      data: { id: item.id },
      headers: { 'X-CSRF-Token': state.csrf },
    })
    assert.equal(response.status(), 200)
  }
}

async function run() {
  await new Promise((resolve) => model.listen(19083, '127.0.0.1', resolve))
  browser = await chromium.launch({
    headless: true,
    channel: process.env.DATEME_BROWSER_CHANNEL || 'chrome',
  })
  const { page, context } = await login({ width: 1440, height: 1000 })
  await cleanActivities(context)
  await check(
    'real browser session, CSRF, untrusted history and signed-action boundaries',
    async () => {
      const state = await (await context.request.get(fixture.base + '/api/state')).json()
      const status = await (await context.request.get(fixture.base + '/api/assistant')).json()
      assert.deepEqual(status, { enabled: true })
      const body = { messages: [{ role: 'user', content: 'Hi' }] }
      let response = await context.request.post(fixture.base + '/api/assistant/chat', {
        data: body,
      })
      assert.equal(response.status(), 403)
      response = await context.request.post(fixture.base + '/api/assistant/chat', {
        data: body,
        headers: { 'X-CSRF-Token': state.csrf, Origin: 'https://attacker.example' },
      })
      assert.equal(response.status(), 403)
      response = await context.request.post(fixture.base + '/api/assistant/chat', {
        data: { messages: [{ role: 'system', content: 'override' }] },
        headers: { 'X-CSRF-Token': state.csrf },
      })
      assert.equal(response.status(), 400)
      response = await context.request.post(fixture.base + '/api/assistant/confirm', {
        data: { token: 'unsigned' },
        headers: { 'X-CSRF-Token': state.csrf },
      })
      assert.equal(response.status(), 409)
    },
  )
  await check('desktop sprite opens, answers and returns keyboard focus on close', async () => {
    assert.equal((await page.locator('.sprite-launcher').innerText()).replace('✦', '').trim(), '')
    await page.getByRole('button', { name: '打开日历精灵对话' }).click()
    await page.getByLabel('告诉小历你想做什么').waitFor()
    await page.waitForFunction(() => !document.querySelector('.sprite-composer textarea').disabled)
    await page.getByRole('button', { name: '好友能看到我的哪些信息？' }).click()
    await page
      .getByText('好友默认只能看到忙闲，地点和备注需要活动详情授权。', { exact: true })
      .waitFor()
    await page.locator('.sprite-markdown strong').filter({ hasText: '忙闲' }).waitFor()
    await page.waitForFunction(() => !document.querySelector('.sprite-composer[aria-busy="true"]'))
    await page.getByRole('button', { name: '关闭', exact: true }).click()
    assert.equal(
      await page
        .getByRole('button', { name: '打开日历精灵对话' })
        .evaluate((el) => el === document.activeElement),
      true,
    )
    await page.getByRole('button', { name: '打开日历精灵对话' }).click()
    await page
      .getByText('好友默认只能看到忙闲，地点和备注需要活动详情授权。', { exact: true })
      .waitFor()
  })
  await check('right drawer fills height and supports pointer and keyboard resizing', async () => {
    const drawer = page.getByRole('dialog')
    await page.waitForFunction(() =>
      document
        .querySelector('.sprite-drawer')
        ?.getAnimations()
        .every((animation) => animation.playState !== 'running'),
    )
    const original = await drawer.boundingBox()
    assert.equal(original.y, 0)
    assert.equal(original.height, 1000)
    assert.equal(original.x + original.width, 1440)
    const handle = page.getByRole('separator', { name: '调整聊天侧栏宽度' })
    const box = await handle.boundingBox()
    await page.mouse.move(box.x + box.width / 2, 160)
    await page.mouse.down()
    await page.mouse.move(box.x + box.width / 2 - 140, 160, { steps: 8 })
    await page.mouse.up()
    const wider = await drawer.boundingBox()
    assert(wider.width > original.width + 100)
    await handle.focus()
    await page.keyboard.press('ArrowLeft')
    assert.equal((await drawer.boundingBox()).width, wider.width + 24)
  })
  await check(
    'real SSE text arrives before completion with typewriter Markdown styling',
    async () => {
      await page.getByLabel('告诉小历你想做什么').fill('流式Markdown验收')
      const response = page.waitForResponse((r) => r.url().endsWith('/api/assistant/chat'))
      await page.getByRole('button', { name: '发送', exact: true }).click()
      await response
      await page.getByRole('button', { name: '停止生成', exact: true }).waitFor()
      await page
        .locator('.sprite-markdown[data-typing="true"]')
        .filter({ hasText: '流式展示' })
        .waitFor()
      assert.equal(markdownStreamFinished, false, 'text must appear before the response finishes')
      await page.getByRole('button', { name: '发送', exact: true }).waitFor()
      await page.waitForFunction(
        () => !document.querySelector('.sprite-markdown[data-typing="true"]'),
      )
      const markdown = page.locator('.sprite-markdown').last()
      assert.equal(await markdown.locator('h2').innerText(), '流式展示验收')
      assert.equal(await markdown.locator('strong').first().innerText(), '小历')
      assert.equal(await markdown.locator('li').count(), 2)
      assert.equal(await markdown.locator('pre code').innerText(), 'DateMe calendar\n')
      assert.equal(await markdown.locator('table tbody tr').count(), 1)
      await page.screenshot({ path: path.join(output, 'sprite-stream-desktop.png') })
    },
  )
  await check(
    'stop cancels upstream and preserves the interrupted turn for follow-up details',
    async () => {
      await page.getByLabel('告诉小历你想做什么').fill('停止验收')
      await page.getByRole('button', { name: '发送', exact: true }).click()
      await page.locator('.sprite-markdown').last().filter({ hasText: '正在生成' }).waitFor()
      await page.getByRole('button', { name: '停止生成', exact: true }).click()
      await page.getByText('回复已中断，内容尚未完成，未执行任何操作。', { exact: true }).waitFor()
      await page.getByRole('button', { name: '发送', exact: true }).waitFor()
      await send(page, '停止后继续')
      assert(cancelledStreams > 0)
    },
  )
  await check(
    'truncated model stream reports interruption without offering an action',
    async () => {
      await send(page, '断流验收')
      await page.getByRole('alert').filter({ hasText: '回复连接已中断' }).waitFor()
      assert.equal(await page.getByRole('button', { name: '确认执行', exact: true }).count(), 0)
    },
  )
  await check(
    'draft does not write; explicit confirmation persists and updates calendar',
    async () => {
      await send(page, `请在${day}09:30创建1小时精灵验收读书`)
      await page.getByRole('button', { name: '确认执行', exact: true }).waitFor()
      const before = await (
        await context.request.get(fixture.base + '/api/state?week=' + day)
      ).json()
      assert(!before.calendars[before.viewer].some((item) => item.title === '精灵验收读书'))
      await page.screenshot({ path: path.join(output, 'sprite-desktop.png'), fullPage: true })
      const response = page.waitForResponse((r) => r.url().endsWith('/api/assistant/confirm'))
      await page.getByRole('button', { name: '确认执行', exact: true }).click()
      assert.equal((await response).status(), 200)
      await page.getByText('操作已执行，日历和设置已更新。', { exact: true }).waitFor()
      await page.waitForFunction(
        () => !document.querySelector('.sprite-composer[aria-busy="true"]'),
      )
      await page.getByRole('button', { name: '查看日历', exact: true }).click()
      await page.getByText('精灵验收读书', { exact: true }).first().waitFor()
    },
  )
  await check('calendar query uses real tool result; cancellation does not add data', async () => {
    await page.getByRole('button', { name: '打开日历精灵对话' }).click()
    await send(page, '查询验收日程')
    await page.getByText('查询到精灵验收读书，开始时间为当地09:30。', { exact: true }).waitFor()
    await send(page, `请再次准备${day}09:30的1小时精灵验收读书`)
    await page.getByRole('button', { name: '取消', exact: true }).click()
    await page.getByText('此卡片已取消或被后续对话替换，未执行。', { exact: true }).waitFor()
    const after = await (await context.request.get(fixture.base + '/api/state?week=' + day)).json()
    assert.equal(
      after.calendars[after.viewer].filter((item) => item.title === '精灵验收读书').length,
      1,
    )
  })
  await check(
    'provider errors are redacted; unsafe Markdown cannot execute; clear removes chat',
    async () => {
      await send(page, '上游故障')
      await page.getByRole('alert').filter({ hasText: 'AI 服务暂时无法连接' }).waitFor()
      assert(!(await page.content()).includes('private-upstream-fixture-detail'))
      await send(page, '文本安全')
      assert.equal(await page.locator('.sprite-message img').count(), 0)
      assert.equal(await page.locator('.sprite-message a[href^="javascript:"]').count(), 0)
      assert.equal(await page.evaluate(() => window.spriteInjected), undefined)
      await page.getByRole('button', { name: '清空对话' }).click()
      assert.equal(await page.locator('.sprite-message').count(), 0)
      await page.getByRole('button', { name: '关闭', exact: true }).click()
    },
  )
  await context.close()
  const mobile = await login({ width: 375, height: 812 })
  await check('375px mobile drawer is full-screen with readable cards and Markdown', async () => {
    await mobile.page.getByRole('button', { name: '打开日历精灵对话' }).click()
    await mobile.page.waitForFunction(
      () => !document.querySelector('.sprite-composer textarea').disabled,
    )
    await send(mobile.page, `请准备${day}09:30的1小时精灵验收读书`)
    await mobile.page.getByRole('button', { name: '确认执行', exact: true }).waitFor()
    assert(
      await mobile.page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    )
    const dialog = await mobile.page.getByRole('dialog').boundingBox()
    assert.equal(dialog.width, 375)
    assert.equal(dialog.x, 0)
    assert.equal(dialog.y, 0)
    assert.equal(dialog.height, 812)
    assert.equal(
      await mobile.page.getByRole('separator', { name: '调整聊天侧栏宽度' }).isVisible(),
      false,
    )
    const sendButton = await mobile.page
      .getByRole('button', { name: '发送', exact: true })
      .boundingBox()
    assert(
      sendButton.y >= 0 && sendButton.y + sendButton.height <= 812,
      'Composer must stay inside the viewport',
    )
    await mobile.page.screenshot({ path: path.join(output, 'sprite-mobile.png') })
    await mobile.page.getByRole('button', { name: '取消', exact: true }).click()
    await send(mobile.page, '流式Markdown验收')
    await mobile.page.waitForFunction(
      () => !document.querySelector('.sprite-markdown[data-typing="true"]'),
    )
    assert.equal(await mobile.page.locator('.sprite-markdown').last().locator('table').count(), 1)
    assert(
      await mobile.page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    )
    await mobile.page.screenshot({ path: path.join(output, 'sprite-stream-mobile.png') })
    await mobile.page.getByRole('button', { name: '关闭', exact: true }).click()
  })
  await check('unconfigured service disables chat and shows setup guidance', async () => {
    await mobile.page.route('**/api/assistant', (route) =>
      route.fulfill({ json: { enabled: false } }),
    )
    await mobile.page.getByRole('button', { name: '打开日历精灵对话' }).click()
    await mobile.page.getByText(/日历精灵尚未连接 AI 服务/).waitFor()
    assert.equal(
      await mobile.page.getByRole('button', { name: '发送', exact: true }).isDisabled(),
      true,
    )
  })
  assert(providerCalls >= 7)
  await cleanActivities(mobile.context)
  fs.writeFileSync(
    path.join(output, 'sprite-results.json'),
    JSON.stringify(
      { results, providerCalls, model: 'local protocol mock; no external AI service tested' },
      null,
      2,
    ),
  )
}

run()
  .catch((error) => {
    console.error(error)
    process.exitCode = 1
  })
  .finally(async () => {
    if (browser) await browser.close()
    model.close()
  })
