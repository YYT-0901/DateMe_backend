const assert = require("node:assert/strict");
const M = require("./model.js");
let checks = 0;
function test(name, run) {
  run();
  checks++;
  console.log("PASS", name);
}
test("private activity projection returns no hidden title/place/notes/participants", function () {
  const s = M.seed();
  const tea = M.allActivities(s).find(function (a) {
    return a.id === "s-tea";
  });
  const hidden = M.projectActivity(tea, "an");
  assert.equal(hidden.title, "忙碌");
  assert.equal(hidden.place, undefined);
  assert.equal(hidden.notes, undefined);
  assert.equal(hidden.requester, undefined);
  assert.equal(M.projectActivity(tea, "chuan").title, "和顾川喝茶");
});
test("confirm one request invalidates overlapping received AND sent requests", function () {
  const s = M.seed();
  M.replyBooking(s, "b-walk", "an", true);
  assert.equal(
    s.bookings.find(function (b) {
      return b.id === "b-book";
    }).status,
    "expired",
  );
  assert.equal(
    s.bookings.find(function (b) {
      return b.id === "b-coffee";
    }).status,
    "expired",
  );
  assert.equal(
    s.notifications.filter(function (n) {
      return n.booking === "b-walk" && n.title === "预约已确认";
    }).length,
    2,
  );
  assert.throws(function () {
    M.replyBooking(s, "b-book", "an", true);
  });
});
test("overlapping pending requests remain possible and 09:30 is accepted", function () {
  const s = M.seed();
  const data = {
    owner: "xia",
    requester: "an",
    title: "新约定",
    start: M.iso("2026-11-26", "09:30"),
    end: M.iso("2026-11-26", "10:30"),
  };
  M.createBooking(s, data);
  M.createBooking(s, data);
  assert.equal(
    s.bookings.filter(function (b) {
      return b.title === "新约定" && b.status === "pending";
    }).length,
    2,
  );
  assert.throws(function () {
    M.createBooking(s, { ...data, end: M.iso("2026-11-26", "11:00") });
  }, /整数小时/);
});
test("requester visibility cannot be revoked by owner ACL edit", function () {
  const s = M.seed();
  M.saveVisibility(s, "activity-b-gallery", "xia", {
    publishName: true,
    publicName: "看展",
    detailUsers: [],
  });
  const b = s.bookings.find(function (x) {
    return x.id === "b-gallery";
  });
  assert.ok(b.detailUsers.includes("an"));
  assert.throws(function () {
    M.saveVisibility(s, "activity-b-gallery", "an", {
      detailUsers: [],
      publishName: false,
    });
  });
});
test("proposal storage leaves formal version unchanged; approval appends a linked version sequence", function () {
  const s = M.seed();
  const b = s.bookings.find(function (x) {
    return x.id === "b-gallery";
  });
  const start = b.start;
  const oldVersions = JSON.stringify(b.versions);
  const p = s.proposals.find(function (p) {
    return p.id === "p-change";
  });
  assert.equal(b.revision, 2);
  assert.equal(b.start, start);
  M.replyProposal(s, p.id, "an", true);
  assert.equal(b.revision, 3);
  assert.equal(b.start, p.start);
  assert.equal(b.versions.length, 3);
  assert.equal(JSON.stringify(b.versions.slice(0, 2)), oldVersions);
});
test("cancellation request does not release time until counterparty approves", function () {
  const s = M.seed();
  assert.ok(
    M.allActivities(s).some(function (a) {
      return a.bookingId === "b-hike";
    }),
  );
  assert.throws(function () {
    M.replyProposal(s, "p-cancel", "an", true);
  });
  M.replyProposal(s, "p-cancel", "zhou", true);
  assert.ok(
    !M.allActivities(s).some(function (a) {
      return a.bookingId === "b-hike";
    }),
  );
  assert.throws(function () {
    M.createProposal(s, { booking: "b-past", kind: "cancel" }, "an");
  }, /已经过去/);
});
test("invitation requires acceptance and then grants both directions", function () {
  const s = M.seed();
  assert.equal(M.areFriends(s, "an", "wen"), false);
  M.replyInvite(s, "i-wen", "an", true);
  assert.equal(M.areFriends(s, "an", "wen"), true);
  assert.equal(M.areFriends(s, "wen", "an"), true);
});
test("timezone conversion preserves instant and supports a non-hour start", function () {
  const utc = M.zonedISO("2026-11-27", "09:30", "Asia/Shanghai");
  assert.equal(M.zonedParts(utc, "Asia/Tokyo").time, "10:30");
  assert.equal(M.zonedParts(utc, "Europe/London").time, "01:30");
});
test("no arbitrary duration or booking-window cap beyond genuine availability", function () {
  const s = M.seed();
  const start = M.iso("2030-06-01", "09:30");
  const end = new Date(Date.parse(start) + 100 * 3600000).toISOString();
  s.availability.push({ owner: "xia", start, end });
  const b = M.createBooking(s, {
    owner: "xia",
    requester: "an",
    title: "远期长时段演示",
    start,
    end,
  });
  assert.equal(b.status, "pending");
});
test("stale proposal cannot overwrite a newer approved version", function () {
  const s = M.seed();
  s.bookings.find(function (b) {
    return b.id === "b-gallery";
  }).revision = 3;
  assert.throws(function () {
    M.replyProposal(s, "p-change", "an", true);
  }, /最新版本/);
});
test("private self-created busy time still blocks a booking without revealing details", function () {
  const s = M.seed();
  assert.throws(function () {
    M.createBooking(s, {
      owner: "xia",
      requester: "an",
      title: "不能预约这段私密忙碌",
      start: M.iso("2026-11-27", "10:00"),
      end: M.iso("2026-11-27", "11:00"),
    });
  }, /已有活动/);
  assert.ok(
    M.conflict(s, ["an"], {
      start: M.iso("2026-11-26", "08:30"),
      end: M.iso("2026-11-26", "09:30"),
    }),
  );
});
console.log("Model checks:", checks);
