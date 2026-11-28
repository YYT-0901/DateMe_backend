/* Simplified Chinese UI and interaction copy. Data and authorization come only from the server. */
window.createDateMeUI = function () {
  "use strict";
  const M = window.DateMeModel;
  const API = window.DateMeAPI;
  const app = document.getElementById("app");
  const dialog = document.getElementById("dialog");
  const state = {
    viewer: "",
    people: [],
    friendships: [],
    bookings: [],
    calendars: {},
    availability: [],
    invites: [],
    proposals: [],
    preferences: {},
    notifications: [],
    csrf: "",
  };
  const ui = {
    view: "auth",
    target: "",
    week: "",
    mode: matchMedia("(max-width:760px)").matches ? "agenda" : "week",
    showPast: false,
    bookingTab: "inbox",
    bookingFilter: "all",
    friendTab: "friends",
    settingsTab: "general",
    authMode: "password",
    signup: false,
    authEmail: "",
    challenges: {},
    busy: false,
    dirty: false,
    connectionError: "",
  };
  const ZONES = [
    { id: "Asia/Shanghai", label: "中国 · 上海", short: "上海" },
    { id: "Asia/Kuala_Lumpur", label: "马来西亚 · 吉隆坡", short: "吉隆坡" },
    { id: "Asia/Tokyo", label: "日本 · 东京", short: "东京" },
    { id: "Europe/London", label: "英国 · 伦敦", short: "伦敦" },
  ];
  let refreshSequence = 0;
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
    return (
      M.person(state, state.viewer) || {
        id: "",
        name: "",
        short: "",
        email: "",
        timezone: "Asia/Shanghai",
      }
    );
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
    const entry = ZONES.find(function (z) {
      return z.id === zone();
    });
    return entry ? entry.short : zone();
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
    const data = statuses[status] || ["处理中", ""];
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
    const activity = M.allActivities(state).find(function (a) {
      return a.id === id;
    });
    if (activity) return activity;
    if (id.startsWith("activity-")) {
      const booking = state.bookings.find(function (b) {
        return b.id === id.slice(9);
      });
      if (booking && [booking.owner, booking.requester].includes(state.viewer))
        return Object.assign({}, booking, {
          id,
          bookingId: booking.id,
          readable: true,
        });
    }
    return null;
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
    const message =
      (error && error.userMessage) || errorText(error && error.code);
    const field = dialog.open
      ? dialog.querySelector("[data-form-error]")
      : app.querySelector("[data-form-error]");
    if (field) {
      field.innerHTML = `<div class="inline-error" role="alert">${h(message)}</div>`;
      field.scrollIntoView({ block: "nearest" });
    } else toast(message);
  }
  function navigate(view) {
    ui.view = state.viewer ? view : "auth";
    ui.dirty = false;
    if (view === "calendar") ui.target = state.viewer;
    if (location.hash !== `#${ui.view}`) location.hash = ui.view;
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
    ui.dirty = false;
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
    if (!state.viewer || ui.view === "auth") {
      app.innerHTML = authPage();
      updateCodeButton();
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
    app.innerHTML = `<aside class="sidebar"><a href="#calendar" class="brand" data-action="home"><span class="brand-symbol" aria-hidden="true">✳</span>DateMe<span style="color:#b5c698">.</span></a><div class="brand-subtitle">给见面留一点时间</div><nav class="nav" aria-label="主导航">${navigation}</nav><div class="sidebar-label">可预约的朋友 <span style="float:right">${friends.length}</span></div><div>${friends
      .slice(0, 5)
      .map(function (p) {
        return `<button class="person-link ${ui.view === "calendar" && ui.target === p.id ? "selected" : ""}" data-action="friend-calendar" data-id="${p.id}" aria-label="查看${h(p.name)}的日历">${avatar(p.id, "small")}<span>${h(p.name)}</span><i class="dot"></i></button>`;
      })
      .join(
        "",
      )}${!friends.length ? '<p class="small-text subtle" style="padding:0 14px">接受邀请，开始第一段约定。</p>' : ""}</div><div class="sidebar-bottom"><div class="sidebar-note"><strong>不是把日历填满，</strong>是把时间留给想见的人。</div><div class="profile">${avatar(state.viewer)}<div><strong>${h(me().name)}</strong><span class="subtle">${h(me().email)}</span></div><button class="icon-button" data-action="logout" aria-label="退出登录">${icon("right")}</button></div></div></aside><div class="workspace"><header class="topbar"><div class="breadcrumb">我的空间 ${icon("right")} <strong>${ui.view === "calendar" && ui.target !== state.viewer ? h(name(ui.target)) + "的日历" : item.label}</strong></div><div class="topbar-actions"><span class="small-text">${dateLabel(M.NOW)}</span><button class="icon-button" data-action="search" aria-label="搜索预约和好友">${icon("search")}</button><button class="icon-button" data-action="refresh" aria-label="刷新日程">${icon("reset")}</button><button class="icon-button notification-button" data-action="navigate" data-id="messages" aria-label="查看消息">${icon("bell")}</button>${avatar(state.viewer)}</div></header><main class="content" id="main">${ui.view === "calendar" ? calendarPage() : ui.view === "bookings" ? bookingsPage() : ui.view === "friends" ? friendsPage() : ui.view === "messages" ? messagesPage() : settingsPage()}<footer class="page-footer"><span>DateMe · 让每一次见面，都有清楚的约定。</span><span>你的日程，由你决定如何分享。</span></footer></main></div><nav class="mobile-bottom" aria-label="移动导航">${nav
      .map(function (n) {
        return `<button data-action="navigate" data-id="${n.id}" class="${ui.view === n.id ? "active" : ""}">${icon(n.icon)}${n.label}</button>`;
      })
      .join("")}</nav>`;
    const aiSettings = app.querySelector("[data-ai-settings]");
    if (aiSettings) window.DateMeAISettings.mount(aiSettings, h);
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
      ? `<div><h1>${greeting()}，${h(me().short || me().name)}<span class="greeting-sun">☀</span></h1><p>在忙碌的日常里，给自己和朋友留一点时间。</p></div>`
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
            '<div class="slot closed" title="夏令时不存在或有歧义的当地小时，请选择其他时间"></div>';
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
    const delivery = {
      pending: "邮件等待发送",
      sent: "邮件已发送",
      failed: "邮件发送失败",
      skipped: "已跳过过时邮件",
    };
    return `<div class="page-heading"><div><h1>把每一个回应，放在这里。</h1><p>预约变化同步到站内消息与邮件。</p></div>${button(icon("check") + " 全部标为已读", "read-all")}</div><div class="panel">${
      messages
        .map(function (n) {
          return `<article class="message-card ${n.read ? "" : "unread"}"><span class="message-icon">${icon(n.email === "failed" ? "mail" : "bell")}</span><div class="message-body"><h3>${!n.read ? '<i class="dot" style="color:#a4bd7f;margin-right:6px"></i>' : ""}${h(n.title)}</h3><p>${h(n.body)}</p><div class="channel-status"><span>${icon("check")}站内已送达</span><span class="${n.email === "failed" ? "failed" : ""}">${icon("mail")}${delivery[n.email] || "邮件等待发送"}</span>${n.email === "failed" ? `<button class="text-button tiny" data-action="retry-mail" data-id="${h(n.id)}">重试发送</button>` : ""}${n.booking ? `<button class="text-button tiny" data-action="message-booking" data-id="${h(n.id)}">查看相关预约</button>` : ""}</div></div><time>${h(timestamp(n.at))}</time></article>`;
        })
        .join("") ||
      empty("消息还在路上", "有新的预约动态时，会出现在这里。", "bell")
    }</div>`;
  }
  function settingsPage() {
    const prefs = state.preferences[state.viewer] || { visibility: "private" };
    const defaults = prefs.defaultAvailability || { enabled: false, start: "09:00", end: "21:00" };
    const general = `<h2>让日程适应你的生活</h2><p>在自己的时区里看见同一个约定。</p><form id="settings-form" data-form="settings"><section class="availability-settings" aria-labelledby="default-hours-title"><div class="availability-heading"><span class="availability-icon">${icon("clock")}</span><div><h3 id="default-hours-title">默认预约时间</h3><p>每天按照以下时间开放预约</p></div></div><div class="availability-hours">${hoursFields("default", defaults.start, defaults.end)}</div><label class="checkbox-row availability-closed"><input type="checkbox" name="defaultClosed" ${!defaults.enabled ? "checked" : ""}>不开放预约时间</label><p class="availability-hint">勾选后暂停默认开放，仍可编辑并保存时间。主页设置的当天时间优先。</p></section><div class="divider"></div><div class="field"><label for="timezone">所在地区与时区</label><select name="timezone" id="timezone">${ZONES.map(
      function (z) {
        return `<option value="${z.id}" ${zone() === z.id ? "selected" : ""}>${h(z.label)} · ${h(z.id)}</option>`;
      },
    ).join(
      "",
    )}</select><small>切换展示时区不会改变已保存约定的真实时间。</small></div><div class="field"><label>界面语言</label><input value="简体中文" disabled></div><div class="divider"></div><h2 style="font-size:14px">新活动的默认可见性</h2><p class="form-hint">此偏好只影响之后新建的活动，不会修改已有活动的权限。</p><label class="radio-row"><input type="radio" name="visibility" value="private" ${prefs.visibility !== "public-name" ? "checked" : ""}>仅自己看详情，好友只看忙闲</label><label class="radio-row"><input type="radio" name="visibility" value="public-name" ${prefs.visibility === "public-name" ? "checked" : ""}>向好友公开名称，详情另行授权</label><div data-form-error></div><div style="margin-top:25px"><button class="button primary" type="submit">保存偏好</button></div></form>`;
    const notifications = `<h2>重要的约定，两边都知道</h2><p>提交、接受、拒绝、撤回、取消和过期，双方都收到站内与邮件消息。</p>${[
      "站内消息",
      "预约邮件通知",
    ]
      .map(function (label) {
        return `<div class="setting-line">${icon(label === "站内消息" ? "bell" : "mail")}<div><strong>${label}</strong><p>按已确认规则向预约双方同步。</p></div><span class="pill green">保持开启</span></div>`;
      })
      .join(
        "",
      )}<div class="notice amber">站内消息可在消息页查看。邮件发送异常时，可以在消息中重新加入发送队列。</div>`;
    const account = `<h2>同一个你，两种登录方式</h2><p>${h(me().name)} · ${h(me().email)}</p><div class="setting-line">${icon("lock")}<div><strong>邮箱与密码 / 邮箱验证码</strong><p>邮箱密码与邮箱验证码两种登录方式，共用同一个账号。</p></div></div>${button("退出登录", "logout", "", "primary")}<div class="notice amber">账号删除功能尚未开放。</div>`;
    return `<div class="page-heading"><div><h1>你的日程，按你的方式。</h1><p>时区、可见性和消息，各自有清楚的边界。</p></div></div><div class="settings-layout"><nav class="settings-nav" aria-label="设置分类">${[
      { id: "general", label: "日程与可见性" },
      { id: "notifications", label: "通知方式" },
      { id: "account", label: "账号与登录" },
      { id: "ai", label: "AI 接入" },
    ]
      .map(function (t) {
        return `<button class="${ui.settingsTab === t.id ? "active" : ""}" data-action="settings-tab" data-id="${t.id}">${t.label}</button>`;
      })
      .join(
        "",
      )}</nav><section class="panel settings-section">${ui.settingsTab === "general" ? general : ui.settingsTab === "notifications" ? notifications : ui.settingsTab === "ai" ? '<div data-ai-settings><p role="status">正在加载 AI 接入设置…</p></div>' : account}</section></div>`;
  }
  function authPage() {
    const needsCode = ui.signup || ui.authMode === "code";
    return `<main class="auth-page"><section class="auth-story"><a class="brand" href="/"><span class="brand-symbol" aria-hidden="true">✳</span>DateMe.</a><div><div class="eyebrow">给见面留一点时间</div><h1>把时间留给，<br>想见的人。</h1><p>不用反复问“你什么时候有空”。<br>把日程里的一点留白，变成和朋友的约定。</p></div><p>你的日程，由你决定如何分享。</p></section><section class="auth-form-wrap"><div class="auth-form"><h2>${ui.signup ? "你好，未来的朋友。" : "好久不见，欢迎回来。"}</h2><p>${ui.signup ? "先注册，再邀请想见的人。" : "登入同一个账号，继续安排生活。"}</p>${!ui.signup ? `<div class="segmented"><button data-action="auth-mode" data-id="password" class="${ui.authMode === "password" ? "active" : ""}">邮箱密码登录</button><button data-action="auth-mode" data-id="code" class="${ui.authMode === "code" ? "active" : ""}">邮箱验证码登录</button></div>` : ""}<form data-form="auth">${ui.signup ? '<div class="field"><label for="auth-name">怎么称呼你</label><input id="auth-name" name="name" placeholder="输入你的昵称" maxlength="80" autocomplete="nickname" required></div>' : ""}<div class="field"><label for="auth-email">邮箱</label><input type="email" id="auth-email" name="email" value="${h(ui.authEmail)}" placeholder="you@example.com" maxlength="254" autocomplete="username" required></div>${ui.authMode === "password" || ui.signup ? `<div class="field"><label for="auth-password">密码</label><input type="password" id="auth-password" name="password" placeholder="至少10个字符" minlength="10" maxlength="256" autocomplete="${ui.signup ? "new-password" : "current-password"}" required>${ui.signup ? "<small>至少10个字符，最长256字节；请使用独立且不易猜测的密码。</small>" : ""}</div>` : ""}${needsCode ? '<div class="field"><label for="auth-code">邮箱验证码</label><div class="code-row"><input id="auth-code" name="code" placeholder="6位验证码" inputmode="numeric" pattern="[0-9]{6}" maxlength="6" autocomplete="one-time-code" required><button type="button" class="button" data-action="send-code">获取验证码</button></div><small id="code-feedback">验证码10分钟内有效，请查看邮箱。</small></div>' : ""}<div data-form-error>${ui.connectionError ? `<div class="inline-error" role="alert">${h(ui.connectionError)}</div>` : ""}</div><button class="button primary" type="submit">${ui.signup ? "注册并进入日程" : "进入我的日程"} ${icon("arrow")}</button></form><div class="row between small-text" style="margin-top:20px"><span class="subtle">${ui.signup ? "已经有账号了？" : "还没有账号？"}<button class="text-button" data-action="signup-toggle">${ui.signup ? "去登录" : "注册账号"}</button></span><button class="text-button" data-action="refresh">重新连接</button></div></div></section></main>`;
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
          ZONES.find(function (z) {
            return z.id === zone();
          }).label,
        )} · ${h(zone())}</span></div><div class="lock-note">${icon("lock")}这段时间已被占用，不能再次预约。活动地点、备注和参与者信息不会展示给未获授权的人。</div><p class="form-hint" style="margin-top:22px">活动详情由主人单独授权；忙碌与可预约范围不因详情是否公开而改变。</p>`,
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
      `<div class="detail-cover"><span class="pill ${activity.bookingId ? "purple" : "green"}">${activity.bookingId ? "预约活动" : "自建活动"}</span><h3>${h(activity.title)}</h3><p>${h(fullRange(activity))}</p></div><div class="detail-line"><span>日程主人</span><span class="row">${avatar(activity.owner, "small")}${h(name(activity.owner))}</span></div><div class="detail-line"><span>地点</span><span>${h(activity.place || "还没有填写")}</span></div><div class="detail-line"><span>备注</span><span>${h(activity.notes || "留白，也很好。")}</span></div><div class="detail-line"><span>详情权限</span><span>${activity.owner === state.viewer ? "你是日程主人，始终可见" : "主人已将这条活动的详情授权给你"}</span></div>${activity.owner === state.viewer ? '<div class="notice">这是你自己添加的活动。你可以单独决定哪些好友能够查看详情。</div>' : `<div class="lock-note">${icon("lock")}这是对单个活动的授权，不代表你能查看${h(short(activity.owner))}的其他私人活动。</div>`}`,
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
        )}${!future && b.status === "confirmed" ? '<div class="notice amber">活动已开始或已过去，不能再申请取消或改期。</div>' : ""}${b.reason ? `<div class="notice">${h(b.reason)}</div>` : ""}<h3 class="detail-section-title">${icon("history")} 正式版本链 <span class="subtle tiny">${versions.length}个版本</span></h3>${
        versions.length
          ? `<div class="version-chain">${versions
              .map(function (v) {
                return `<div class="version ${v.number === b.revision ? "current" : ""}"><div class="row between"><strong>v${v.number} ${v.number === b.revision ? "当前生效" : "历史版本"}</strong>${v.number === b.revision ? '<span class="pill green">已批准</span>' : ""}</div><p>${h(fullRange(v))}</p><p>${h(short(v.by))}确认 · 历史版本保留，可向前追溯</p></div>`;
              })
              .join("")}</div>`
          : '<p class="small-text subtle">请求尚未确认，还没有正式活动版本。</p>'
      }<p class="form-hint">正式版本只在批准后新增，修改申请不会覆盖现有约定。</p>`,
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
      `<div class="row between">${avatar(p.from, "big")}${badge(p.status === "pending" ? "pending" : p.status)}</div><div class="detail-line"><span>申请原因</span><span>${h(p.reason || "没有补充说明")}</span></div><div class="detail-line"><span>原正式版本</span><span>v${p.base} · ${h(fullRange(b))}</span></div>${p.kind === "change" ? `<div class="proposal-compare"><div><small>当前生效</small><strong>${h(rangeLabel(b))}</strong></div>${icon("arrow")}<div><small>申请改为</small><strong>${h(rangeLabel(p))}</strong><p class="no-margin">${h(dateLabel(p.start))}</p></div></div>` : '<div class="notice amber">只是提交申请不会取消预约，也不会释放双方的时间。</div>'}<div class="lock-note" style="margin-top:20px">${icon("history")}${p.kind === "change" ? "同意后重新检查双方时间，再生成下一正式版本；旧版本保留。" : "同意后才真正取消并释放占用；活动开始后不能再取消。"}</div><div data-form-error></div><p class="form-hint">${recipient ? "由你决定是否同意，原约定不会被对方单方面覆盖。" : p.status === "pending" ? `等待${h(name(p.to))}回应。对方回应后，你会收到站内和邮件通知。` : "本次申请已经处理完成。"}</p>`,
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
        )}</select></div><div class="field"><label for="booking-title">一起做点什么</label><input id="booking-title" name="title" placeholder="吃顿饭、逛个展，或者只是见见面" required></div>${rangeFields(day || defaultRange().day, time || defaultRange().time, 1)}<div class="field"><label for="booking-place">地点 <span class="subtle">· 可选</span></label><input id="booking-place" name="place" placeholder="也可以之后再商量"></div><div class="field"><label for="booking-notes">想和TA说的话 <span class="subtle">· 可选</span></label><textarea id="booking-notes" name="notes" placeholder="留一句让人期待的话。"></textarea></div><div class="lock-note">${icon("info")}待确认请求可以重叠，不会提前占用双方时间。</div><div data-form-error></div></form>`,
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
      `<form id="self-form" data-form="self"><div class="field"><label for="self-title">活动名称</label><input id="self-title" name="title" placeholder="想做一点什么？" required></div>${rangeFields(day || defaultRange().day, time || defaultRange().time, 1)}<div class="field"><label for="self-place">地点 · 可选</label><input id="self-place" name="place" placeholder="一个让你自在的地方"></div><div class="field"><label for="self-notes">私人备注 · 可选</label><textarea id="self-notes" name="notes" placeholder="只向获授权的人展示。"></textarea></div>${permissionFields({ detailUsers: [], publishName: prefs.visibility === "public-name", publicName: "" })}<div data-form-error></div></form>`,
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
      `<form id="proposal-form" data-form="proposal" data-id="${b.id}" data-kind="${kind}"><div class="notice ${kind === "cancel" ? "amber" : "green"}" style="margin-bottom:20px">当前正式版本 v${b.revision}<br>${h(fullRange(b))}</div>${kind === "change" ? rangeFields(local.day, local.time, (Date.parse(b.end) - Date.parse(b.start)) / 3600000) : ""}<div class="field"><label for="proposal-reason">和对方说说原因 · 可选</label><textarea id="proposal-reason" name="reason" placeholder="解释一下，彼此都更好安排。"></textarea></div><div class="lock-note">${icon("lock")}${kind === "change" ? "申请会单独保存。对方同意后才生成新正式版本，现在的约定不会改变。" : "对方同意前，原活动仍然占用时间。活动开始或过去后不能取消。"}</div><p class="form-hint">每次只处理一条申请。对方同意之前，当前正式版本继续生效。</p><div data-form-error></div></form>`,
      button("再想想", "close") +
        `<button type="submit" form="proposal-form" class="button ${kind === "cancel" ? "danger" : "primary"}">${kind === "change" ? "发送修改申请" : "发送取消申请"}</button>`,
    );
    updateRangePreview(dialog.querySelector("form"));
  }
  function openAvailability() {
    const day = M.addDays(today(), 1);
    showDialog(
      "哪些时间，愿意留给朋友？",
      "这里只修改所选日期，优先于偏好设置中的默认时间。",
      `<form id="availability-form" data-form="availability"><div class="field"><label for="open-day">日期 · ${h(zoneLabel())}时区</label><input id="open-day" type="date" name="day" value="${day}" required></div><div class="availability-hours">${hoursFields("open", "09:00", "21:00")}</div><label class="checkbox-row availability-closed"><input type="checkbox" name="dayClosed">当天不开放预约时间</label><p class="form-hint">保存后替换当天的开放时间，已有活动仍然占用时间。</p><div data-form-error></div></form>`,
      button("取消", "close") +
        '<button type="submit" form="availability-form" class="button primary">保存当天设置</button>',
    );
    loadDateAvailability(dialog.querySelector("form"));
  }
  function hoursFields(prefix, start, end) {
    return `<div class="field">
      <label for="${prefix}-start">开放开始</label>
      <input id="${prefix}-start" class="availability-time" type="text" name="${prefix === "default" ? "defaultStart" : "start"}" value="${h(start)}" pattern="([01][0-9]|2[0-3]):[0-5][0-9]" placeholder="09:00" maxlength="5" aria-describedby="${prefix}-time-hint" required>
    </div><span class="availability-separator" aria-hidden="true">—</span><div class="field">
      <label for="${prefix}-end">开放结束</label>
      <input id="${prefix}-end" class="availability-time" type="text" name="${prefix === "default" ? "defaultEnd" : "end"}" value="${h(end)}" pattern="([01][0-9]|2[0-3]):[0-5][0-9]|24:00" placeholder="21:00" maxlength="5" aria-describedby="${prefix}-time-hint" required>
    </div><p class="availability-hint availability-format" id="${prefix}-time-hint">24 小时制，例如 09:00–21:00；结束时间可填 24:00。</p>`;
  }
  function loadDateAvailability(form) {
    if (!form) return;
    const prefs = state.preferences[state.viewer] || {};
    const rule = (prefs.dateOverrides || []).find((r) => r.day === form.elements.day.value);
    form.elements.dayClosed.checked = rule ? rule.mode === "closed" : prefs.defaultAvailability?.enabled === false;
    const hours = rule && rule.mode === "custom" ? rule : prefs.defaultAvailability;
    form.elements.start.value = hours ? hours.start : "09:00";
    form.elements.end.value = hours ? hours.end : "21:00";
  }
  function openInvite() {
    showDialog(
      "把朋友，请进你的日常。",
      "对方接受之前，你们还不是好友。",
      `<form id="invite-form" data-form="invite"><div class="field"><label for="invite-email">好友的邮箱</label><input type="email" id="invite-email" name="email" placeholder="you@example.com" maxlength="254" required><small>好友需要先注册DateMe，再通过这个邮箱接收你的邀请。</small></div><div class="lock-note">${icon("users")}邀请接受后，双方都能查看彼此忙闲和发起预约；每条活动的详情仍按自己的权限设置。</div><div data-form-error></div></form>`,
      button("取消", "close") +
        '<button type="submit" form="invite-form" class="button primary">发送好友邀请</button>',
    );
  }
  function searchDialog() {
    showDialog(
      "找一位朋友，或一个约定。",
      "搜索你的好友与参与的预约。",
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
  async function mutate(path, payload, message, after) {
    if (ui.busy) return;
    setBusy(true);
    ui.dirty = false;
    try {
      await API.post(path, payload);
      if (after) after();
      await refresh(false);
      closeDialog();
      render();
      if (message && state.viewer) toast(message);
    } catch (error) {
      await handleFailure(error);
    } finally {
      setBusy(false);
    }
  }
  async function handleAction(event) {
    const target = event.target.closest("[data-action]");
    if (!target) return;
    event.preventDefault();
    if (target.disabled || ui.busy) return;
    const action = target.dataset.action,
      id = target.dataset.id;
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
        await changeWeek(M.addDays(ui.week, -7));
        break;
      case "week-next":
        await changeWeek(M.addDays(ui.week, 7));
        break;
      case "today":
        await changeWeek(M.weekFor(today()));
        break;
      case "choose-day":
        await changeWeek(M.weekFor(id));
        break;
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
        await mutate(
          "/api/bookings/reply",
          { id, accept: true },
          "预约已确认，双方时间已占用；冲突请求已失效。",
        );
        break;
      case "reject-booking":
        await mutate(
          "/api/bookings/reply",
          { id, accept: false },
          "已拒绝预约，双方会收到通知。",
        );
        break;
      case "withdraw":
        await mutate("/api/bookings/withdraw", { id }, "预约请求已撤回。");
        break;
      case "new-proposal":
        openProposalForm(id, "change");
        break;
      case "new-cancel":
        openProposalForm(id, "cancel");
        break;
      case "approve-proposal":
        await mutate(
          "/api/proposals/reply",
          { id, accept: true },
          "已同意申请，正式约定与时间占用已更新。",
        );
        break;
      case "reject-proposal":
        await mutate(
          "/api/proposals/reply",
          { id, accept: false },
          "未同意本次申请，原约定保持不变。",
        );
        break;
      case "invite":
        openInvite();
        break;
      case "accept-invite":
        await mutate(
          "/api/friends/reply",
          { id, accept: true },
          "已经成为好友，双方现在都能查看忙闲并预约。",
        );
        break;
      case "reject-invite":
        await mutate(
          "/api/friends/reply",
          { id, accept: false },
          "已暂不接受这次好友邀请。",
        );
        break;
      case "read-all":
        await mutate(
          "/api/notifications/read",
          { all: true },
          "站内消息已标为已读。",
        );
        break;
      case "retry-mail":
        await mutate(
          "/api/notifications/retry",
          { id },
          "邮件已加入重试队列。",
        );
        break;
      case "message-booking": {
        const n = state.notifications.find(function (x) {
          return x.id === id;
        });
        if (n && n.booking)
          await mutate("/api/notifications/read", { id }, "", function () {
            ui.openBookingAfterRefresh = n.booking;
          });
        if (state.viewer && ui.openBookingAfterRefresh) {
          const booking = ui.openBookingAfterRefresh;
          ui.openBookingAfterRefresh = "";
          openBooking(booking);
        }
        break;
      }
      case "logout":
        await logout();
        break;
      case "auth-mode":
        ui.authMode = id;
        ui.connectionError = "";
        render();
        break;
      case "signup-toggle":
        ui.signup = !ui.signup;
        ui.connectionError = "";
        render();
        break;
      case "send-code":
        await sendCode();
        break;
      case "search":
        searchDialog();
        break;
      case "refresh":
        try {
          await refresh(false);
          toast("日程已刷新。");
        } catch (error) {
          await handleFailure(error);
        }
        break;
    }
  }
  async function handleSubmit(event) {
    const form = event.target.closest("form[data-form]");
    if (!form) return;
    event.preventDefault();
    if (ui.busy) return;
    const data = new FormData(form);
    try {
      switch (form.dataset.form) {
        case "booking": {
          const title = String(data.get("title")).trim();
          if (!title) throw userError("给这次见面写一个名字吧。");
          if (!form.dataset.clientKey)
            form.dataset.clientKey = crypto.randomUUID();
          const payload = Object.assign(rangeFromForm(form), {
            owner: String(data.get("owner")),
            title,
            place: String(data.get("place")).trim(),
            notes: String(data.get("notes")).trim(),
            clientKey: form.dataset.clientKey,
          });
          await mutate(
            "/api/bookings",
            payload,
            "预约请求已提交，等待对方确认。",
            function () {
              ui.bookingTab = "sent";
              ui.view = "bookings";
              location.hash = "bookings";
            },
          );
          break;
        }
        case "self": {
          const title = String(data.get("title")).trim();
          if (!title) throw userError("请填写活动名称。");
          const payload = Object.assign(rangeFromForm(form), {
            title,
            place: String(data.get("place")),
            notes: String(data.get("notes")),
            detailUsers: data.getAll("detailUsers"),
            publishName: data.has("publishName"),
            publicName: String(data.get("publicName")).trim() || title,
          });
          await mutate(
            "/api/activities",
            payload,
            "活动已加入你的日程。",
            function () {
              ui.week = M.weekFor(M.zonedParts(payload.start, zone()).day);
              ui.target = state.viewer;
              ui.view = "calendar";
            },
          );
          break;
        }
        case "visibility":
          await mutate(
            "/api/activities/visibility",
            {
              id: form.dataset.id,
              publishName: data.has("publishName"),
              publicName: String(data.get("publicName")).trim(),
              detailUsers: data.getAll("detailUsers"),
            },
            "活动可见性已更新，预约人的必需权限始终保留。",
          );
          break;
        case "proposal": {
          const payload = {
            booking: form.dataset.id,
            kind: form.dataset.kind,
            reason: String(data.get("reason")).trim(),
          };
          if (payload.kind === "change")
            Object.assign(payload, rangeFromForm(form));
          await mutate(
            "/api/proposals",
            payload,
            "申请已保存，等待对方同意；原约定与时间占用保持不变。",
          );
          break;
        }
        case "availability": {
          const day = String(data.get("day"));
          const mode = data.has("dayClosed") ? "closed" : "custom";
          await mutate(
            "/api/availability",
            { day, mode, start: mode === "custom" ? String(data.get("start")) : "", end: mode === "custom" ? String(data.get("end")) : "" },
            "当天开放设置已保存。",
          );
          break;
        }
        case "invite":
          await mutate(
            "/api/friends/invite",
            { email: String(data.get("email")).trim().toLowerCase() },
            "邀请已发出，等待对方接受。",
            function () {
              ui.friendTab = "invites";
              ui.view = "friends";
              location.hash = "friends";
            },
          );
          break;
        case "settings":
          await mutate(
            "/api/preferences",
            {
              timezone: String(data.get("timezone")),
              visibility: String(data.get("visibility")),
              defaultAvailability: { enabled: !data.has("defaultClosed"), start: String(data.get("defaultStart")), end: String(data.get("defaultEnd")) },
            },
            "偏好已保存，已有活动权限保持不变。",
          );
          break;
        case "auth":
          await submitAuth(form, data);
          break;
      }
    } catch (error) {
      formError(error);
    }
  }

  function userError(message) {
    const error = new Error("input_error");
    error.userMessage = message;
    return error;
  }
  function errorText(code) {
    const messages = {
      invalid_text: "内容过长或不符合要求，请检查后再提交。",
      invalid_time: "请选择有效的未来时间，结束时间需要晚于开始时间。",
      whole_hours_required: "预约时长必须是正整数小时，开始时间可以不是整点。",
      invalid_timezone: "请选择可用的地区与时区。",
      invalid_visibility: "请重新选择活动可见性。",
      cannot_invite_self: "不能邀请自己，请填写朋友的邮箱。",
      friendship_required: "需要先接受好友邀请，才能互相预约。",
      idempotency_conflict:
        "这次内容与先前提交不同。请先刷新确认原结果，再重新填写。",
      state_changed: "记录状态已经变化，请刷新后查看最新结果。",
      mail_not_retryable: "这封邮件当前无需重试，请刷新查看发送状态。",
      csrf_failed: "页面会话已更新，请刷新后重新提交。",
      internal_error: "服务暂时无法完成请求，请稍后再试。",
      unauthenticated: "登录已过期，请重新登录。",
      invalid_credentials: "邮箱或密码不正确。",
      invalid_password: "密码至少10个字符，且不能超过256字节。",
      password_invalid: "密码至少10个字符，且不能超过256字节。",
      invalid_email: "请填写有效的邮箱地址。",
      invalid_name: "请填写有效的昵称。",
      email_exists: "这个邮箱已注册，可以直接登录。",
      account_exists: "这个邮箱已注册，可以直接登录。",
      user_not_found: "还没有找到这个邮箱对应的账号，请让朋友先注册。",
      invalid_code: "验证码不正确或已失效，请检查邮箱或重新获取。",
      code_invalid: "验证码不正确或已失效，请检查邮箱或重新获取。",
      verification_invalid: "验证码不正确或已失效，请重新获取。",
      code_expired: "验证码已经过期，请重新获取。",
      code_consumed: "验证码已被使用，请重新获取。",
      rate_limited: "操作有点频繁，请稍后再试。",
      too_many_requests: "操作有点频繁，请稍后再试。",
      forbidden: "你没有执行这项操作的权限。",
      not_found: "这条记录不存在，或你没有访问权限。",
      csrf_invalid: "页面会话已更新，请刷新后重新提交。",
      invalid_csrf: "页面会话已更新，请刷新后重新提交。",
      invalid_request: "请检查填写的内容后再试。",
      schedule_conflict: "你或对方在这个时段已有活动，请重新选择。",
      time_conflict: "你或对方在这个时段已有活动，请重新选择。",
      not_available: "对方未开放完整的这个时段，请换一个时间。",
      not_friends: "需要先接受好友邀请，才能互相预约。",
      already_friends: "你们已经是好友了。",
      invitation_pending: "你们之间已有待确认邀请，请先处理现有邀请。",
      proposal_pending: "这条预约已有待处理申请，请先处理现有申请。",
      stale_version: "原预约已经更新，请基于最新版本重新申请。",
      invalid_state: "记录状态已经变化，请刷新后查看最新结果。",
      activity_started: "活动已经开始或已过去，不能再取消或改期。",
      past_time: "请选择尚未开始的时间。",
      invalid_range: "结束时间必须晚于开始时间，预约时长须为正整数小时。",
      invalid_duration: "预约时长需要是正整数小时，开始时间可以不是整点。",
      invalid_local_time: "该地区不存在这个当地时间，请换一个时间。",
      ambiguous_local_time:
        "这个当地时间存在夏令时歧义，请选择一个明确的时间。",
      duplicate_request: "你已提交过相同预约，请刷新查看原请求。",
      invalid_client_key: "提交标识已失效，请刷新后重新填写。",
      mail_not_failed: "这封邮件当前无需重试，请刷新查看发送状态。",
      network_error: "连接暂时中断。请先刷新查看最新结果，再安全重试。",
      invalid_response: "服务暂时无法响应，请稍后重试。",
      request_failed: "请求没有完成，请稍后再试。",
    };
    const aliases = {
      invalid_text: "invalid_request",
      invalid_time: "invalid_range",
      whole_hours_required: "invalid_duration",
      invalid_timezone: "invalid_request",
      invalid_visibility: "invalid_request",
      cannot_invite_self: "invalid_request",
      friendship_required: "not_friends",
      idempotency_conflict: "invalid_client_key",
      state_changed: "invalid_state",
      mail_not_retryable: "mail_not_failed",
      csrf_failed: "csrf_invalid",
      internal_error: "request_failed",
    };
    return (
      messages[code] ||
      messages[aliases[code]] ||
      "暂时无法完成这项操作，请刷新后再试。"
    );
  }
  function today() {
    return M.zonedParts(M.NOW, zone()).day;
  }
  function defaultRange() {
    return M.zonedParts(
      new Date(
        Math.ceil((Date.parse(M.NOW) + 60000) / 1800000) * 1800000,
      ).toISOString(),
      zone(),
    );
  }
  function greeting() {
    const hour = M.zonedParts(M.NOW, zone()).hour;
    if (hour < 12) return "早上好";
    if (hour < 18) return "下午好";
    return "晚上好";
  }
  function timestamp(instant) {
    if (!Number.isFinite(Date.parse(instant))) return "";
    return new Intl.DateTimeFormat("zh-CN", {
      timeZone: zone(),
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
    }).format(new Date(instant));
  }
  function setBusy(value) {
    ui.busy = value;
    document.body.dataset.busy = String(value);
    for (const button of document.querySelectorAll('button[type="submit"]'))
      button.disabled = value;
    for (const form of document.querySelectorAll("form"))
      form.setAttribute("aria-busy", String(value));
    updateCodeButton();
  }
  function clearSession() {
    refreshSequence += 1;
    closeDialog();
    dialog.replaceChildren();
    Object.assign(state, {
      viewer: "",
      people: [],
      friendships: [],
      bookings: [],
      calendars: {},
      availability: [],
      invites: [],
      proposals: [],
      preferences: {},
      notifications: [],
      csrf: "",
    });
    API.setCSRF("");
    ui.view = "auth";
    ui.target = "";
    ui.week = "";
    ui.dirty = false;
    location.hash = "auth";
    render();
  }
  async function refresh(resetWeek, quiet) {
    const sequence = ++refreshSequence;
    try {
      const fresh = await API.state(resetWeek ? "" : ui.week);
      if (sequence !== refreshSequence) return;
      for (const key of [
        "people",
        "friendships",
        "bookings",
        "availability",
        "invites",
        "proposals",
        "notifications",
      ])
        fresh[key] = Array.isArray(fresh[key]) ? fresh[key] : [];
      fresh.calendars = fresh.calendars || {};
      fresh.preferences = fresh.preferences || {};
      Object.assign(state, fresh);
      M.setClock(fresh.now);
      API.setCSRF(fresh.csrf);
      if (resetWeek || !ui.week) ui.week = M.weekFor(today());
      if (
        !ui.target ||
        (ui.target !== state.viewer &&
          !M.areFriends(state, state.viewer, ui.target))
      )
        ui.target = state.viewer;
      if (ui.view === "auth") ui.view = "calendar";
      ui.connectionError = "";
      render();
    } catch (error) {
      if (sequence !== refreshSequence) return;
      if (error.code === "unauthenticated") {
        clearSession();
        return;
      }
      if (quiet) return;
      throw error;
    } finally {
      app.setAttribute("aria-busy", "false");
    }
  }
  async function changeWeek(week) {
    const previous = ui.week;
    ui.week = week;
    try {
      await refresh(false);
    } catch (error) {
      ui.week = previous;
      await handleFailure(error);
    }
  }
  async function handleFailure(error) {
    if (error.code === "unauthenticated") {
      clearSession();
      toast(errorText(error.code));
      return;
    }
    formError(error);
  }
  async function sendCode() {
    const emailInput = app.querySelector("#auth-email");
    if (!emailInput || !emailInput.reportValidity()) return;
    const email = emailInput.value.trim().toLowerCase(),
      purpose = ui.signup ? "register" : "login";
    const previous = ui.challenges[purpose];
    if (
      previous &&
      previous.email === email &&
      Date.now() - previous.sentAt < 60000
    )
      return;
    setBusy(true);
    try {
      const result = await API.post("/api/auth/code", { email, purpose });
      ui.authEmail = email;
      ui.challenges[purpose] = {
        id: result.challenge,
        email,
        sentAt: Date.now(),
      };
      const hint = app.querySelector("#code-feedback");
      if (hint)
        hint.textContent = "验证码已提交发送，请查看邮箱；10分钟内有效。";
      toast("验证码已提交发送，请查看邮箱。");
    } catch (error) {
      formError(error);
    } finally {
      setBusy(false);
    }
  }
  function updateCodeButton() {
    const button = app.querySelector('[data-action="send-code"]');
    if (!button) return;
    const entry = ui.challenges[ui.signup ? "register" : "login"];
    const email = (app.querySelector("#auth-email")?.value || ui.authEmail)
      .trim()
      .toLowerCase();
    const seconds =
      entry && entry.email === email
        ? Math.max(0, 60 - Math.floor((Date.now() - entry.sentAt) / 1000))
        : 0;
    button.disabled = ui.busy || seconds > 0;
    button.textContent = seconds ? `${seconds}秒后重发` : "获取验证码";
  }
  async function submitAuth(form, data) {
    const email = String(data.get("email")).trim().toLowerCase();
    const payload = { email };
    let endpoint = "/api/auth/password";
    if (ui.signup || ui.authMode === "password") {
      const password = String(data.get("password"));
      if (
        Array.from(password).length < 10 ||
        new TextEncoder().encode(password).length > 256
      )
        throw userError("密码至少10个字符，且不能超过256字节。");
      payload.password = password;
    }
    if (ui.signup || ui.authMode === "code") {
      const entry = ui.challenges[ui.signup ? "register" : "login"];
      if (!entry || entry.email !== email)
        throw userError("请先获取这个邮箱对应的验证码。");
      payload.challenge = entry.id;
      payload.code = String(data.get("code"));
      endpoint = ui.signup ? "/api/auth/register" : "/api/auth/verify";
    }
    if (ui.signup) {
      payload.name = String(data.get("name")).trim();
      if (!payload.name) throw userError("请填写昵称。");
    }
    setBusy(true);
    refreshSequence += 1;
    try {
      await API.post(endpoint, payload);
      ui.authEmail = email;
      ui.connectionError = "";
      ui.signup = false;
      ui.view = "calendar";
      ui.week = "";
      ui.target = "";
      ui.dirty = false;
      await refresh(true);
      if (!state.viewer)
        throw userError("登录会话未能建立，请检查浏览器Cookie设置后重试。");
      location.hash = "calendar";
      toast("欢迎回来，开始安排下一次见面吧。");
    } catch (error) {
      formError(error);
    } finally {
      setBusy(false);
    }
  }
  async function logout() {
    setBusy(true);
    try {
      await API.post("/api/auth/logout", {});
      clearSession();
    } catch (error) {
      await handleFailure(error);
    } finally {
      setBusy(false);
    }
  }
  document.addEventListener("click", handleAction);
  document.addEventListener("submit", handleSubmit);
  document.addEventListener("change", function (event) {
    if (event.target.id === "open-day") loadDateAvailability(event.target.closest("form"));
    if (event.target.id === "booking-filter") {
      ui.bookingFilter = event.target.value;
      render();
    } else {
      if (event.target.closest("form")) ui.dirty = true;
      updateRangePreview(event.target.closest("form"));
    }
  });
  document.addEventListener("input", function (event) {
    if (event.target.id === "search-input") updateSearch(event.target.value);
    else {
      if (event.target.id === "auth-email") {
        ui.authEmail = event.target.value;
        updateCodeButton();
      }
      if (event.target.closest("form")) ui.dirty = true;
      updateRangePreview(event.target.closest("form"));
    }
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
  dialog.addEventListener("cancel", function (event) {
    if (ui.busy) event.preventDefault();
  });
  window.addEventListener("hashchange", function () {
    if (ui.busy) return;
    const requested = location.hash.slice(1);
    ui.view = state.viewer ? requested || "calendar" : "auth";
    render();
  });
  setInterval(updateCodeButton, 1000);
  setInterval(function () {
    if (
      state.viewer &&
      !ui.busy &&
      !ui.dirty &&
      !dialog.open &&
      !document.hidden
    )
      refresh(false, true);
  }, 30000);
  return {
    start: async function () {
      render();
      try {
        await refresh(true);
      } catch (error) {
        ui.connectionError = errorText(error.code);
        render();
      }
    },
    refresh,
  };
};
