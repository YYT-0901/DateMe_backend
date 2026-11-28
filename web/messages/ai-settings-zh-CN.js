(function (root) {
  "use strict";

  const api = root.DateMeAPI;
  const labels = {
    "profile:read": "读取账号基本信息",
    "friends:read": "读取已接受的好友",
    "calendar:read": "读取已授权的日历与开放时间",
    "bookings:read": "读取参与的预约与申请",
    "notifications:read": "读取站内消息",
    "notifications:write": "将站内消息标为已读",
    "activities:write": "新建活动与更改活动可见性",
    "availability:write": "更改预约开放时间",
    "bookings:write": "提交、撤回预约请求与发起改期或取消申请",
    "bookings:respond": "处理收到的预约、改期或取消申请",
  };
  const statuses = { active: "有效", expired: "已过期", revoked: "已撤销" };
  const errors = {
    invalid_code: "验证码无效或已过期，请检查邮箱或重新获取。",
    invalid_token_settings: "请检查名称、有效期与确认选项。",
    invalid_scope: "请选择至少一项有效权限。",
    token_limit: "最多可同时保留 10 个有效令牌，请先撤销不用的令牌。",
    rate_limited: "操作过于频繁，请稍后重试。",
    unauthenticated: "登录已过期，请重新登录。",
    secure_transport_required: "AI 接入需要通过已配置的 HTTPS 地址访问。如果已使用 HTTPS，请联系管理员检查反向代理配置。",
    csrf_failed: "页面会话已更新，请刷新后重试。",
  };

  function time(value) {
    return value ? new Date(value).toLocaleString("zh-CN") : "—";
  }

  function mount(panel, h) {
    let challenge = "";
    function alert(message) {
      panel.querySelector("[data-ai-status]").textContent = message;
    }

    function failed(error) {
      alert(errors[error.code] || "操作未完成，请重试。");
    }

    function showSecret(secret) {
      const section = panel.querySelector("[data-ai-secret]");
      const value = section.querySelector("input");
      value.type = "password";
      value.value = secret;
      secret = "";
      section.hidden = false;
      section.scrollIntoView({ block: "nearest" });
    }

    function tokensList(tokens) {
      const list = panel.querySelector("[data-ai-list]");
      list.innerHTML = tokens.length ? tokens.map(function (t) {
        return `<article class="ai-token"><h3>${h(t.name)} <span class="pill">${h(statuses[t.status])}</span></h3><code>${h(t.prefix)}…</code><p>${h(t.scopes.map(function (scope) { return labels[scope] || scope; }).join("、"))}</p><dl><dt>创建时间</dt><dd>${h(time(t.created_at))}</dd><dt>到期时间</dt><dd>${h(time(t.expires_at))}</dd><dt>最近调用</dt><dd>${h(time(t.last_used_at))}${t.last_version ? `（${h(t.last_version)}）` : ""}</dd></dl><div class="row"><button type="button" class="button" data-ai-action="events" data-id="${h(t.id)}" aria-expanded="false">最近操作</button>${t.status === "active" ? `<button type="button" class="button" data-ai-action="revoke" data-id="${h(t.id)}">撤销令牌</button>` : ""}</div><div data-ai-events hidden></div></article>`;
      }).join("") : "<p>还没有 AI 访问令牌。</p>";
    }

    function display(info) {
      const options = info.scopes.map(function (scope) {
        return `<label class="checkbox-row"><input type="checkbox" name="scope" value="${h(scope)}" ${scope.endsWith(":read") ? "checked" : ""}>${h(labels[scope] || scope)}</label>`;
      }).join("");
      panel.innerHTML = `<h2>AI 接入</h2><p>选择 AI 客户端能读取或执行的操作。客户端需支持 HTTPS 请求与安全凭据存储。</p>
      <section class="ai-section"><h3>下载 DateMe Skill</h3><p>在客户端配置下方 API 地址和访问令牌。文件包含接入说明、API 契约与调用示例。</p>
        <dl><dt>API 地址</dt><dd><code>${h(info.api_base)}</code></dd><dt>SHA-256</dt><dd><code>${h(info.skill.sha256)}</code></dd></dl>
        <a class="button" href="/api/ai/skill" download>下载 Skill v${h(info.skill.version)}</a>
      </section>
      <p role="status" aria-live="polite" data-ai-status></p>
      <section class="ai-section" data-ai-secret hidden><h3>复制访问令牌</h3><p>离开页面后，需创建新令牌才能取得新的凭据。</p>
        <label for="ai-secret-value">访问令牌</label><input id="ai-secret-value" type="password" readonly autocomplete="off">
        <div class="row"><button type="button" class="button" data-ai-action="show">显示／隐藏</button><button type="button" class="button" data-ai-action="copy">复制</button><button type="button" class="button" data-ai-action="close">关闭</button></div>
      </section>
      <section class="ai-section"><h3>创建访问令牌</h3><form data-ai-create><fieldset>
        <div class="field"><label for="ai-name">名称</label><input id="ai-name" name="name" maxlength="80" required></div>
        <div class="field"><label for="ai-expiry">有效天数（1–365）</label><input id="ai-expiry" name="days" type="number" min="1" max="365" value="90" required></div>
        <div class="field"><label for="ai-preset">权限预设</label><select id="ai-preset" name="preset"><option value="read">只读</option><option value="scheduling">日程协调</option><option value="all">全部支持的权限</option><option value="custom" disabled>自定义</option></select></div>
        <fieldset class="ai-scopes"><legend>具体权限</legend>${options}</fieldset>
        <div class="field"><label for="ai-code">邮箱验证码</label><div class="code-row"><input id="ai-code" name="code" inputmode="numeric" pattern="[0-9]{6}" autocomplete="one-time-code" required><button type="button" class="button" data-ai-action="code">获取验证码</button></div></div>
        <label class="checkbox-row"><input type="checkbox" name="acknowledged" required>我知道令牌只显示一次，丢失后需重新创建。</label>
        <button type="submit" class="button primary">创建令牌</button>
      </fieldset></form></section>
      <section class="ai-section"><h3>管理令牌</h3><div data-ai-list></div></section>`;
      tokensList(info.tokens);
    }

    panel.addEventListener("change", function (event) {
      const input = event.target;
      if (input.name === "preset") {
        panel.querySelectorAll("[name=scope]").forEach(function (check) {
          check.checked = input.value === "all" || check.value.endsWith(":read") ||
            (input.value === "scheduling" && check.value === "bookings:write");
        });
      } else if (input.name === "scope") {
        panel.querySelector("[name=preset]").value = "custom";
      }
    });

    panel.addEventListener("submit", async function (event) {
      const form = event.target.closest("[data-ai-create]");
      if (!form) return;
      event.preventDefault();
      if (!challenge) {
        alert("请先获取邮箱验证码。");
        return;
      }
      const data = new FormData(form);
      const controls = form.querySelector("fieldset");
      controls.disabled = true;
      try {
        const result = await api.post("/api/ai/tokens", {
          name: data.get("name"), scopes: data.getAll("scope"), expires_in_days: Number(data.get("days")),
          challenge, code: data.get("code"), acknowledged: data.has("acknowledged"),
        });
        challenge = "";
        form.reset();
        if (!panel.isConnected) return;
        showSecret(result.secret);
        delete result.secret;
        alert("令牌已创建。请复制并保存在客户端的凭据设置中。");
        tokensList((await api.post("/api/ai/tokens")).tokens);
      } catch (error) {
        failed(error);
      } finally {
        controls.disabled = false;
      }
    });

    panel.addEventListener("click", async function (event) {
      const button = event.target.closest("[data-ai-action]");
      if (!button) return;
      const action = button.dataset.aiAction;
      const section = panel.querySelector("[data-ai-secret]");
      const secret = section.querySelector("input");
      button.disabled = true;
      try {
        if (action === "code") {
          const result = await api.post("/api/ai/tokens/code", {});
          challenge = result.challenge;
          alert("验证码已提交发送，请查看邮箱。");
        } else if (action === "show") {
          secret.type = secret.type === "password" ? "text" : "password";
        } else if (action === "copy") {
          try {
            await navigator.clipboard.writeText(secret.value);
            alert("令牌已复制。");
          } catch (_) {
            alert("无法访问剪贴板。请显示令牌并手动复制。");
          }
        } else if (action === "close") {
          secret.value = "";
          section.hidden = true;
        } else {
          const path = "/api/ai/tokens/" + encodeURIComponent(button.dataset.id);
          if (action === "revoke") {
            if (!window.confirm("撤销后，使用此令牌的客户端将无法继续调用。确定撤销？")) return;
            await api.post(path + "/revoke", {});
            alert("令牌已撤销。");
            tokensList((await api.post("/api/ai/tokens")).tokens);
          } else if (action === "events") {
            const target = button.closest(".ai-token").querySelector("[data-ai-events]");
            if (!target.hidden) {
              target.hidden = true;
              button.setAttribute("aria-expanded", "false");
              return;
            }
            const result = await api.post(path + "/events");
            target.innerHTML = result.events.length ? "<ul>" + result.events.map(function (item) {
              return `<li>${h(time(item.at))} · ${h(item.method)} ${h(item.route)} · ${h(item.result)} · ${h(item.duration_ms)} ms<small>请求编号 ${h(item.request_id)}</small></li>`;
            }).join("") + "</ul>" : "<p>暂无调用记录。</p>";
            target.hidden = false;
            button.setAttribute("aria-expanded", "true");
          }
        }
      } catch (error) {
        failed(error);
      } finally {
        button.disabled = false;
      }
    });

    api.post("/api/ai/tokens").then(display).catch(function (error) {
      panel.innerHTML = '<h2>AI 接入</h2><p role="alert" data-ai-status></p>';
      failed(error);
    });
  }

  root.DateMeAISettings = { mount };
})(globalThis);
