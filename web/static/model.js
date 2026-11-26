(function (root) {
  "use strict";
  let serverClock = Date.now();
  let clockStarted = performance.now();

  function setClock(instant) {
    const parsed = Date.parse(instant);
    if (Number.isFinite(parsed)) {
      serverClock = parsed;
      clockStarted = performance.now();
    }
  }
  function addDays(day, count) {
    const date = new Date(`${day}T12:00:00Z`);
    date.setUTCDate(date.getUTCDate() + count);
    return date.toISOString().slice(0, 10);
  }
  function weekFor(day) {
    const weekday = (new Date(`${day}T12:00:00Z`).getUTCDay() + 6) % 7;
    return addDays(day, -weekday);
  }
  function person(state, id) {
    return state.people.find(function (value) {
      return value.id === id;
    });
  }
  function friends(state, id) {
    return state.people.filter(function (value) {
      return (
        value.id !== id &&
        state.friendships.some(function (pair) {
          return pair.includes(id) && pair.includes(value.id);
        })
      );
    });
  }
  function areFriends(state, a, b) {
    return state.friendships.some(function (pair) {
      return pair.includes(a) && pair.includes(b) && a !== b;
    });
  }
  function forCalendar(state, id) {
    return state.calendars[id] || [];
  }
  function allActivities(state) {
    const result = new Map();
    for (const items of Object.values(state.calendars)) {
      for (const item of items) {
        if (!result.has(item.id) || item.readable) result.set(item.id, item);
      }
    }
    return Array.from(result.values());
  }
  // Only the server decides field visibility. Hidden fields are never reconstructed.
  function projectActivity(activity) {
    return activity;
  }
  function canRead(activity) {
    return activity.readable === true;
  }
  function isOpen(state, owner, range) {
    const windows = state.availability
      .filter(function (a) {
        return a.owner === owner;
      })
      .slice()
      .sort(function (a, b) {
        return a.start.localeCompare(b.start);
      });
    let cursor = Date.parse(range.start);
    for (const window of windows) {
      const start = Date.parse(window.start),
        end = Date.parse(window.end);
      if (start > cursor) break;
      if (end > cursor) cursor = end;
      if (cursor >= Date.parse(range.end)) return true;
    }
    return false;
  }
  function zonedParts(instant, timezone) {
    const pieces = new Intl.DateTimeFormat("en-CA", {
      timeZone: timezone,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      hourCycle: "h23",
    }).formatToParts(new Date(instant));
    const parts = {};
    for (const part of pieces) parts[part.type] = part.value;
    return {
      day: `${parts.year}-${parts.month}-${parts.day}`,
      time: `${parts.hour}:${parts.minute}`,
      hour: Number(parts.hour) + Number(parts.minute) / 60,
    };
  }
  function timeError(code) {
    const error = new Error(code);
    error.code = code;
    return error;
  }
  function zonedISO(day, time, timezone) {
    const target = Date.parse(`${day}T${time}:00Z`);
    if (!Number.isFinite(target)) throw timeError("invalid_local_time");
    let value = target;
    for (let i = 0; i < 3; i++) {
      const part = zonedParts(value, timezone);
      value += target - Date.parse(`${part.day}T${part.time}:00Z`);
    }
    const result = zonedParts(value, timezone);
    if (result.day !== day || result.time !== time)
      throw timeError("invalid_local_time");
    for (const offset of [-3600000, 3600000]) {
      const nearby = zonedParts(value + offset, timezone);
      if (nearby.day === day && nearby.time === time)
        throw timeError("ambiguous_local_time");
    }
    return new Date(value).toISOString();
  }
  root.DateMeModel = {
    setClock,
    addDays,
    weekFor,
    person,
    friends,
    areFriends,
    forCalendar,
    allActivities,
    projectActivity,
    canRead,
    isOpen,
    zonedParts,
    zonedISO,
    get NOW() {
      return new Date(
        serverClock + performance.now() - clockStarted,
      ).toISOString();
    },
  };
})(globalThis);
