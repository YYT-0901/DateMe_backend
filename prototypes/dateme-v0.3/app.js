(function () {
  "use strict";
  const M = window.DateMeModel;
  const STORE = "dateme-review-v03";
  const NOTES = "dateme-review-feedback-v03";
  const app = document.getElementById("app");
  const dialog = document.getElementById("dialog");
  let storageAvailable = true;
  let state = load();
  const ui = {
    view: location.hash.slice(1) || "calendar",
    target: state.viewer,
    week: "2026-11-23",
    mode: matchMedia("(max-width:760px)").matches ? "agenda" : "week",
    showPast: false,
    bookingTab: "inbox",
    bookingFilter: "all",
    friendTab: "friends",
    settingsTab: "general",
    authMode: "password",
    signup: false,
  };
  const icons = {
    calendar:
      '<rect x="3" y="5" width="18" height="16" rx="3"/><path d="M7 3v4m10-4v4M3 11h18m-13 5h2m4 0h2"/>',
    users:
      '<circle cx="9" cy="8" r="3"/><path d="M3 21v-3a6 6 0 0 1 12 0v3m2-16a3 3 0 0 1 0 6m2 10v-3a6 6 0 0 0-2-4"/>',
    inbox:
      '<rect x="4" y="3" width="16" height="18" rx="3"/><path d="M8 8h8m-8 4h8m-8 4h4"/>',
    bell: '<path d="M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9m-9 12h6"/>',
    settings:
      '<path d="m9 3 6 0 .5 3 2 1.2 2.8-1 3 5.2-2.3 2v2.2l2.3 2-3 5.2-2.8-1-2 1.2L15 24H9l-.5-3-2-1.2-2.8 1-3-5.2 2.3-2v-2.2l-2.3-2 3-5.2 2.8 1 2-1.2Z" transform="translate(1 -2) scale(.9)"/><circle cx="12" cy="12" r="3"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    left: '<path d="m14 6-6 6 6 6"/>',
    right: '<path d="m10 6 6 6-6 6"/>',
    close: '<path d="m6 6 12 12M6 18 18 6"/>',
    check: '<path d="m5 12 4 4L19 6"/>',
    lock: '<rect x="5" y="10" width="14" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 5v2"/>',
    clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
    arrow: '<path d="M4 12h16m-6-6 6 6-6 6"/>',
    mail: '<rect x="3" y="5" width="18" height="14" rx="3"/><path d="m3 7 9 6 9-6"/>',
    search: '<circle cx="10" cy="10" r="6"/><path d="m15 15 5 5"/>',
    globe:
      '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a18 18 0 0 1 0 18 18 18 0 0 1 0-18"/>',
    history: '<path d="M3 10a9 9 0 1 1 1 7M3 4v6h6m3-3v5l3 2"/>',
    edit: '<path d="m15 4 5 5M4 20l5-1L20 8a3.5 3.5 0 0 0-5-5L4 14Z"/>',
    download: '<path d="M12 3v12m-5-5 5 5 5-5M4 16v5h16v-5"/>',
    info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v6m0-10v.1"/>',
    location:
      '<path d="M19 10c0 5-7 11-7 11S5 15 5 10a7 7 0 0 1 14 0Z"/><circle cx="12" cy="10" r="2"/>',
    reset: '<path d="M4 10a8 8 0 1 1 1 8M4 4v6h6"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1 1m12 12 1 1M5 19l1-1M18 6l1-1"/>',
  };
  const nav = [
    { id: "calendar", label: "我的日程", icon: "calendar" },
    { id: "bookings", label: "预约", icon: "inbox" },
    { id: "friends", label: "好友", icon: "users" },
    { id: "messages", label: "消息", icon: "bell" },
    { id: "settings", label: "偏好设置", icon: "settings" },
  ];
  const statuses = {
    pending: ["待确认", "amber"],
    confirmed: ["已确认", "green"],
    rejected: ["已拒绝", "red"],
    withdrawn: ["已撤回", ""],
    expired: ["已失效", ""],
    cancelled: ["已取消", ""],
    approved: ["已同意", "green"],
  };
  let toastTimer;

  function load() {
    try {
      const data = JSON.parse(localStorage.getItem(STORE));
      if (
        data &&
        data.format === 3 &&
        Array.isArray(data.people) &&
        Array.isArray(data.proposals) &&
        M.person(data, data.viewer)
      )
        return data;
    } catch (error) {
      storageAvailable = false;
    }
    return M.seed();
  }
  function save() {
    try {
      localStorage.setItem(STORE, JSON.stringify(state));
    } catch (error) {
      storageAvailable = false;
    }
  }
  function h(value) {
    return String(value == null ? "" : value).replace(/[&<>"']/g, function (c) {
      return {
        "&": "&amp;",
        "<": "&lt;",
        ">": "&gt;",
        '"': "&quot;",
        "'": "&#39;",
      }[c];
    });
  }
  function icon(name) {
    return `<svg viewBox="0 0 24 24" aria-hidden="true">${icons[name] || icons.calendar}</svg>`;
  }
  function me() {
    return M.person(state, state.viewer);
  }
  function name(id) {
    const p = M.person(state, id);
    return p ? p.name : "朋友";
  }
  function short(id) {
    const p = M.person(state, id);
    return p ? p.short : "朋友";
  }
  function zone() {
    return me().timezone;
  }
  function zoneLabel() {
    return M.ZONES.find(function (z) {
      return z.id === zone();
    }).short;
  }
  function avatar(id, size) {
    const p = M.person(state, id);
    return p
      ? `<span class="avatar ${p.color} ${size || ""}" aria-hidden="true">${h(p.letter)}</span>`
      : "";
  }
  function dateLabel(instant) {
    return new Intl.DateTimeFormat("zh-CN", {
      timeZone: zone(),
      month: "long",
      day: "numeric",
      weekday: "short",
    }).format(new Date(instant));
  }
  function timeLabel(instant) {
    return M.zonedParts(instant, zone()).time;
  }
  function rangeLabel(item) {
    const a = M.zonedParts(item.start, zone());
    const b = M.zonedParts(item.end, zone());
    return `${a.time} – ${b.day !== a.day ? b.day.slice(5).replace("-", "/") + " " : ""}${b.time}`;
  }
  function fullRange(item) {
    return `${dateLabel(item.start)} · ${rangeLabel(item)}`;
  }
  function badge(status) {
    const data = statuses[status] || [status, ""];
    return `<span class="pill ${data[1]}"><i class="dot"></i>${data[0]}</span>`;
  }
  function button(label, action, id, style, extra) {
    return `<button type="button" class="button ${style || ""}" data-action="${action}"${id ? ` data-id="${h(id)}"` : ""} ${extra || ""}>${label}</button>`;
  }
  function empty(title, body, glyph) {
    return `<div class="empty-state">${icon(glyph || "calendar")}<h3>${h(title)}</h3><p>${h(body || "给自己留一点空白，也很好。")}</p></div>`;
  }
  function pendingForMe() {
    return (
      state.bookings.filter(function (b) {
        return b.owner === state.viewer && b.status === "pending";
      }).length +
      state.proposals.filter(function (p) {
        return p.to === state.viewer && p.status === "pending";
      }).length
    );
  }
  function relatedBookings() {
    return state.bookings.filter(function (b) {
      return [b.owner, b.requester].includes(state.viewer);
    });
  }
  function proposalsFor(b) {
    return state.proposals.filter(function (p) {
      return p.booking === b.id && p.status === "pending";
    });
  }
  function lookupActivity(id) {
    return M.allActivities(state).find(function (a) {
      return a.id === id;
    });
  }
  function toast(message) {
    const element = document.getElementById("toast");
    element.textContent = message;
    element.classList.add("visible");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () {
      element.classList.remove("visible");
    }, 3400);
  }
  function showDialog(title, subtitle, body, footer, side) {
    dialog.className = side ? "side-sheet" : "";
    dialog.innerHTML = `<header class="dialog-header"><div><div class="eyebrow">DateMe / ${side ? "活动详情" : "让见面更简单"}</div><h2 id="dialog-title">${h(title)}</h2>${subtitle ? `<p>${h(subtitle)}</p>` : ""}</div><button class="icon-button" type="button" data-action="close" aria-label="关闭弹窗">${icon("close")}</button></header><div class="dialog-body">${body}</div>${footer ? `<footer class="dialog-footer">${footer}</footer>` : ""}`;
    if (!dialog.open) dialog.showModal();
  }
  function closeDialog() {
    dialog.close();
  }
  function formError(error) {
    const field =
      dialog.querySelector("[data-form-error]") ||
      app.querySelector("[data-form-error]");
    if (field) {
      field.innerHTML = `<div class="inline-error" role="alert">${h(error.message)}</div>`;
      field.scrollIntoView({ block: "nearest" });
    } else toast(error.message);
  }
  function navigate(view) {
    ui.view = view;
    if (view === "calendar") ui.target = state.viewer;
    if (location.hash !== `#${view}`) location.hash = view;
    render();
    window.scrollTo(0, 0);
  }
  function viewCalendar(id) {
    if (id !== state.viewer && !M.areFriends(state, state.viewer, id)) {
      toast("接受好友邀请后，才能查看对方日历。");
      return;
    }
    ui.target = id;
    ui.view = "calendar";
    location.hash = "calendar";
    closeDialog();
    render();
  }
  function render() {
    if (
      ![
        "calendar",
        "bookings",
        "friends",
        "messages",
        "settings",
        "auth",
      ].includes(ui.view)
    )
      ui.view = "calendar";
    const bar = `<div class="prototype-bar"><div><span class="tag">评审原型 v0.3</span><span class="prototype-description">虚拟数据 · 不连接数据库 · 不发送邮件</span><span class="demo-clock">演示日期 2026.11.26</span></div><div class="prototype-tools"><label>演示身份 <select id="viewer-select" aria-label="演示身份">${state.people
      .map(function (p) {
        return `<option value="${p.id}" ${p.id === state.viewer ? "selected" : ""}>${h(p.name)}</option>`;
      })
      .join(
        "",
      )}</select></label><button class="text-button" data-action="guide">体验指引</button><button class="text-button" data-action="feedback">记下修改</button><button class="text-button reset-tool" data-action="reset">重置</button></div></div>`;
    if (ui.view === "auth") {
      app.innerHTML = bar + authPage();
      return;
    }
    const friends = M.friends(state, state.viewer);
    const notificationCount = state.notifications.filter(function (n) {
      return n.to === state.viewer && !n.read;
    }).length;
    const item = nav.find(function (n) {
      return n.id === ui.view;
    });
    const navigation = nav
      .map(function (n) {
        const count =
          n.id === "bookings"
            ? pendingForMe()
            : n.id === "messages"
              ? notificationCount
              : 0;
        return `<button class="nav-item ${ui.view === n.id ? "active" : ""}" data-action="navigate" data-id="${n.id}" ${ui.view === n.id ? 'aria-current="page"' : ""}>${icon(n.icon)}${n.label}${count ? `<span class="nav-count">${count}</span>` : ""}</button>`;
      })
      .join("");
    app.innerHTML = `${bar}<aside class="sidebar"><a href="#calendar" class="brand" data-action="home"><span class="brand-symbol" aria-hidden="true">✳</span>DateMe<span style="color:#b5c698">.</span></a><div class="brand-subtitle">给见面留一点时间</div><nav class="nav" aria-label="主导航">${navigation}</nav><div class="sidebar-label">可预约的朋友 <span style="float:right">${friends.length}</span></div><div>${friends
      .slice(0, 5)
      .map(function (p) {
        return `<button class="person-link ${ui.view === "calendar" && ui.target === p.id ? "selected" : ""}" data-action="friend-calendar" data-id="${p.id}" aria-label="查看${h(p.name)}的日历">${avatar(p.id, "small")}<span>${h(p.name)}</span><i class="dot"></i></button>`;
      })
      .join(
        "",
      )}${!friends.length ? '<p class="small-text subtle" style="padding:0 14px">接受邀请，开始第一段约定。</p>' : ""}</div><div class="sidebar-bottom"><div class="sidebar-note"><strong>不是把日历填满，</strong>是把时间留给想见的人。</div><div class="profile">${avatar(state.viewer)}<div><strong>${h(me().name)}</strong><span class="subtle">${h(me().email)}</span></div><button class="icon-button" data-action="auth" aria-label="查看登录与注册原型">${icon("right")}</button></div></div></aside><div class="workspace"><header class="topbar"><div class="breadcrumb">我的空间 ${icon("right")} <strong>${ui.view === "calendar" && ui.target !== state.viewer ? h(name(ui.target)) + "的日历" : item.label}</strong></div><div class="topbar-actions"><span class="small-text">${dateLabel(M.NOW)}</span><button class="icon-button" data-action="search" aria-label="搜索预约和好友">${icon("search")}</button><button class="icon-button notification-button" data-action="navigate" data-id="messages" aria-label="查看消息">${icon("bell")}</button>${avatar(state.viewer)}</div></header><main class="content" id="main">${ui.view === "calendar" ? calendarPage() : ui.view === "bookings" ? bookingsPage() : ui.view === "friends" ? friendsPage() : ui.view === "messages" ? messagesPage() : settingsPage()}<footer class="page-footer"><span>DateMe · 让每一次见面，都有清楚的约定。</span><span>${storageAvailable ? "演示操作仅保存在此浏览器" : "当前浏览器不提供本地存储"} · 所有邮件均为模拟</span></footer></main></div><nav class="mobile-bottom" aria-label="移动导航">${nav
      .map(function (n) {
        return `<button data-action="navigate" data-id="${n.id}" class="${ui.view === n.id ? "active" : ""}">${icon(n.icon)}${n.label}</button>`;
      })
      .join("")}</nav>`;
    if (ui.view === "calendar" && ui.mode === "week") {
      const scroll = app.querySelector(".week-scroll");
      if (scroll) scroll.scrollTop = 56 * 7.5;
    }
  }

  function weekRangeLabel() {
    const end = M.addDays(ui.week, 6);
    let label = `${Number(ui.week.slice(8))} – `;
    if (ui.week.slice(0, 4) !== end.slice(0, 4))
      label += `${end.slice(0, 4)}年`;
    if (ui.week.slice(0, 7) !== end.slice(0, 7))
      label += `${Number(end.slice(5, 7))}月`;
    return label + `${Number(end.slice(8))}日`;
  }
  function calendarPage() {
    const self = ui.target === state.viewer;
    const person = M.person(state, ui.target);
    const confirmed = relatedBookings().filter(function (b) {
      return (
        b.status === "confirmed" && Date.parse(b.start) > Date.parse(M.NOW)
      );
    });
    const all = M.forCalendar(state, ui.target);
    const heading = self
      ? `<div><h1>早上好，${h(me().short)}<span class="greeting-sun">☀</span></h1><p>在忙碌的日常里，给自己和朋友留一点时间。</p></div>`
      : `<div class="friend-heading">${avatar(ui.target, "big")}<div><h1>${h(person.name)}的日历</h1><p>你们已是好友 · 详情按每个活动的权限展示</p></div></div>`;
    const actions = self
      ? `${button(icon("clock") + " 开放时间", "availability", "", "secondary-action")}${button(icon("plus") + " 新增活动", "new-self", "", "primary")}`
      : `${button("回到我的日程", "home", "", "secondary-action")}${button(icon("plus") + " 预约TA", "new-booking", ui.target, "primary")}`;
    return `<div class="page-heading">${heading}<div class="heading-actions">${actions}</div></div>${
      self
        ? `<section class="overview" aria-label="日程概览"><div class="overview-card"><div><div class="overview-label">接下来的一周</div><div class="overview-value">${
            confirmed.filter(function (b) {
              return (
                M.zonedParts(b.start, zone()).day <=
                M.addDays(M.zonedParts(M.NOW, zone()).day, 7)
              );
            }).length
          }<span>个约定已确认</span></div></div><div class="overview-icon">${icon("calendar")}</div></div><div class="overview-card"><div><div class="overview-label">等待我的回应</div><div class="overview-value">${pendingForMe()}<span>个请求待处理</span></div></div><div class="overview-icon lilac">${icon("inbox")}</div></div><div class="overview-card"><div><div class="overview-label">随时可以约的朋友</div><div class="overview-value">${M.friends(state, state.viewer).length}<span>位好友</span></div></div><div class="overview-icon peach">${icon("users")}</div></div></section>`
        : `<div class="context-banner">${icon("lock")}你可以查看${h(person.short)}的忙闲。公开名称以外的详情，只有获授权的人和本次预约双方可见。</div>`
    }<div class="calendar-layout"><section class="panel calendar-panel" aria-label="${self ? "我的" : h(person.name) + "的"}周日历"><div class="calendar-toolbar"><div class="row"><strong class="calendar-title">${Number(ui.week.slice(0, 4))}年${Number(ui.week.slice(5, 7))}月</strong><span class="small-text subtle">${weekRangeLabel()}</span></div><div class="row"><div class="date-controls"><button class="icon-button" data-action="week-prev" aria-label="上一周">${icon("left")}</button><button class="icon-button" data-action="week-next" aria-label="下一周">${icon("right")}</button>${button("今天", "today", "", "small")}</div><div class="segmented" aria-label="日历视图"><button data-action="calendar-mode" data-id="week" class="${ui.mode === "week" ? "active" : ""}">周视图</button><button data-action="calendar-mode" data-id="agenda" class="${ui.mode === "agenda" ? "active" : ""}">日程列表</button></div></div></div><div class="legend"><span><i></i>自建活动</span><span><i class="lilac"></i>已确认预约</span><span><i class="grey"></i>仅显示忙碌</span><span style="margin-left:auto">${icon("globe")} ${h(zoneLabel())}时区</span></div>${ui.mode === "week" ? weekGrid(all) : agendaView(all)}<div class="calendar-footer">${icon("info")} ${self ? "点击空白时间添加活动；待确认请求不占用日程。" : "点击开放的空白时间发起预约；忙碌时段不能预约。"}</div></section><aside class="rail">${miniCalendar()}${pendingRail()}${nextRail()}<div class="rail-quote"><strong>有空，一起见个面。<br>让约定慢慢发生。</strong><p>留白也是日程的一部分。</p></div></aside></div>`;
  }
  function weekGrid(activities) {
    const days = Array.from({ length: 7 }, function (_, n) {
      return M.addDays(ui.week, n);
    });
    const today = M.zonedParts(M.NOW, zone()).day;
    const labels = ["一", "二", "三", "四", "五", "六", "日"];
    let html = `<div class="week-scroll"><div class="calendar-grid"><div class="corner">GMT${new Intl.DateTimeFormat(
      "en",
      { timeZone: zone(), timeZoneName: "shortOffset" },
    )
      .formatToParts(new Date(M.NOW))
      .find(function (p) {
        return p.type === "timeZoneName";
      })
      .value.replace("GMT", "")}</div>`;
    html += days
      .map(function (day, index) {
        return `<div class="day-header ${day === today ? "today" : ""} ${index > 4 ? "weekend" : ""}">周${labels[index]}<strong>${Number(day.slice(8))}</strong></div>`;
      })
      .join("");
    html += `<div class="time-gutter">${Array.from(
      { length: 24 },
      function (_, hour) {
        return `<span class="hour-label" style="top:${hour * 56}px">${String(hour).padStart(2, "0")}:00</span>`;
      },
    ).join("")}</div>`;
    for (const day of days) {
      html += `<div class="day-column ${day === today ? "today" : ""}">`;
      for (let hour = 0; hour < 24; hour++) {
        let at;
        try {
          at = M.zonedISO(day, `${String(hour).padStart(2, "0")}:00`, zone());
        } catch (error) {
          html +=
            '<div class="slot closed" title="夏令时不存在或有歧义的当地小时，此原型不提供预约入口"></div>';
          continue;
        }
        const range = {
          start: at,
          end: new Date(Date.parse(at) + 3600000).toISOString(),
        };
        const enabled =
          Date.parse(at) > Date.parse(M.NOW) &&
          (ui.target === state.viewer || M.isOpen(state, ui.target, range));
        html += `<button class="slot ${enabled ? "" : "closed"}" ${enabled ? "" : "disabled"} data-action="slot" data-day="${day}" data-time="${String(hour).padStart(2, "0")}:00" aria-label="${day} ${hour}:00 ${ui.target === state.viewer ? "添加活动" : "发起预约"}"></button>`;
      }
      for (const activity of activities) {
        const start = M.zonedParts(activity.start, zone());
        const end = M.zonedParts(activity.end, zone());
        if (
          start.day > day ||
          end.day < day ||
          (end.day === day && end.hour === 0)
        )
          continue;
        const top = start.day === day ? start.hour : 0;
        const bottom = end.day === day ? end.hour : 24;
        const item = M.projectActivity(activity, state.viewer);
        const theme = !item.readable
          ? "private"
          : activity.bookingId
            ? "lilac"
            : "";
        html += `<button class="calendar-event ${theme}" style="top:${top * 56 + 2}px;height:${Math.max(28, (bottom - top) * 56 - 5)}px" data-action="activity" data-id="${activity.id}" aria-label="${h(item.title)} ${h(rangeLabel(item))}"><strong>${!item.readable ? icon("lock") : ""}${h(item.title)}</strong><span class="event-time">${h(rangeLabel(item))}</span>${bottom - top >= 1.5 ? `<span class="event-meta">${item.readable ? (activity.bookingId ? icon("users") + " 已确认" : icon("calendar") + " 自建活动") : "详情未向我开放"}</span>` : ""}</button>`;
      }
      if (day === today)
        html += `<div class="now-line" style="top:${M.zonedParts(M.NOW, zone()).hour * 56}px"></div>`;
      html += "</div>";
    }
    return html + "</div></div>";
  }
  function agendaView(activities) {
    const weekDays = Array.from({ length: 7 }, function (_, n) {
      return M.addDays(ui.week, n);
    });
    const today = M.zonedParts(M.NOW, zone()).day;
    const currentWeek = weekDays.includes(today);
    const groups =
      currentWeek && !ui.showPast
        ? weekDays.filter(function (day) {
            return day >= today;
          })
        : weekDays;
    return `<div class="agenda">${currentWeek ? `<div class="row between" style="padding:8px 0 0"><span class="tiny subtle">${ui.showPast ? "本周全部日程" : "从今天开始的日程"}</span><button class="text-button tiny" data-action="toggle-past">${ui.showPast ? "收起已过日期" : "显示本周已过日期"}</button></div>` : ""}${groups
      .map(function (day) {
        const items = activities
          .filter(function (a) {
            const start = M.zonedParts(a.start, zone());
            const end = M.zonedParts(a.end, zone());
            return (
              start.day <= day &&
              end.day >= day &&
              !(end.day === day && end.hour === 0)
            );
          })
          .sort(function (a, b) {
            return a.start.localeCompare(b.start);
          });
        return `<div class="agenda-date">${dateLabel(M.zonedISO(day, "12:00", zone()))}${day === M.zonedParts(M.NOW, zone()).day ? '<span class="pill green">今天</span>' : ""}</div>${
          items.length
            ? items
                .map(function (a) {
                  const item = M.projectActivity(a, state.viewer);
                  return `<button class="agenda-item ${!item.readable ? "private" : a.bookingId ? "lilac" : ""}" data-action="activity" data-id="${a.id}"><span class="time-range">${h(rangeLabel(item))}</span><i class="event-mark"></i><div><h3>${h(item.title)}</h3><p>${item.readable ? (a.bookingId ? "与" + h(short(a.owner === state.viewer ? a.requester : a.owner)) + "的约定" : "自建活动") : "仅忙闲可见 · 详情未获授权"}</p></div><span class="pill ${a.bookingId && item.readable ? "purple" : ""}">${item.readable ? (a.bookingId ? "已确认" : "自建") : icon("lock") + "忙碌"}</span></button>`;
                })
                .join("")
            : `<div class="row between small-text subtle" style="padding:6px 0 10px"><span>这一天，留白也很好。</span>${button(icon("plus"), "slot", "", "small", `data-day="${day}" data-time="10:30" aria-label="${day}选择时间"`)}</div>`
        }`;
      })
      .join("")}</div>`;
  }
  function miniCalendar() {
    const year = Number(ui.week.slice(0, 4)),
      month = Number(ui.week.slice(5, 7));
    const first = new Date(Date.UTC(year, month - 1, 1));
    const offset = (first.getUTCDay() + 6) % 7;
    const count = new Date(Date.UTC(year, month, 0)).getUTCDate();
    const today = M.zonedParts(M.NOW, zone()).day;
    return `<div class="panel mini-calendar"><div class="mini-calendar-title">${year}年 ${month}月<span class="subtle">${icon("calendar")}</span></div><div class="mini-grid">${[
      "一",
      "二",
      "三",
      "四",
      "五",
      "六",
      "日",
    ]
      .map(function (d) {
        return `<span class="weekday">${d}</span>`;
      })
      .join("")}${Array.from({ length: offset }, function () {
      return "<span></span>";
    }).join("")}${Array.from({ length: count }, function (_, n) {
      const day = `${year}-${String(month).padStart(2, "0")}-${String(n + 1).padStart(2, "0")}`;
      return `<button class="day ${day === today ? "selected" : day >= ui.week && day <= M.addDays(ui.week, 6) ? "week" : ""}" data-action="choose-day" data-id="${day}" aria-label="查看${day}这一周">${n + 1}</button>`;
    }).join("")}</div></div>`;
  }
  function pendingRail() {
    const bookings = state.bookings
      .filter(function (b) {
        return b.owner === state.viewer && b.status === "pending";
      })
      .slice(0, 2);
    const proposal = state.proposals.find(function (p) {
      return p.to === state.viewer && p.status === "pending";
    });
    return `<section class="panel"><div class="rail-title"><h2>等你回应 <span class="pill amber">${pendingForMe()}</span></h2><button class="icon-button" data-action="navigate" data-id="bookings" aria-label="查看全部待处理">${icon("right")}</button></div><div class="rail-items">${bookings
      .map(function (b) {
        return `<div class="rail-item"><div class="row">${avatar(b.requester, "small")}<h3>${h(short(b.requester))}想约你</h3></div><p>${h(b.title)}</p><p>${h(dateLabel(b.start))} · ${h(rangeLabel(b))}</p><div class="rail-actions">${button("接受预约", "accept-booking", b.id, "small lime")}${button("查看", "booking", b.id, "small")}</div></div>`;
      })
      .join(
        "",
      )}${proposal ? `<div class="rail-item"><div class="row"><span class="pill purple">${proposal.kind === "change" ? "改期申请" : "取消申请"}</span></div><h3 style="margin-top:9px">${h(short(proposal.from))}想和你商量</h3><p>原约定在你同意前保持不变。</p><button class="text-button small-text" data-action="proposal" data-id="${proposal.id}">查看申请 ${icon("right")}</button></div>` : ""}${!bookings.length && !proposal ? '<p class="small-text subtle" style="padding:18px 0">暂时没有要回应的请求。</p>' : ""}</div></section>`;
  }
  function nextRail() {
    const bookings = relatedBookings()
      .filter(function (b) {
        return (
          b.status === "confirmed" && Date.parse(b.start) > Date.parse(M.NOW)
        );
      })
      .sort(function (a, b) {
        return a.start.localeCompare(b.start);
      })
      .slice(0, 2);
    return `<section class="panel"><div class="rail-title"><h2>接下来的见面</h2>${icon("calendar")}</div><div class="rail-items">${
      bookings
        .map(function (b) {
          const other = b.owner === state.viewer ? b.requester : b.owner;
          return `<div class="rail-item"><p>${h(dateLabel(b.start))} <span style="float:right">${h(timeLabel(b.start))}</span></p><h3>${h(b.title)}</h3><div class="row between"><span class="row small-text subtle">${avatar(other, "small")}${h(short(other))}</span><button class="icon-button" data-action="booking" data-id="${b.id}" aria-label="查看${h(b.title)}">${icon("right")}</button></div></div>`;
        })
        .join("") ||
      '<p class="small-text subtle" style="padding:15px 0">下一次见面，慢慢安排。</p>'
    }</div></section>`;
  }

  function bookingsPage() {
    const tabs = [
      { id: "inbox", label: "待我处理", count: pendingForMe() },
      { id: "sent", label: "我发出的" },
      { id: "received", label: "我收到的" },
      { id: "all", label: "全部预约" },
    ];
    let bookings = relatedBookings();
    if (ui.bookingTab === "inbox")
      bookings = bookings.filter(function (b) {
        return (
          (b.owner === state.viewer && b.status === "pending") ||
          state.proposals.some(function (p) {
            return (
              p.booking === b.id &&
              p.to === state.viewer &&
              p.status === "pending"
            );
          })
        );
      });
    else if (ui.bookingTab === "sent")
      bookings = bookings.filter(function (b) {
        return b.requester === state.viewer;
      });
    else if (ui.bookingTab === "received")
      bookings = bookings.filter(function (b) {
        return b.owner === state.viewer;
      });
    if (ui.bookingFilter !== "all")
      bookings = bookings.filter(function (b) {
        return b.status === ui.bookingFilter;
      });
    return `<div class="page-heading"><div><h1>每一个邀约，都值得回应。</h1><p>发出邀请，也保留彼此的决定权。</p></div>${button(icon("plus") + " 发起预约", "new-booking", "", "primary")}</div><div class="tabs">${tabs
      .map(function (t) {
        return `<button class="tab ${ui.bookingTab === t.id ? "active" : ""}" data-action="booking-tab" data-id="${t.id}">${t.label}${t.count ? `<span>${t.count}</span>` : ""}</button>`;
      })
      .join(
        "",
      )}</div><div class="filter-row"><span class="small-text subtle">${bookings.length} 个相关预约 · ${h(zoneLabel())}时区</span><label class="row small-text subtle">状态 <select id="booking-filter" aria-label="按预约状态筛选"><option value="all">全部状态</option>${Object.entries(
      statuses,
    )
      .filter(function (pair) {
        return pair[0] !== "approved";
      })
      .map(function (pair) {
        return `<option value="${pair[0]}" ${ui.bookingFilter === pair[0] ? "selected" : ""}>${pair[1][0]}</option>`;
      })
      .join(
        "",
      )}</select></label></div><div class="booking-list">${bookings.map(bookingCard).join("") || `<div class="panel">${empty("这里暂时没有邀约", "换个筛选条件，或向朋友发出第一个邀请。", "inbox")}</div>`}</div>`;
  }
  function bookingCard(b) {
    const other = b.owner === state.viewer ? b.requester : b.owner;
    const local = M.zonedParts(b.start, zone());
    const proposal = proposalsFor(b)[0];
    let actions = button("查看详情", "booking", b.id, "small");
    if (b.status === "pending" && b.owner === state.viewer)
      actions =
        button("拒绝", "reject-booking", b.id, "small") +
        button("接受预约", "accept-booking", b.id, "small lime");
    if (proposal && proposal.to === state.viewer)
      actions = button("查看申请", "proposal", proposal.id, "small lime");
    return `<article class="booking-card" data-booking="${b.id}" data-action="booking" data-id="${b.id}" tabindex="0" role="button" aria-label="查看${h(b.title)}"><div class="date-tile"><small>${Number(local.day.slice(5, 7))}月</small><strong>${Number(local.day.slice(8))}</strong></div><div class="booking-info"><h2 class="booking-title">${h(b.title)}${badge(b.status)}${b.revision ? `<span class="pill">v${b.revision}</span>` : ""}</h2><div class="booking-meta"><span class="row">${avatar(other, "small")}${h(name(other))} · ${b.owner === state.viewer ? "TA约我" : "我约TA"}</span><span class="row">${icon("clock")}${h(rangeLabel(b))}</span><span class="row">${icon("location")}${h(b.place || "地点待商量")}</span></div>${proposal ? `<div class="notice ${proposal.kind === "cancel" ? "amber" : ""}">${proposal.kind === "change" ? "修改" : "取消"}申请${proposal.to === state.viewer ? "等待你决定" : "已发出，等待对方"} · 原预约与时间占用保持不变</div>` : b.status === "pending" ? '<div class="notice amber">等待确认期间不占用时间，其他请求可以重叠。</div>' : b.reason ? `<div class="notice">${h(b.reason)}</div>` : ""}</div><div class="card-actions">${actions}</div></article>`;
  }
  function friendsPage() {
    const friends = M.friends(state, state.viewer);
    const invites = state.invites.filter(function (i) {
      return i.to === state.viewer || i.from === state.viewer;
    });
    const count = invites.filter(function (i) {
      return i.to === state.viewer && i.status === "pending";
    }).length;
    return `<div class="page-heading"><div><h1>见面，从成为好友开始。</h1><p>对方确认邀请后，就能互相查看忙闲、发起预约。</p></div>${button(icon("plus") + " 邀请好友", "invite", "", "primary")}</div><div class="tabs"><button class="tab ${ui.friendTab === "friends" ? "active" : ""}" data-action="friend-tab" data-id="friends">我的好友 <span>${friends.length}</span></button><button class="tab ${ui.friendTab === "invites" ? "active" : ""}" data-action="friend-tab" data-id="invites">好友邀请${count ? `<span>${count}</span>` : ""}</button></div>${
      ui.friendTab === "friends"
        ? `<div class="friend-grid">${
            friends
              .map(function (p) {
                return `<article class="friend-card"><div class="row between">${avatar(p.id, "big")}<span class="pill green">${icon("check")}互为好友</span></div><h3>${h(p.name)}</h3><p>${h(p.email)}</p><div class="card-divider"></div><div class="row between small-text subtle"><span>${icon("globe")} ${h(p.region)}</span><span>双向可预约</span></div><div style="margin-top:17px">${button("查看日历 " + icon("arrow"), "friend-calendar", p.id)}</div></article>`;
              })
              .join("") ||
            `<div class="panel">${empty("把朋友请进你的日常", "发出邀请，等待对方确认。", "users")}</div>`
          }</div>`
        : `<div class="invite-list">${
            invites
              .map(function (i) {
                const incoming = i.to === state.viewer,
                  other = incoming ? i.from : i.to;
                return `<article class="invite-row">${avatar(other)}<div><h3>${h(name(other))} ${incoming ? "想加你为好友" : "收到你的好友邀请"}</h3><p>${i.status === "pending" ? "确认后双方才建立日历访问和预约关系" : i.status === "accepted" ? "邀请已接受，双方互为好友" : "这次邀请未被接受"}</p></div><div class="actions">${i.status === "pending" && incoming ? button("暂不接受", "reject-invite", i.id, "small") + button("接受好友", "accept-invite", i.id, "small lime") : `<span class="pill ${i.status === "accepted" ? "green" : "amber"}">${i.status === "pending" ? "等待对方确认" : i.status === "accepted" ? "已成为好友" : "未接受"}</span>`}</div></article>`;
              })
              .join("") ||
            `<div class="panel">${empty("暂时没有好友邀请", "想起谁了，就给TA发个邀请吧。", "mail")}</div>`
          }</div>`
    }`;
  }
  function messagesPage() {
    const messages = state.notifications.filter(function (n) {
      return n.to === state.viewer;
    });
    return `<div class="page-heading"><div><h1>把每一个回应，放在这里。</h1><p>预约变化同步到站内消息与邮件 · 这里展示的是模拟投递</p></div>${button(icon("check") + " 全部标为已读", "read-all")}</div><div class="panel">${
      messages
        .map(function (n) {
          return `<article class="message-card ${n.read ? "" : "unread"}"><span class="message-icon">${icon(n.email === "failed" ? "mail" : "bell")}</span><div class="message-body"><h3>${!n.read ? '<i class="dot" style="color:#a4bd7f;margin-right:6px"></i>' : ""}${h(n.title)}</h3><p>${h(n.body)}</p><div class="channel-status"><span>${icon("check")}站内已送达</span><span class="${n.email === "failed" ? "failed" : ""}">${icon("mail")}邮件${n.email === "failed" ? "发送失败" : "已发送"}（模拟）</span>${n.email === "failed" ? `<button class="text-button tiny" data-action="retry-mail" data-id="${n.id}">模拟重试</button>` : ""}${n.booking ? `<button class="text-button tiny" data-action="message-booking" data-id="${n.id}">查看相关预约</button>` : ""}</div></div><time>${h(n.at)}</time></article>`;
        })
        .join("") ||
      empty("消息还在路上", "有新的预约动态时，会出现在这里。", "bell")
    }</div>`;
  }
  function settingsPage() {
    const prefs = state.preferences[state.viewer] || { visibility: "private" };
    const general = `<h2>让日程适应你的生活</h2><p>在自己的时区里看见同一个约定。</p><form id="settings-form" data-form="settings"><div class="field"><label for="timezone">所在地区与时区</label><select name="timezone" id="timezone">${M.ZONES.map(
      function (z) {
        return `<option value="${z.id}" ${zone() === z.id ? "selected" : ""}>${h(z.label)} · ${h(z.id)}</option>`;
      },
    ).join(
      "",
    )}</select><small>切换展示时区不会改变已保存约定的真实时间。</small></div><div class="field"><label>界面语言</label><input value="简体中文" disabled></div><div class="divider"></div><h2 style="font-size:14px">新活动的默认可见性</h2><p class="form-hint">交互草案：只影响此原型之后新建的活动，不修改已有活动。正式默认值与继承规则仍待确认。</p><label class="radio-row"><input type="radio" name="visibility" value="private" ${prefs.visibility !== "public-name" ? "checked" : ""}>仅自己看详情，好友只看忙闲</label><label class="radio-row"><input type="radio" name="visibility" value="public-name" ${prefs.visibility === "public-name" ? "checked" : ""}>向好友公开名称，详情另行授权</label><div data-form-error></div><div style="margin-top:25px"><button class="button primary" type="submit">保存偏好</button></div></form>`;
    const notifications = `<h2>重要的约定，两边都知道</h2><p>提交、接受、拒绝、撤回、取消和过期，双方都收到站内与邮件消息。</p>${[
      "站内消息",
      "预约邮件通知",
    ]
      .map(function (label) {
        return `<div class="setting-line">${icon(label === "站内消息" ? "bell" : "mail")}<div><strong>${label}</strong><p>按已确认规则向预约双方同步。</p></div><span class="pill green">保持开启</span></div>`;
      })
      .join(
        "",
      )}<div class="notice amber">此原型没有连接邮件服务，不会发送真实邮件。免费邮件服务与部署方案尚未选定。</div>`;
    const account = `<h2>同一个你，两种登录方式</h2><p>${h(me().name)} · ${h(me().email)}</p><div class="setting-line">${icon("lock")}<div><strong>邮箱与密码 / 邮箱验证码</strong><p>登录页面支持两种方式切换，使用同一演示账号。</p></div></div>${button("查看登录与注册原型", "auth", "", "primary")}<div class="notice amber">账号删除、数据保留与备份规则仍待确认；原型不提供删除真实账号操作。</div>`;
    return `<div class="page-heading"><div><h1>你的日程，按你的方式。</h1><p>时区、可见性和消息，各自有清楚的边界。</p></div></div><div class="settings-layout"><nav class="settings-nav" aria-label="设置分类">${[
      { id: "general", label: "日程与可见性" },
      { id: "notifications", label: "通知方式" },
      { id: "account", label: "账号与登录" },
    ]
      .map(function (t) {
        return `<button class="${ui.settingsTab === t.id ? "active" : ""}" data-action="settings-tab" data-id="${t.id}">${t.label}</button>`;
      })
      .join(
        "",
      )}</nav><section class="panel settings-section">${ui.settingsTab === "general" ? general : ui.settingsTab === "notifications" ? notifications : account}</section></div>`;
  }
  function authPage() {
    return `<main class="auth-page"><section class="auth-story"><a href="#calendar" class="brand" data-action="home"><span class="brand-symbol" aria-hidden="true">✳</span>DateMe.</a><div><div class="eyebrow">给见面留一点时间</div><h1>把时间留给，<br>想见的人。</h1><p>不用反复问“你什么时候有空”。<br>把日程里的一点留白，变成和朋友的约定。</p></div><p>你的日程，由你决定如何分享。</p></section><section class="auth-form-wrap"><div class="auth-form"><h2>${ui.signup ? "你好，未来的朋友。" : "好久不见，欢迎回来。"}</h2><p>${ui.signup ? "先注册，再邀请想见的人。" : "登入同一个账号，继续安排生活。"}</p>${!ui.signup ? `<div class="segmented"><button data-action="auth-mode" data-id="password" class="${ui.authMode === "password" ? "active" : ""}">邮箱密码登录</button><button data-action="auth-mode" data-id="code" class="${ui.authMode === "code" ? "active" : ""}">邮箱验证码登录</button></div>` : ""}<form data-form="auth">${ui.signup ? '<div class="field"><label for="auth-name">怎么称呼你</label><input id="auth-name" name="name" placeholder="输入一个虚拟昵称" required></div>' : ""}<div class="field"><label for="auth-email">邮箱</label><input type="email" id="auth-email" name="email" value="${ui.signup ? "" : h(me().email)}" pattern="[^@]+@example[.]test" placeholder="name@example.test" required><small>请仅使用 example.test 虚构邮箱，勿输入个人真实资料。</small></div>${ui.authMode === "password" || ui.signup ? '<div class="field"><label for="auth-password">演示密码</label><input type="password" id="auth-password" name="password" placeholder="任意非空演示密码，不会保存" autocomplete="off" required></div>' : '<div class="field"><label for="auth-code">验证码</label><div class="code-row"><input id="auth-code" name="code" placeholder="演示验证码：246810" required><button type="button" class="button" data-action="send-code">获取验证码</button></div></div>'}<div data-form-error></div><button class="button primary" type="submit">${ui.signup ? "注册并进入原型" : "进入我的日程"} ${icon("arrow")}</button></form><p class="form-hint">这是交互演示，没有真实登录验证，也不会发送邮件或保存密码。</p><div class="row between small-text"><span class="subtle">${ui.signup ? "已经有账号了？" : "还没有账号？"}<button class="text-button" data-action="signup-toggle">${ui.signup ? "去登录" : "注册账号"}</button></span><button class="text-button" data-action="home">直接体验</button></div></div></section></main>`;
  }

  function permissionFields(activity) {
    const mandatory = activity.requester;
    return `<div class="field-label" style="margin-bottom:9px">谁可以查看活动详情</div><div class="lock-note">${icon("lock")}你始终可见${mandatory ? "，本次预约人也始终可见，不能取消其权限。" : "。其他好友默认只看忙闲。"}</div><div class="check-grid" style="margin-top:12px">${
      M.friends(state, state.viewer)
        .map(function (p) {
          const required = p.id === mandatory;
          return `<label><input type="checkbox" name="detailUsers" value="${p.id}" ${required || (activity.detailUsers || []).includes(p.id) ? "checked" : ""} ${required ? "disabled" : ""}>${avatar(p.id, "small")}<span>${h(p.name)}${required ? '<small class="subtle"> · 预约人，必需</small>' : ""}</span></label>`;
        })
        .join("") ||
      '<span class="small-text subtle">还没有可以指定的好友。</span>'
    }</div><div class="divider"></div><label class="checkbox-row"><input type="checkbox" name="publishName" ${activity.publishName ? "checked" : ""}>向所有好友公开活动名称</label><div class="field"><label for="public-name">公开名称</label><input id="public-name" name="publicName" value="${h(activity.publicName || "")}" placeholder="如：看展、读书、去山里走走"><small>只公开名称；地点、备注等详情仍单独授权，不需要预约人同意。</small></div>`;
  }
  function openActivity(id) {
    const activity = lookupActivity(id);
    if (!activity) {
      toast("活动已发生变化，请刷新日历。");
      return;
    }
    const item = M.projectActivity(activity, state.viewer);
    if (!item.readable) {
      showDialog(
        item.title,
        "你可以看到忙闲，这条活动的详情没有向你开放。",
        `<div class="detail-cover"><span class="pill">${icon("lock")} ${item.publishName ? "仅公开名称" : "详情受保护"}</span><h3>${h(item.title)}</h3><p>${h(fullRange(item))}</p></div><div class="detail-line"><span>展示时区</span><span>${h(
          M.ZONES.find(function (z) {
            return z.id === zone();
          }).label,
        )} · ${h(zone())}</span></div><div class="lock-note">${icon("lock")}这段时间已被占用，不能再次预约。活动地点、备注和参与者信息不会展示给未获授权的人。</div><p class="form-hint" style="margin-top:22px">原型提示：在顶部切换为“顾川”，再查看知夏的同一条受限活动，可以比较获授权的视角。</p>`,
        button("换一个时间", "new-booking", ui.target, "primary"),
        true,
      );
      return;
    }
    if (
      activity.bookingId &&
      [activity.owner, activity.requester].includes(state.viewer)
    ) {
      openBooking(activity.bookingId);
      return;
    }
    showDialog(
      activity.title,
      activity.bookingId ? "已确认的预约活动" : "自己添加的活动 · 没有预约人",
      `<div class="detail-cover"><span class="pill ${activity.bookingId ? "purple" : "green"}">${activity.bookingId ? "预约活动" : "自建活动"}</span><h3>${h(activity.title)}</h3><p>${h(fullRange(activity))}</p></div><div class="detail-line"><span>日程主人</span><span class="row">${avatar(activity.owner, "small")}${h(name(activity.owner))}</span></div><div class="detail-line"><span>地点</span><span>${h(activity.place || "还没有填写")}</span></div><div class="detail-line"><span>备注</span><span>${h(activity.notes || "留白，也很好。")}</span></div><div class="detail-line"><span>详情权限</span><span>${activity.owner === state.viewer ? "你是日程主人，始终可见" : "主人已将这条活动的详情授权给你"}</span></div>${activity.owner === state.viewer ? '<div class="notice">自建活动没有另一位预约人。删除与取消规则尚待确认，这版原型先展示创建和权限设置。</div>' : `<div class="lock-note">${icon("lock")}这是对单个活动的授权，不代表你能查看${h(short(activity.owner))}的其他私人活动。</div>`}`,
      activity.owner === state.viewer
        ? button(
            icon("lock") + " 设置可见性",
            "visibility",
            activity.id,
            "primary",
          )
        : button("知道了", "close", "", "primary"),
      true,
    );
  }
  function openBooking(id) {
    const b = state.bookings.find(function (x) {
      return x.id === id;
    });
    if (!b || ![b.owner, b.requester].includes(state.viewer)) {
      toast("只能查看自己参与的预约详情。");
      return;
    }
    const pending = proposalsFor(b);
    const future = Date.parse(b.start) > Date.parse(M.NOW);
    let actions = "";
    if (b.status === "pending")
      actions =
        b.owner === state.viewer
          ? button("拒绝", "reject-booking", b.id) +
            button("接受预约", "accept-booking", b.id, "primary")
          : button("撤回请求", "withdraw", b.id);
    if (b.status === "confirmed") {
      if (b.owner === state.viewer)
        actions += button(
          icon("lock") + " 可见性",
          "visibility",
          `activity-${b.id}`,
        );
      if (pending.length)
        actions += button(
          "查看待处理申请",
          "proposal",
          pending[0].id,
          "primary",
        );
      else
        actions +=
          button(
            "申请改期",
            "new-proposal",
            b.id,
            "",
            future ? "" : "disabled",
          ) +
          button(
            "申请取消",
            "new-cancel",
            b.id,
            "danger",
            future ? "" : "disabled",
          );
    }
    const versions = b.versions.slice().reverse();
    showDialog(
      b.title,
      `和${name(b.owner === state.viewer ? b.requester : b.owner)}的约定`,
      `<div class="detail-cover lilac"><div class="row">${badge(b.status)}${b.revision ? `<span class="pill">正式版本 v${b.revision}</span>` : ""}</div><h3>${h(b.title)}</h3><p>${h(fullRange(b))}</p></div><div class="detail-line"><span>预约双方</span><div><div class="row">${avatar(b.owner, "small")}${h(name(b.owner))}<span class="pill">主人</span></div><div class="row" style="margin-top:9px">${avatar(b.requester, "small")}${h(name(b.requester))}<span class="pill">预约人</span></div></div></div><div class="detail-line"><span>展示时区</span><span>${h(zone())}</span></div><div class="detail-line"><span>地点</span><span>${h(b.place || "地点待商量")}</span></div><div class="detail-line"><span>备注</span><span>${h(b.notes || "暂无备注")}</span></div><div class="lock-note">${icon("lock")}预约双方始终能看本次预约详情，主人不能撤销预约人的这项权限。</div>${pending
        .map(function (p) {
          return `<div class="notice ${p.kind === "cancel" ? "amber" : ""}"><strong>${h(short(p.from))}提出了${p.kind === "change" ? "改期" : "取消"}申请</strong><p style="margin:6px 0">${h(p.reason || "想和你商量一下。")}</p>${p.kind === "change" ? `<div class="proposal-compare"><div><small>当前正式版本</small><strong>${h(rangeLabel(b))}</strong></div>${icon("arrow")}<div><small>申请的新时间</small><strong>${h(rangeLabel(p))}</strong></div></div>` : ""}<p style="margin-bottom:0">申请已保存；同意前，原预约与占用保持不变。</p></div>`;
        })
        .join(
          "",
        )}${!future && b.status === "confirmed" ? '<div class="notice amber">活动已开始或已过去，不能取消。本原型也不演示历史活动改期。</div>' : ""}${b.reason ? `<div class="notice">${h(b.reason)}</div>` : ""}<h3 class="detail-section-title">${icon("history")} 正式版本链 <span class="subtle tiny">${versions.length}个版本</span></h3>${
        versions.length
          ? `<div class="version-chain">${versions
              .map(function (v) {
                return `<div class="version ${v.number === b.revision ? "current" : ""}"><div class="row between"><strong>v${v.number} ${v.number === b.revision ? "当前生效" : "历史版本"}</strong>${v.number === b.revision ? '<span class="pill green">已批准</span>' : ""}</div><p>${h(fullRange(v))}</p><p>${h(short(v.by))}确认 · 历史版本保留，可向前追溯</p></div>`;
              })
              .join("")}</div>`
          : '<p class="small-text subtle">请求尚未确认，还没有正式活动版本。</p>'
      }<p class="form-hint">正式版本只在批准后新增。这里的记录和通知均为本机演示数据。</p>`,
      actions || button("关闭", "close"),
      true,
    );
  }
  function openProposal(id) {
    const p = state.proposals.find(function (x) {
      return x.id === id;
    });
    if (!p || ![p.from, p.to].includes(state.viewer)) {
      toast("只能查看自己参与的申请。");
      return;
    }
    const b = state.bookings.find(function (x) {
      return x.id === p.booking;
    });
    const recipient = p.to === state.viewer && p.status === "pending";
    showDialog(
      p.kind === "change" ? "想和你换个时间见面" : "这次见面，想和你商量取消",
      `${name(p.from)} · ${b.title}`,
      `<div class="row between">${avatar(p.from, "big")}${badge(p.status === "pending" ? "pending" : p.status)}</div><div class="detail-line"><span>申请原因</span><span>${h(p.reason || "没有补充说明")}</span></div><div class="detail-line"><span>原正式版本</span><span>v${p.base} · ${h(fullRange(b))}</span></div>${p.kind === "change" ? `<div class="proposal-compare"><div><small>当前生效</small><strong>${h(rangeLabel(b))}</strong></div>${icon("arrow")}<div><small>申请改为</small><strong>${h(rangeLabel(p))}</strong><p class="no-margin">${h(dateLabel(p.start))}</p></div></div>` : '<div class="notice amber">只是提交申请不会取消预约，也不会释放双方的时间。</div>'}<div class="lock-note" style="margin-top:20px">${icon("history")}${p.kind === "change" ? "同意后重新检查双方时间，再生成下一正式版本；旧版本保留。" : "同意后才真正取消并释放占用；活动开始后不能再取消。"}</div><div data-form-error></div><p class="form-hint">${recipient ? "由你决定是否同意，原约定不会被对方单方面覆盖。" : p.status === "pending" ? `等待${h(name(p.to))}回应。可通过顶部“演示身份”切换为对方体验审批。` : "本次申请已经处理完成。"}</p>`,
      recipient
        ? button("不同意", "reject-proposal", p.id) +
            button(
              p.kind === "change" ? "同意改期" : "同意取消",
              "approve-proposal",
              p.id,
              "primary",
            )
        : button("返回预约详情", "booking", b.id),
      true,
    );
  }
  function rangeFields(day, time, duration) {
    return `<div class="field"><label for="range-day">日期</label><input type="date" id="range-day" name="day" value="${day}" required></div><div class="field-row"><div class="field"><label for="range-start">开始时间</label><input type="time" id="range-start" name="time" value="${time}" step="60" required></div><div class="field"><label for="range-duration">时长（小时）</label><input type="number" id="range-duration" name="duration" min="1" step="1" value="${duration}" required></div></div><div class="notice green no-margin" id="end-preview">${icon("clock")}结束时间将自动计算 · ${h(zoneLabel())}时区</div><p class="form-hint">可以09:30等非整点开始，时长为整小时；没有时长和未来天数上限。请按已开放的时段预约。</p>`;
  }
  function openBookingForm(owner, day, time) {
    const friends = M.friends(state, state.viewer);
    if (!friends.length) {
      toast("先邀请一位朋友，双方确认后就可以预约了。");
      navigate("friends");
      return;
    }
    const selected =
      owner &&
      friends.some(function (p) {
        return p.id === owner;
      })
        ? owner
        : friends[0].id;
    showDialog(
      "想见面，就发一个邀请。",
      "提交只是开始，对方确认后才算约好。",
      `<form id="booking-form" data-form="booking"><div class="field"><label for="booking-owner">想约哪位朋友</label><select id="booking-owner" name="owner">${friends
        .map(function (p) {
          return `<option value="${p.id}" ${p.id === selected ? "selected" : ""}>${h(p.name)}</option>`;
        })
        .join(
          "",
        )}</select></div><div class="field"><label for="booking-title">一起做点什么</label><input id="booking-title" name="title" placeholder="吃顿饭、逛个展，或者只是见见面" required></div>${rangeFields(day || M.zonedParts(M.NOW, zone()).day, time || "10:30", 1)}<div class="field"><label for="booking-place">地点 <span class="subtle">· 可选</span></label><input id="booking-place" name="place" placeholder="也可以之后再商量"></div><div class="field"><label for="booking-notes">想和TA说的话 <span class="subtle">· 可选</span></label><textarea id="booking-notes" name="notes" placeholder="留一句让人期待的话。"></textarea></div><div class="lock-note">${icon("info")}待确认请求可以重叠，不会提前占用双方时间。</div><div data-form-error></div></form>`,
      button("再想想", "close") +
        '<button type="submit" form="booking-form" class="button primary">发送预约请求</button>',
    );
    updateRangePreview(dialog.querySelector("form"));
  }
  function openSelfForm(day, time) {
    const prefs = state.preferences[state.viewer] || {};
    showDialog(
      "给自己留一点时间",
      "自建活动没有预约人；你决定每条活动如何分享。",
      `<form id="self-form" data-form="self"><div class="field"><label for="self-title">活动名称</label><input id="self-title" name="title" placeholder="想做一点什么？" required></div>${rangeFields(day || "2026-11-27", time || "10:30", 1)}<div class="field"><label for="self-place">地点 · 可选</label><input id="self-place" name="place" placeholder="一个让你自在的地方"></div><div class="field"><label for="self-notes">私人备注 · 可选</label><textarea id="self-notes" name="notes" placeholder="只向获授权的人展示。"></textarea></div>${permissionFields({ detailUsers: [], publishName: prefs.visibility === "public-name", publicName: "" })}<div data-form-error></div></form>`,
      button("取消", "close") +
        '<button type="submit" form="self-form" class="button primary">保存自建活动</button>',
    );
    updateRangePreview(dialog.querySelector("form"));
  }
  function openVisibility(id) {
    const a = lookupActivity(id);
    if (!a || a.owner !== state.viewer) {
      toast("只有日程主人可以设置活动可见性。");
      return;
    }
    showDialog(
      "这条活动，让谁看见？",
      a.title,
      `<form id="visibility-form" data-form="visibility" data-id="${h(id)}">${permissionFields(a)}<div data-form-error></div></form>`,
      button("返回", "activity", id) +
        '<button type="submit" form="visibility-form" class="button primary">保存可见性</button>',
    );
  }
  function openProposalForm(id, kind) {
    const b = state.bookings.find(function (x) {
      return x.id === id;
    });
    if (!b || ![b.owner, b.requester].includes(state.viewer)) return;
    if (proposalsFor(b).length) {
      openProposal(proposalsFor(b)[0].id);
      return;
    }
    const local = M.zonedParts(b.start, zone());
    showDialog(
      kind === "change" ? "换个时间，也要一起决定。" : "想取消，先和对方商量。",
      b.title,
      `<form id="proposal-form" data-form="proposal" data-id="${b.id}" data-kind="${kind}"><div class="notice ${kind === "cancel" ? "amber" : "green"}" style="margin-bottom:20px">当前正式版本 v${b.revision}<br>${h(fullRange(b))}</div>${kind === "change" ? rangeFields(local.day, local.time, (Date.parse(b.end) - Date.parse(b.start)) / 3600000) : ""}<div class="field"><label for="proposal-reason">和对方说说原因 · 可选</label><textarea id="proposal-reason" name="reason" placeholder="解释一下，彼此都更好安排。"></textarea></div><div class="lock-note">${icon("lock")}${kind === "change" ? "申请会单独保存。对方同意后才生成新正式版本，现在的约定不会改变。" : "对方同意前，原活动仍然占用时间。活动开始或过去后不能取消。"}</div><p class="form-hint">交互草案：这一版只演示已确认预约的时间调整，并一次处理一条申请；更多字段与竞争规则尚待确认。</p><div data-form-error></div></form>`,
      button("再想想", "close") +
        `<button type="submit" form="proposal-form" class="button ${kind === "cancel" ? "danger" : "primary"}">${kind === "change" ? "发送修改申请" : "发送取消申请"}</button>`,
    );
    updateRangePreview(dialog.querySelector("form"));
  }
  function openAvailability() {
    showDialog(
      "哪些时间，愿意留给朋友？",
      "一次开放一个日期；这不是每周重复排班。",
      `<form id="availability-form" data-form="availability"><div class="field"><label for="open-day">日期</label><input id="open-day" type="date" name="day" value="2026-11-30" required></div><div class="field-row"><div class="field"><label for="open-start">开放开始</label><input id="open-start" type="time" name="start" value="09:00" required></div><div class="field"><label for="open-end">开放结束</label><input id="open-end" type="time" name="end" value="21:00" required></div></div><div class="notice green">演示数据已逐日开放11月23–29日。你可以在任意未来日期新增一段开放时间；忙碌活动仍会从中扣除。</div><p class="form-hint">此原型仅新增开放区间，不演示缩小时段或覆盖已确认预约的政策。</p><div data-form-error></div></form>`,
      button("取消", "close") +
        '<button type="submit" form="availability-form" class="button primary">开放这段时间</button>',
    );
  }
  function openInvite() {
    const candidates = state.people.filter(function (p) {
      return p.id !== state.viewer && !M.areFriends(state, state.viewer, p.id);
    });
    showDialog(
      "把朋友，请进你的日常。",
      "对方接受之前，你们还不是好友。",
      `<form id="invite-form" data-form="invite"><div class="field"><label for="invite-email">好友的演示邮箱</label><input type="email" id="invite-email" name="email" list="demo-people" placeholder="name@example.test" pattern="[^@]+@example[.]test" required><datalist id="demo-people">${candidates
        .map(function (p) {
          return `<option value="${h(p.email)}">${h(p.name)}</option>`;
        })
        .join("")}</datalist><small>可用演示身份：${
        candidates
          .map(function (p) {
            return h(p.name) + "（" + h(p.email) + "）";
          })
          .join("、") || "所有演示身份都已经是好友"
      }。</small></div><div class="lock-note">${icon("users")}邀请接受后，双方都能查看彼此忙闲和发起预约；每条活动的详情仍按自己的权限设置。</div><div data-form-error></div></form>`,
      button("取消", "close") +
        '<button type="submit" form="invite-form" class="button primary">发送好友邀请</button>',
    );
  }
  function guide() {
    showDialog(
      "从这几个小故事，体验DateMe",
      "全部数据虚构 · 演示时钟固定在2026年11月26日08:00（UTC+8）",
      `<div class="stack"><div>${button("① 两条请求，竞争同一个时段", "scenario", "compete", "lime")}<p class="form-hint">接受知夏的散步请求，再看另一条收到的、自己发出的冲突请求如何失效。</p></div><div>${button("② 同一个活动，不同的人看见什么", "scenario", "privacy")}<p class="form-hint">予安看知夏周五09:00–14:00只能看到忙碌；切换为顾川后，可以看到“和顾川喝茶”的详情。</p></div><div>${button("③ 先商量改期，再生成新版本", "scenario", "change")}<p class="form-hint">批准看展的改期申请，比较原时间和新时间，再回看v1→v2→v3版本链。</p></div><div>${button("④ 取消需要对方同意", "scenario", "cancel")}<p class="form-hint">周望收到予安的取消申请；同意前双方仍忙碌，同意后才释放。</p></div><div>${button("⑤ 接受好友邀请 / 两种登录方式", "scenario", "friends")} ${button("查看登录", "auth", "", "small")}<p class="form-hint">接受闻溪的邀请，再切换为闻溪验证双向好友；密码或验证码进入同一个账号。</p></div></div><div class="divider"></div><div class="notice amber">这是一版设计原型，不能证明服务端鉴权或数据库并发安全。默认权限、单条提案限制、改期字段与审批通知等未确认细节是交互草案；自建活动删除、待确认预约修改和好友删除未演示。</div><p class="form-hint">原型采用开始包含、结束不包含的区间判断；不是对未确认时间端点政策的最终决定。切换身份只是演示。所有操作只存在本机，不会发送真实邮件。</p><div class="row between">${button("重置虚拟数据", "reset", "", "small")}${button("记下我想调整的地方", "feedback", "", "small primary")}</div>`,
      button("开始体验", "close", "", "primary"),
    );
  }
  function readNotes() {
    try {
      return JSON.parse(localStorage.getItem(NOTES)) || [];
    } catch (error) {
      return [];
    }
  }
  function feedback() {
    const notes = readNotes();
    showDialog(
      "在这里，记下想调整的地方。",
      "备注只保存在本机；导出后可以作为下一轮修改清单。",
      `<form id="feedback-form" data-form="feedback"><div class="field"><label for="feedback-page">对应页面</label><select name="page" id="feedback-page">${nav
        .map(function (n) {
          return `<option ${n.id === ui.view ? "selected" : ""}>${n.label}</option>`;
        })
        .join(
          "",
        )}<option>整体风格与流程</option></select></div><div class="field"><label for="feedback-text">想怎么调整</label><textarea name="text" id="feedback-text" placeholder="例如：希望改期审批直接显示在首页右侧，或活动权限要更容易找到。" style="min-height:130px" required></textarea></div><div data-form-error></div></form><div class="row between"><h3 class="small-text">已记录 ${notes.length} 条</h3>${button(icon("download") + " 导出修改清单", "export-feedback", "", "small", notes.length ? "" : "disabled")}</div>${notes
        .slice()
        .reverse()
        .map(function (n) {
          return `<div class="feedback-item"><div class="row between"><span class="pill">${h(n.page)}</span><time>${new Intl.DateTimeFormat("zh-CN", { timeZone: "Asia/Kuala_Lumpur", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" }).format(new Date(n.at))}</time></div><p>${h(n.text)}</p></div>`;
        })
        .join("")}`,
      button("关闭", "close") +
        '<button type="submit" form="feedback-form" class="button primary">保存这条反馈</button>',
      true,
    );
  }
  function searchDialog() {
    showDialog(
      "找一位朋友，或一个约定。",
      "只搜索当前演示身份相关的好友与预约。",
      '<div class="field"><label for="search-input">搜索内容</label><input id="search-input" placeholder="试试“看展”或“知夏”" autofocus></div><div id="search-results"></div>',
      button("关闭", "close"),
    );
    updateSearch("");
  }
  function updateSearch(query) {
    const results = dialog.querySelector("#search-results");
    if (!results) return;
    const q = query.trim();
    const people = M.friends(state, state.viewer).filter(function (p) {
      return p.name.includes(q);
    });
    const bookings = relatedBookings().filter(function (b) {
      return (
        b.title.includes(q) ||
        name(b.owner === state.viewer ? b.requester : b.owner).includes(q)
      );
    });
    results.innerHTML = `<p class="eyebrow">好友</p>${
      people
        .map(function (p) {
          return `<button class="person-link" data-action="friend-calendar" data-id="${p.id}">${avatar(p.id)}${h(p.name)} ${icon("right")}</button>`;
        })
        .join("") || '<p class="small-text subtle">没有匹配好友</p>'
    }<div class="divider"></div><p class="eyebrow">预约</p>${
      bookings
        .map(function (b) {
          return `<button class="agenda-item" data-action="booking" data-id="${b.id}"><div><h3>${h(b.title)}</h3><p>${h(fullRange(b))}</p></div>${badge(b.status)}</button>`;
        })
        .join("") || '<p class="small-text subtle">没有匹配预约</p>'
    }`;
  }
  function rangeFromForm(form) {
    const data = new FormData(form);
    const start = M.zonedISO(
      String(data.get("day")),
      String(data.get("time")),
      zone(),
    );
    const hours = Number(data.get("duration"));
    return {
      start,
      end: new Date(Date.parse(start) + hours * 3600000).toISOString(),
    };
  }
  function updateRangePreview(form) {
    if (!form || !form.querySelector('[name="duration"]')) return;
    const preview = form.querySelector("#end-preview");
    if (!preview) return;
    try {
      const range = rangeFromForm(form);
      preview.innerHTML = `${icon("clock")}结束：${h(dateLabel(range.end))} ${h(timeLabel(range.end))} · ${h(zoneLabel())}时区`;
    } catch (error) {
      preview.textContent = "请选择有效的日期、开始时间与整小时时长。";
    }
  }
  function mutate(action, success) {
    try {
      action();
      save();
      closeDialog();
      render();
      if (success) toast(success);
    } catch (error) {
      formError(error);
    }
  }
  function switchViewer(id) {
    const previous = state.viewer;
    state.viewer = id;
    if (
      ui.target === previous ||
      (ui.target !== id && !M.areFriends(state, id, ui.target))
    )
      ui.target = id;
    save();
    render();
  }
  function handleAction(event) {
    const target = event.target.closest("[data-action]");
    if (!target) return;
    event.preventDefault();
    const action = target.dataset.action,
      id = target.dataset.id;
    if (target.disabled) return;
    switch (action) {
      case "close":
        closeDialog();
        break;
      case "navigate":
        closeDialog();
        navigate(id);
        break;
      case "home":
        closeDialog();
        navigate("calendar");
        break;
      case "friend-calendar":
        viewCalendar(id);
        break;
      case "calendar-mode":
        ui.mode = id;
        render();
        break;
      case "toggle-past":
        ui.showPast = !ui.showPast;
        render();
        break;
      case "week-prev":
        ui.week = M.addDays(ui.week, -7);
        render();
        break;
      case "week-next":
        ui.week = M.addDays(ui.week, 7);
        render();
        break;
      case "today":
        ui.week = "2026-11-23";
        render();
        break;
      case "choose-day": {
        const weekday = (new Date(`${id}T12:00:00Z`).getUTCDay() + 6) % 7;
        ui.week = M.addDays(id, -weekday);
        render();
        break;
      }
      case "booking-tab":
        ui.bookingTab = id;
        ui.bookingFilter = "all";
        render();
        break;
      case "friend-tab":
        ui.friendTab = id;
        render();
        break;
      case "settings-tab":
        ui.settingsTab = id;
        render();
        break;
      case "activity":
        openActivity(id);
        break;
      case "booking":
        openBooking(id);
        break;
      case "proposal":
        openProposal(id);
        break;
      case "visibility":
        openVisibility(id);
        break;
      case "new-booking":
        openBookingForm(id || (ui.target !== state.viewer ? ui.target : ""));
        break;
      case "new-self":
        openSelfForm();
        break;
      case "slot":
        if (ui.target === state.viewer)
          openSelfForm(target.dataset.day, target.dataset.time);
        else
          openBookingForm(ui.target, target.dataset.day, target.dataset.time);
        break;
      case "availability":
        openAvailability();
        break;
      case "accept-booking":
        mutate(function () {
          M.replyBooking(state, id, state.viewer, true);
        }, "预约已确认，双方时间已占用；冲突请求已失效（演示）。");
        break;
      case "reject-booking":
        mutate(function () {
          M.replyBooking(state, id, state.viewer, false);
        }, "已拒绝预约，双方通知已生成（演示）。");
        break;
      case "withdraw":
        mutate(function () {
          M.withdraw(state, id, state.viewer);
        }, "已撤回请求，双方通知已生成（演示）。");
        break;
      case "new-proposal":
        openProposalForm(id, "change");
        break;
      case "new-cancel":
        openProposalForm(id, "cancel");
        break;
      case "approve-proposal":
        mutate(function () {
          M.replyProposal(state, id, state.viewer, true);
        }, "已同意申请，原型中的约定与占用已更新。");
        break;
      case "reject-proposal":
        mutate(function () {
          M.replyProposal(state, id, state.viewer, false);
        }, "未同意本次申请，原约定保持不变。");
        break;
      case "invite":
        openInvite();
        break;
      case "accept-invite":
        mutate(function () {
          M.replyInvite(state, id, state.viewer, true);
        }, "已经成为好友，双方现在都能查看忙闲并预约。");
        break;
      case "reject-invite":
        mutate(function () {
          M.replyInvite(state, id, state.viewer, false);
        }, "已暂不接受这次好友邀请。");
        break;
      case "read-all":
        state.notifications.forEach(function (n) {
          if (n.to === state.viewer) n.read = true;
        });
        save();
        render();
        toast("当前身份的站内消息已标为已读。");
        break;
      case "retry-mail": {
        const n = state.notifications.find(function (x) {
          return x.id === id && x.to === state.viewer;
        });
        if (n) {
          n.email = "sent";
          save();
          render();
          toast("模拟重试成功，没有发送真实邮件。");
        }
        break;
      }
      case "message-booking": {
        const n = state.notifications.find(function (x) {
          return x.id === id && x.to === state.viewer;
        });
        if (n) {
          n.read = true;
          save();
          render();
          openBooking(n.booking);
        }
        break;
      }
      case "auth":
        closeDialog();
        navigate("auth");
        break;
      case "auth-mode":
        ui.authMode = id;
        render();
        break;
      case "signup-toggle":
        ui.signup = !ui.signup;
        render();
        break;
      case "send-code":
        toast("演示验证码为246810，不会向邮箱发送消息。");
        break;
      case "guide":
        guide();
        break;
      case "feedback":
        feedback();
        break;
      case "search":
        searchDialog();
        break;
      case "export-feedback":
        exportFeedback();
        break;
      case "reset":
        showDialog(
          "重新开始这一次体验？",
          "恢复虚拟日程、好友和审批数据，已记下的修改反馈会保留。",
          '<p class="small-text subtle">只清除此原型的演示状态，不涉及真实账号或数据库。</p>',
          button("保留现在的数据", "close") +
            button("重置演示", "confirm-reset", "", "primary"),
        );
        break;
      case "confirm-reset":
        state = M.seed();
        ui.target = state.viewer;
        ui.week = "2026-11-23";
        ui.view = "calendar";
        ui.bookingTab = "inbox";
        ui.bookingFilter = "all";
        save();
        closeDialog();
        location.hash = "calendar";
        render();
        toast("虚拟数据已恢复，修改反馈仍保留。");
        break;
      case "scenario": {
        closeDialog();
        if (id === "privacy") {
          switchViewer("an");
          ui.target = "xia";
          ui.view = "calendar";
          ui.week = "2026-11-23";
          render();
          openActivity("s-tea");
        } else if (id === "change") {
          switchViewer("an");
          navigate("bookings");
          openProposal("p-change");
        } else if (id === "cancel") {
          switchViewer("zhou");
          navigate("bookings");
          openProposal("p-cancel");
        } else if (id === "friends") {
          switchViewer("an");
          ui.friendTab = "invites";
          navigate("friends");
        } else {
          switchViewer("an");
          ui.bookingTab = "inbox";
          ui.bookingFilter = "all";
          navigate("bookings");
        }
        break;
      }
    }
  }
  function handleSubmit(event) {
    const form = event.target.closest("form[data-form]");
    if (!form) return;
    event.preventDefault();
    const data = new FormData(form);
    try {
      switch (form.dataset.form) {
        case "booking": {
          const title = String(data.get("title")).trim();
          if (!title) throw new Error("给这次见面写一个名字吧。");
          M.createBooking(
            state,
            Object.assign(rangeFromForm(form), {
              owner: String(data.get("owner")),
              requester: state.viewer,
              title,
              place: String(data.get("place")).trim(),
              notes: String(data.get("notes")).trim(),
            }),
          );
          save();
          closeDialog();
          ui.bookingTab = "sent";
          navigate("bookings");
          toast("预约请求已提交，等待对方确认（演示）。");
          break;
        }
        case "self": {
          const title = String(data.get("title")).trim();
          if (!title) throw new Error("请填写活动名称。");
          const range = rangeFromForm(form);
          if (Date.parse(range.start) <= Date.parse(M.NOW))
            throw new Error("请为自己选择未来的时间。");
          if (M.conflict(state, [state.viewer], range))
            throw new Error("这个时段已有活动，请选一个空白时间。");
          state.selfActivities.push(
            Object.assign(
              {
                id: M.uid("s"),
                owner: state.viewer,
                title,
                place: String(data.get("place")),
                notes: String(data.get("notes")),
                detailUsers: data.getAll("detailUsers"),
                publishName: data.has("publishName"),
                publicName: String(data.get("publicName")).trim() || title,
              },
              range,
            ),
          );
          save();
          closeDialog();
          ui.target = state.viewer;
          const createdDay = M.zonedParts(range.start, zone()).day;
          const weekday =
            (new Date(`${createdDay}T12:00:00Z`).getUTCDay() + 6) % 7;
          ui.week = M.addDays(createdDay, -weekday);
          render();
          toast("自建活动已加入你的日程（演示）。");
          break;
        }
        case "visibility":
          M.saveVisibility(state, form.dataset.id, state.viewer, {
            publishName: data.has("publishName"),
            publicName: String(data.get("publicName")).trim(),
            detailUsers: data.getAll("detailUsers"),
          });
          save();
          closeDialog();
          render();
          toast("活动可见性已更新，预约人的必需权限始终保留。");
          break;
        case "proposal": {
          const proposal = {
            booking: form.dataset.id,
            kind: form.dataset.kind,
            reason: String(data.get("reason")).trim(),
          };
          if (proposal.kind === "change")
            Object.assign(proposal, rangeFromForm(form));
          M.createProposal(state, proposal, state.viewer);
          save();
          closeDialog();
          render();
          toast("申请已保存，等待对方同意；正式活动与原占用未改变。");
          break;
        }
        case "availability": {
          const day = String(data.get("day"));
          const start = M.zonedISO(day, String(data.get("start")), zone()),
            end = M.zonedISO(day, String(data.get("end")), zone());
          if (Date.parse(end) <= Date.parse(start))
            throw new Error("结束时间需要晚于开始时间。");
          if (Date.parse(start) <= Date.parse(M.NOW))
            throw new Error("请选择演示时钟之后的开放时间。");
          state.availability.push({ owner: state.viewer, day, start, end });
          save();
          closeDialog();
          toast("这一天的开放区间已保存，朋友可以预约其中的空闲时间。");
          break;
        }
        case "invite": {
          const email = String(data.get("email")).trim().toLowerCase();
          const recipient = state.people.find(function (p) {
            return p.email.toLowerCase() === email;
          });
          if (!recipient)
            throw new Error(
              "请使用提示中的虚拟邮箱，或先在注册原型里创建该身份。",
            );
          if (recipient.id === state.viewer)
            throw new Error("邀请一位朋友，而不是自己。");
          if (M.areFriends(state, state.viewer, recipient.id))
            throw new Error("你们已经是好友了。");
          if (
            state.invites.some(function (i) {
              return (
                i.status === "pending" &&
                [i.from, i.to].includes(state.viewer) &&
                [i.from, i.to].includes(recipient.id)
              );
            })
          )
            throw new Error("你们之间已有待确认邀请，可以在好友邀请中处理。");
          state.invites.unshift({
            id: M.uid("i"),
            from: state.viewer,
            to: recipient.id,
            status: "pending",
          });
          save();
          closeDialog();
          ui.friendTab = "invites";
          navigate("friends");
          toast("邀请已发出，等待对方接受；尚未建立好友关系。");
          break;
        }
        case "settings":
          me().timezone = String(data.get("timezone"));
          state.preferences[state.viewer] = {
            visibility: String(data.get("visibility")),
          };
          save();
          render();
          toast("演示偏好已保存；已有活动权限没有被改变。");
          break;
        case "feedback": {
          const text = String(data.get("text")).trim();
          if (!text) throw new Error("写下一点具体的调整想法吧。");
          const notes = readNotes();
          notes.push({
            page: String(data.get("page")),
            text,
            at: new Date().toISOString(),
          });
          try {
            localStorage.setItem(NOTES, JSON.stringify(notes));
          } catch (error) {
            throw new Error("浏览器无法保存反馈，请先复制内容到本地文件。");
          }
          feedback();
          toast("修改想法已保存在本机，可以导出清单。");
          break;
        }
        case "auth": {
          const email = String(data.get("email")).toLowerCase();
          let user = state.people.find(function (p) {
            return p.email.toLowerCase() === email;
          });
          if (ui.signup) {
            if (user) throw new Error("此演示邮箱已有账号，请切换到登录。");
            const nickname = String(data.get("name")).trim();
            if (!nickname) throw new Error("请填写虚拟昵称。");
            user = {
              id: M.uid("user"),
              name: nickname,
              short: nickname,
              letter: nickname.slice(0, 1),
              email,
              region: "上海",
              color: "",
              timezone: "Asia/Shanghai",
            };
            state.people.push(user);
          } else {
            if (!user)
              throw new Error(
                "没有这个虚拟账号，可以先注册或使用an@example.test。",
              );
            if (ui.authMode === "code" && data.get("code") !== "246810")
              throw new Error("原型的演示验证码是246810。");
          }
          state.viewer = user.id;
          ui.target = user.id;
          save();
          ui.signup = false;
          navigate("calendar");
          toast("已进入演示账号；没有保存密码或发送真实邮件。");
          break;
        }
      }
    } catch (error) {
      formError(error);
    }
  }
  function exportFeedback() {
    const notes = readNotes();
    if (!notes.length) return;
    const text =
      "# DateMe v0.3 原型修改清单\n\n" +
      notes
        .map(function (n, i) {
          return `## ${i + 1}. ${n.page}\n\n${n.text}\n\n记录时间（UTC）：${n.at}\n`;
        })
        .join("\n");
    const url = URL.createObjectURL(
      new Blob([text], { type: "text/markdown;charset=utf-8" }),
    );
    const link = document.createElement("a");
    link.href = url;
    link.download = "DateMe-原型修改清单.md";
    link.click();
    setTimeout(function () {
      URL.revokeObjectURL(url);
    }, 1000);
    toast("修改清单已导出；它没有被发送到任何服务。");
  }
  document.addEventListener("click", handleAction);
  document.addEventListener("submit", handleSubmit);
  document.addEventListener("change", function (event) {
    if (event.target.id === "viewer-select") switchViewer(event.target.value);
    else if (event.target.id === "booking-filter") {
      ui.bookingFilter = event.target.value;
      render();
    } else updateRangePreview(event.target.closest("form"));
  });
  document.addEventListener("input", function (event) {
    if (event.target.id === "search-input") updateSearch(event.target.value);
    else updateRangePreview(event.target.closest("form"));
  });
  document.addEventListener("keydown", function (event) {
    if (
      event.target.matches(".booking-card") &&
      (event.key === "Enter" || event.key === " ")
    ) {
      event.preventDefault();
      openBooking(event.target.dataset.id);
    }
  });
  window.addEventListener("hashchange", function () {
    ui.view = location.hash.slice(1) || "calendar";
    render();
  });
  render();
})();
