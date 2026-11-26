(function (root) {
  "use strict";
  let csrf = "";
  function apiError(code, status) {
    const error = new Error(code);
    error.code = code;
    error.status = status;
    return error;
  }
  async function request(path, payload) {
    const controller = new AbortController();
    const timer = setTimeout(function () {
      controller.abort();
    }, 20000);
    const headers = { Accept: "application/json" };
    if (payload !== undefined) {
      headers["Content-Type"] = "application/json";
      if (csrf) headers["X-CSRF-Token"] = csrf;
    }
    let response;
    try {
      response = await fetch(path, {
        method: payload === undefined ? "GET" : "POST",
        headers,
        credentials: "same-origin",
        cache: "no-store",
        signal: controller.signal,
        body: payload === undefined ? undefined : JSON.stringify(payload),
      });
    } catch (error) {
      throw apiError("network_error", 0);
    } finally {
      clearTimeout(timer);
    }
    let body;
    try {
      body = await response.json();
    } catch (error) {
      throw apiError("invalid_response", response.status);
    }
    if (!response.ok)
      throw apiError(
        (body && body.error && body.error.code) || "request_failed",
        response.status,
      );
    return body;
  }
  root.DateMeAPI = {
    setCSRF: function (value) {
      csrf = value || "";
    },
    state: function (week) {
      return request(
        "/api/state" + (week ? "?week=" + encodeURIComponent(week) : ""),
      );
    },
    post: request,
  };
})(globalThis);
