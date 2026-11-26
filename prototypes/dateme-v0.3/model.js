/* DateMe v0.3 design prototype. Every identity and record below is fictitious. */
(function (root) {
  "use strict";
  const NOW = "2026-11-26T00:00:00.000Z";
  const ZONES = [
    { id: "Asia/Shanghai", label: "中国 · 上海", short: "上海" },
    { id: "Asia/Kuala_Lumpur", label: "马来西亚 · 吉隆坡", short: "吉隆坡" },
    { id: "Asia/Tokyo", label: "日本 · 东京", short: "东京" },
    { id: "Europe/London", label: "英国 · 伦敦", short: "伦敦" },
  ];
  function iso(date, time) {
    return new Date(`${date}T${time}:00+08:00`).toISOString();
  }
  function snapshot(booking, number, by) {
    return {
      number,
      start: booking.start,
      end: booking.end,
      title: booking.title,
      by,
      at: NOW,
    };
  }
  function seed() {
    const people = [
      {
        id: "an",
        name: "林予安",
        short: "予安",
        letter: "安",
        email: "an@example.test",
        region: "杭州",
        color: "",
        timezone: "Asia/Shanghai",
      },
      {
        id: "xia",
        name: "陈知夏",
        short: "知夏",
        letter: "夏",
        email: "xia@example.test",
        region: "上海",
        color: "lilac",
        timezone: "Asia/Shanghai",
      },
      {
        id: "chuan",
        name: "顾川",
        short: "顾川",
        letter: "川",
        email: "chuan@example.test",
        region: "东京",
        color: "peach",
        timezone: "Asia/Tokyo",
      },
      {
        id: "zhou",
        name: "周望",
        short: "周望",
        letter: "望",
        email: "zhou@example.test",
        region: "吉隆坡",
        color: "blue",
        timezone: "Asia/Kuala_Lumpur",
      },
      {
        id: "wen",
        name: "许闻溪",
        short: "闻溪",
        letter: "溪",
        email: "wen@example.test",
        region: "杭州",
        color: "rose",
        timezone: "Asia/Shanghai",
      },
    ];
    const bookings = [
      {
        id: "b-gallery",
        owner: "xia",
        requester: "an",
        title: "一起去看新展",
        publicName: "周末看展",
        publishName: true,
        start: iso("2026-11-27", "14:30"),
        end: iso("2026-11-27", "16:30"),
        place: "西岸美术馆 · 一楼入口",
        notes: "带上相机，看完展找一家附近的小店。",
        status: "confirmed",
        revision: 2,
        detailUsers: ["an"],
        versions: [],
      },
      {
        id: "b-walk",
        owner: "an",
        requester: "xia",
        title: "午间散步，聊聊近况",
        publicName: "",
        publishName: false,
        start: iso("2026-11-26", "10:30"),
        end: iso("2026-11-26", "11:30"),
        place: "运河边 · 石桥口",
        notes: "最近天气很好，一起出去走走吧。",
        status: "pending",
        revision: 0,
        detailUsers: [],
        versions: [],
      },
      {
        id: "b-book",
        owner: "an",
        requester: "zhou",
        title: "带本书来交换",
        publicName: "",
        publishName: false,
        start: iso("2026-11-26", "10:30"),
        end: iso("2026-11-26", "11:30"),
        place: "书店咖啡区",
        notes: "我带一本上周读完的小说。",
        status: "pending",
        revision: 0,
        detailUsers: [],
        versions: [],
      },
      {
        id: "b-coffee",
        owner: "chuan",
        requester: "an",
        title: "喝杯咖啡再出发",
        publicName: "",
        publishName: false,
        start: iso("2026-11-26", "10:30"),
        end: iso("2026-11-26", "11:30"),
        place: "街角咖啡馆",
        notes: "和另外两条待确认请求重叠，用来体验跨角色冲突。",
        status: "pending",
        revision: 0,
        detailUsers: [],
        versions: [],
      },
      {
        id: "b-hike",
        owner: "an",
        requester: "zhou",
        title: "周末一起去山里",
        publicName: "去山里走走",
        publishName: true,
        start: iso("2026-11-28", "10:30"),
        end: iso("2026-11-28", "12:30"),
        place: "植物园北门",
        notes: "带好水，轻装出行。",
        status: "confirmed",
        revision: 1,
        detailUsers: ["zhou"],
        versions: [],
      },
      {
        id: "b-past",
        owner: "an",
        requester: "zhou",
        title: "把上次没聊完的话聊完",
        publicName: "老朋友见面",
        publishName: true,
        start: iso("2026-11-25", "15:30"),
        end: iso("2026-11-25", "17:30"),
        place: "日常咖啡",
        notes: "过去的活动，仅供回看。",
        status: "confirmed",
        revision: 1,
        detailUsers: ["zhou"],
        versions: [],
      },
    ];
    for (const booking of bookings.filter(function (b) {
      return b.status === "confirmed";
    })) {
      booking.versions = [snapshot(booking, booking.revision, booking.owner)];
    }
    bookings[0].versions.unshift({
      number: 1,
      start: iso("2026-11-27", "13:30"),
      end: iso("2026-11-27", "15:30"),
      title: bookings[0].title,
      by: "an",
      at: "2026-11-24T04:00:00.000Z",
    });
    const selfActivities = [
      {
        id: "s-focus",
        owner: "an",
        title: "留一点专注时间",
        publicName: "专注时间",
        publishName: false,
        start: iso("2026-11-26", "08:00"),
        end: iso("2026-11-26", "09:30"),
        place: "家里的小书桌",
        notes: "把手机调成静音。",
        detailUsers: [],
      },
      {
        id: "s-read",
        owner: "an",
        title: "读书，慢慢来",
        publicName: "读书时间",
        publishName: true,
        start: iso("2026-11-24", "10:00"),
        end: iso("2026-11-24", "12:00"),
        place: "图书馆",
        notes: "给自己留白。",
        detailUsers: [],
      },
      {
        id: "s-market",
        owner: "an",
        title: "逛花市",
        publicName: "逛花市",
        publishName: true,
        start: iso("2026-11-29", "09:30"),
        end: iso("2026-11-29", "11:30"),
        place: "城南花市",
        notes: "买一束当季的花。",
        detailUsers: ["xia"],
      },
      {
        id: "s-tea",
        owner: "xia",
        title: "和顾川喝茶",
        publicName: "",
        publishName: false,
        start: iso("2026-11-27", "09:00"),
        end: iso("2026-11-27", "14:00"),
        place: "青山茶室 · 靠窗的位置",
        notes: "这条是知夏自己添加的活动，没有预约人，详情仅顾川可见。",
        detailUsers: ["chuan"],
      },
      {
        id: "s-design",
        owner: "xia",
        title: "安静画一会儿",
        publicName: "画画",
        publishName: true,
        start: iso("2026-11-24", "14:00"),
        end: iso("2026-11-24", "16:00"),
        place: "画室",
        notes: "不打扰的小小角落。",
        detailUsers: [],
      },
      {
        id: "s-run",
        owner: "zhou",
        title: "清晨跑步",
        publicName: "跑步",
        publishName: true,
        start: iso("2026-11-27", "09:30"),
        end: iso("2026-11-27", "10:30"),
        place: "湖边绿道",
        notes: "轻松跑。",
        detailUsers: [],
      },
    ];
    const availability = [];
    for (const person of people) {
      for (let i = 0; i < 7; i++) {
        const day = addDays("2026-11-23", i);
        availability.push({
          owner: person.id,
          day,
          start: iso(day, "09:00"),
          end: iso(day, "21:00"),
        });
      }
    }
    return {
      format: 3,
      viewer: "an",
      people,
      bookings,
      selfActivities,
      availability,
      friendships: [
        ["an", "xia"],
        ["an", "zhou"],
        ["an", "chuan"],
        ["xia", "chuan"],
      ],
      invites: [{ id: "i-wen", from: "wen", to: "an", status: "pending" }],
      proposals: [
        {
          id: "p-change",
          booking: "b-gallery",
          kind: "change",
          from: "xia",
          to: "an",
          status: "pending",
          base: 2,
          start: iso("2026-11-27", "16:30"),
          end: iso("2026-11-27", "18:30"),
          reason: "下午临时有点事情，可以晚两个小时见面吗？",
        },
        {
          id: "p-cancel",
          booking: "b-hike",
          kind: "cancel",
          from: "an",
          to: "zhou",
          status: "pending",
          base: 1,
          reason: "周末家里临时有事，想和你商量取消这次徒步。",
        },
      ],
      preferences: {},
      notifications: [
        {
          id: "n1",
          to: "an",
          title: "知夏发来了新的预约",
          body: "午间散步，聊聊近况 · 11月26日 10:30",
          booking: "b-walk",
          read: false,
          email: "sent",
          at: "08:00",
        },
        {
          id: "n2",
          to: "an",
          title: "看展的时间已经约好了",
          body: "11月27日的约定已确认，双方时间已占用。",
          booking: "b-gallery",
          read: false,
          email: "failed",
          at: "昨天",
        },
        {
          id: "n3",
          to: "an",
          title: "知夏想调整看展时间",
          body: "修改申请已保存，原约定在你同意前保持不变。",
          booking: "b-gallery",
          read: false,
          email: "sent",
          at: "昨天",
        },
        {
          id: "n4",
          to: "zhou",
          title: "予安想取消周末的徒步",
          body: "取消申请等待你的决定，原时段仍保持占用。",
          booking: "b-hike",
          read: false,
          email: "sent",
          at: "昨天",
        },
      ],
    };
  }
  function addDays(day, count) {
    const date = new Date(`${day}T12:00:00Z`);
    date.setUTCDate(date.getUTCDate() + count);
    return date.toISOString().slice(0, 10);
  }
  function person(state, id) {
    return state.people.find(function (p) {
      return p.id === id;
    });
  }
  function friends(state, id) {
    return state.people.filter(function (p) {
      return state.friendships.some(function (pair) {
        return pair.includes(id) && pair.includes(p.id) && p.id !== id;
      });
    });
  }
  function areFriends(state, a, b) {
    return friends(state, a).some(function (p) {
      return p.id === b;
    });
  }
  function allActivities(state) {
    return state.selfActivities.concat(
      state.bookings
        .filter(function (b) {
          return b.status === "confirmed";
        })
        .map(function (b) {
          return Object.assign({}, b, {
            bookingId: b.id,
            id: `activity-${b.id}`,
          });
        }),
    );
  }
  function forCalendar(state, id) {
    return allActivities(state).filter(function (a) {
      return a.owner === id || a.requester === id;
    });
  }
  function canRead(activity, viewer) {
    return (
      activity.owner === viewer ||
      activity.requester === viewer ||
      activity.detailUsers.includes(viewer)
    );
  }
  function projectActivity(activity, viewer) {
    if (canRead(activity, viewer))
      return Object.assign({}, activity, { readable: true });
    return {
      id: activity.id,
      start: activity.start,
      end: activity.end,
      owner: activity.owner,
      requester: undefined,
      bookingId: undefined,
      title: activity.publishName
        ? activity.publicName || activity.title
        : "忙碌",
      publishName: activity.publishName,
      readable: false,
    };
  }
  function overlaps(a, b) {
    return (
      Date.parse(a.start) < Date.parse(b.end) &&
      Date.parse(b.start) < Date.parse(a.end)
    );
  }
  function conflict(state, participants, range, ignoreId) {
    return allActivities(state).some(function (a) {
      return (
        (!ignoreId || a.bookingId !== ignoreId) &&
        (participants.includes(a.owner) ||
          participants.includes(a.requester)) &&
        overlaps(a, range)
      );
    });
  }
  function isOpen(state, owner, range) {
    return state.availability.some(function (a) {
      return (
        a.owner === owner &&
        Date.parse(a.start) <= Date.parse(range.start) &&
        Date.parse(a.end) >= Date.parse(range.end)
      );
    });
  }
  function validBookingRange(range) {
    const hours = (Date.parse(range.end) - Date.parse(range.start)) / 3600000;
    if (Date.parse(range.start) <= Date.parse(NOW))
      throw new Error("请选择演示时间之后的预约时段。");
    if (!Number.isInteger(hours) || hours < 1)
      throw new Error("预约时长需要是正整数小时，开始时间可以不是整点。");
  }
  function available(state, owner, requester, range, ignoreId) {
    validBookingRange(range);
    if (!areFriends(state, owner, requester))
      throw new Error("需要先接受好友邀请，才能互相预约。");
    if (!isOpen(state, owner, range))
      throw new Error("对方没有开放完整的这个时段，请换一个时间。");
    if (conflict(state, [owner, requester], range, ignoreId))
      throw new Error("你或对方在这个时段已有活动，请重新选择。");
  }
  function uid(prefix) {
    return `${prefix}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`;
  }
  function notify(state, booking, title, body) {
    for (const to of new Set([booking.owner, booking.requester]))
      state.notifications.unshift({
        id: uid("n"),
        to,
        title,
        body,
        booking: booking.id,
        read: false,
        email: "sent",
        at: "刚刚",
      });
  }
  function expireConflicts(state, booking) {
    for (const other of state.bookings) {
      if (other.status !== "pending" || other.id === booking.id) continue;
      if (
        [booking.owner, booking.requester].some(function (id) {
          return [other.owner, other.requester].includes(id);
        }) &&
        overlaps(booking, other)
      ) {
        other.status = "expired";
        other.reason = "参与者的时间已被另一条确认预约占用";
        notify(state, other, "预约请求已失效", other.reason);
      }
    }
  }
  function createBooking(state, data) {
    available(state, data.owner, data.requester, data);
    const booking = Object.assign(
      {
        id: uid("b"),
        status: "pending",
        revision: 0,
        versions: [],
        detailUsers: [],
        publishName: false,
        publicName: "",
      },
      data,
    );
    state.bookings.unshift(booking);
    notify(
      state,
      booking,
      "新的预约请求已提交",
      `${booking.title} · 等待主人确认，暂不占用时间。`,
    );
    return booking;
  }
  function replyBooking(state, id, viewer, accept) {
    const b = state.bookings.find(function (x) {
      return x.id === id;
    });
    if (!b || b.owner !== viewer || b.status !== "pending")
      throw new Error("这条请求已经变化，或不由你处理。");
    if (accept) {
      available(state, b.owner, b.requester, b);
      b.status = "confirmed";
      b.revision = 1;
      b.versions = [snapshot(b, 1, viewer)];
      b.detailUsers = [b.requester];
      expireConflicts(state, b);
    } else b.status = "rejected";
    notify(
      state,
      b,
      accept ? "预约已确认" : "预约已拒绝",
      `${b.title} · ${accept ? "双方时间已占用。" : "这次先不见面，下次再约。"}`,
    );
  }
  function withdraw(state, id, viewer) {
    const b = state.bookings.find(function (x) {
      return x.id === id;
    });
    if (!b || b.requester !== viewer || b.status !== "pending")
      throw new Error("只能撤回自己尚待确认的请求。");
    b.status = "withdrawn";
    notify(state, b, "预约请求已撤回", `${b.title} · 发起人已撤回。`);
  }
  function createProposal(state, data, viewer) {
    const b = state.bookings.find(function (x) {
      return x.id === data.booking;
    });
    if (
      !b ||
      ![b.owner, b.requester].includes(viewer) ||
      b.status !== "confirmed"
    )
      throw new Error("此原型只演示已确认预约的修改与取消审批。");
    if (Date.parse(b.start) <= Date.parse(NOW))
      throw new Error("正在进行或已经过去的活动不能发起取消或改期演示。");
    if (
      state.proposals.some(function (p) {
        return p.booking === b.id && p.status === "pending";
      })
    )
      throw new Error("这条预约已有待处理申请，请先处理现有申请。");
    if (data.kind === "change")
      available(state, b.owner, b.requester, data, b.id);
    const proposal = Object.assign({}, data, {
      id: uid("p"),
      from: viewer,
      to: b.owner === viewer ? b.requester : b.owner,
      base: b.revision,
      status: "pending",
    });
    state.proposals.unshift(proposal);
    // Approval-related notification coverage is an explicitly marked prototype assumption.
    notify(
      state,
      b,
      data.kind === "change" ? "收到一条改期申请" : "收到一条取消申请",
      "申请已在原型中保存；正式约定与当前占用保持不变。",
    );
  }
  function replyProposal(state, id, viewer, accept) {
    const p = state.proposals.find(function (x) {
      return x.id === id;
    });
    if (!p || p.to !== viewer || p.status !== "pending")
      throw new Error("这条申请不由你处理，或已处理完成。");
    const b = state.bookings.find(function (x) {
      return x.id === p.booking;
    });
    if (!b || b.status !== "confirmed")
      throw new Error("原预约状态已变化，不能继续审批。");
    if (accept) {
      if (Date.parse(b.start) <= Date.parse(NOW))
        throw new Error("活动已经开始，不能批准取消或改期演示。");
      if (p.base !== b.revision)
        throw new Error("原预约已更新，请基于最新版本重新申请。");
      if (p.kind === "change") {
        available(state, b.owner, b.requester, p, b.id);
        b.start = p.start;
        b.end = p.end;
        b.revision += 1;
        b.versions.push(snapshot(b, b.revision, viewer));
        expireConflicts(state, b);
      } else b.status = "cancelled";
    }
    p.status = accept ? "approved" : "rejected";
    notify(
      state,
      b,
      accept
        ? p.kind === "change"
          ? "改期已同意，产生新版本"
          : "取消已同意，时间已释放"
        : "申请未被同意",
      b.title,
    );
  }
  function saveVisibility(state, activityId, viewer, data) {
    const a = activityId.startsWith("activity-")
      ? state.bookings.find(function (b) {
          return b.id === activityId.slice(9);
        })
      : state.selfActivities.find(function (x) {
          return x.id === activityId;
        });
    if (!a || a.owner !== viewer)
      throw new Error("只有日程主人可以设置该活动的可见性。");
    a.publishName = data.publishName;
    a.publicName = data.publicName;
    a.detailUsers = Array.from(
      new Set(data.detailUsers.concat(a.requester ? [a.requester] : [])),
    );
  }
  function replyInvite(state, id, viewer, accept) {
    const invitation = state.invites.find(function (x) {
      return x.id === id;
    });
    if (
      !invitation ||
      invitation.to !== viewer ||
      invitation.status !== "pending"
    )
      throw new Error("邀请已处理，或不是发送给你的。");
    invitation.status = accept ? "accepted" : "rejected";
    if (accept && !areFriends(state, invitation.from, invitation.to))
      state.friendships.push([invitation.from, invitation.to]);
  }
  function zonedParts(instant, timezone) {
    const parts = new Intl.DateTimeFormat("en-CA", {
      timeZone: timezone,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      hourCycle: "h23",
    }).formatToParts(new Date(instant));
    const result = {};
    for (const p of parts) result[p.type] = p.value;
    return {
      day: `${result.year}-${result.month}-${result.day}`,
      time: `${result.hour}:${result.minute}`,
      hour: Number(result.hour) + Number(result.minute) / 60,
    };
  }
  function zonedISO(day, time, timezone) {
    const guess = Date.parse(`${day}T${time}:00Z`);
    let value = guess;
    for (let n = 0; n < 3; n++) {
      const p = zonedParts(value, timezone);
      value += guess - Date.parse(`${p.day}T${p.time}:00Z`);
    }
    const check = zonedParts(value, timezone);
    if (check.day !== day || check.time !== time)
      throw new Error("该地区不存在这个当地时间，请换一个时间。");
    for (const shift of [-3600000, 3600000]) {
      const nearby = zonedParts(value + shift, timezone);
      if (nearby.day === day && nearby.time === time)
        throw new Error("这个当地时间存在夏令时歧义，此原型暂不演示歧义时段。");
    }
    return new Date(value).toISOString();
  }
  const api = {
    NOW,
    ZONES,
    seed,
    iso,
    addDays,
    person,
    friends,
    areFriends,
    allActivities,
    forCalendar,
    canRead,
    projectActivity,
    overlaps,
    conflict,
    isOpen,
    available,
    uid,
    notify,
    createBooking,
    replyBooking,
    withdraw,
    createProposal,
    replyProposal,
    saveVisibility,
    replyInvite,
    zonedParts,
    zonedISO,
  };
  root.DateMeModel = api;
  if (typeof module !== "undefined") module.exports = api;
})(globalThis);
