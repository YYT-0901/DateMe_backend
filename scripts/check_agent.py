"""Exercise the downloaded agent contract against isolated DateMe and Mailpit."""
import concurrent.futures
import datetime as dt
import hashlib
import io
import json
import os
import re
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
import zipfile


def check_agent(base, mail, users, day, week, registration_codes, report):
    def otp(email, previous):
        deadline = time.monotonic() + 15
        while time.monotonic() < deadline:
            with urllib.request.urlopen(mail + "/api/v1/search?query=" + urllib.parse.quote("to:" + email)) as response:
                messages = json.load(response)["messages"]
            for message in messages:
                with urllib.request.urlopen(mail + "/api/v1/message/" + message["ID"]) as response:
                    body = json.load(response)["Text"]
                code = re.search(r"验证码[：:]\s*(\d{6})", body)
                if code and code[1] not in previous:
                    return code[1]
            time.sleep(.2)
        raise AssertionError("Fresh token OTP was not delivered")

    def token(key, scopes):
        user = users[key]
        client = user["client"]
        challenge = client.request("/api/ai/tokens/code", {})["challenge"]
        code = otp(user["email"], registration_codes[key])
        registration_codes[key].add(code)
        created = client.request("/api/ai/tokens", {
            "name": "Agent integration fixture", "expires_in_days": 30, "scopes": scopes,
            "challenge": challenge, "code": code, "acknowledged": True,
        }, expected=201)
        return created["token"]["id"], created["secret"]

    def request(secret, path, *, body=None, method="GET", expected=200, key=None):
        headers = {"Accept": "application/json"}
        if secret:
            headers["Authorization"] = "Bearer " + secret
        if body is not None:
            headers["Content-Type"] = "application/json"
        if key:
            headers["Idempotency-Key"] = key
        req = urllib.request.Request(base + "/api/v1" + path, method=method, headers=headers,
                                     data=None if body is None else json.dumps(body).encode())
        try:
            response = urllib.request.urlopen(req, timeout=20)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            payload = json.load(response)
            assert response.status == expected, (method, path, response.status, payload.get("error"))
            if expected == 429:
                assert int(response.headers["Retry-After"]) > 0
            assert response.headers["X-Request-Id"] == (
                payload["request_id"] if expected == 200 else payload["error"]["request_id"])
            return payload.get("data", payload.get("error"))

    a = users["a"]["client"]
    metadata = a.request("/api/ai/tokens")
    with a.http.open(base + "/api/ai/skill", timeout=20) as response:
        archive = response.read()
    assert hashlib.sha256(archive).hexdigest() == metadata["skill"]["sha256"]
    with zipfile.ZipFile(io.BytesIO(archive)) as bundle:
        assert set(bundle.namelist()) == {"dateme-skill/" + name for name in (
            "SKILL.md", "references/openapi.json", "references/examples.md", "references/safety.md")}
        contract = json.loads(bundle.read("dateme-skill/references/openapi.json"))
        if os.environ.get("DATEME_VALIDATE_OPENAPI"):
            from openapi_spec_validator import validate
            validate(contract)
    assert contract["openapi"].startswith("3.1.")
    report("Skill ZIP checksum, files and OpenAPI contract match the live settings")

    # Use fresh fixtures for each role to avoid reusing an OTP or triggering a resend limit.
    ids, secrets = {}, {}
    scope_set = metadata["scopes"]
    with concurrent.futures.ThreadPoolExecutor(5) as executor:
        jobs = {key: executor.submit(token, key, scope_set if key in "ab" else ["calendar:read"])
                for key in "abgde"}
        for key, job in jobs.items():
            ids[key], secrets[key] = job.result()
    for key in "abgde":
        assert secrets[key].encode() not in archive
    assert secrets["a"] not in json.dumps(a.request("/api/ai/tokens"))
    a.request("/api/ai/tokens/code", {}, expected=403, headers={"X-CSRF-Token": ""})
    users["b"]["client"].request("/api/ai/tokens/" + ids["a"] + "/events", expected=404)
    assert request(None, "/me", expected=401)["code"] == "invalid_token"
    caps = request(secrets["a"], "/me")
    assert caps["profile"]["id"] == users["a"]["id"] and caps["api_version"] == "v1"
    assert "profile" not in request(secrets["g"], "/me")
    for path, methods in contract["paths"].items():
        for method, op in methods.items():
            if op["x-dateme-scope"] in ("", "calendar:read"):
                continue
            resolved = path
            for param in op["parameters"]:
                if param["in"] == "path":
                    resolved = resolved.replace("{" + param["name"] + "}", "missing")
            assert request(secrets["g"], resolved, method=method.upper(), expected=403)["code"] == "insufficient_scope"
    report("Browser-issued scoped Bearer tokens enforce every restricted route")

    date = day.isoformat()
    bounds = "?" + urllib.parse.urlencode({
        "from": date + "T00:00:00+08:00", "to": date + "T23:59:00+08:00"})
    cal = "/calendars/" + users["b"]["id"] + bounds
    assert request(secrets["a"], cal)["activities"][0]["readable"] is False
    assert "id" not in request(secrets["a"], cal)["activities"][0]
    assert request(secrets["b"], "/calendars/me" + bounds)["activities"][0]["readable"] is True
    assert request(secrets["g"], cal)["activities"][0]["notes"]
    request(secrets["e"], cal, expected=404)
    request(secrets["a"], "/calendars/me?from=2030-01-01T00:00:00Z&to=2030-02-02T00:00:00Z", expected=400)
    limited = request(secrets["a"], "/friends?limit=1")
    assert len(limited["items"]) == 1
    after = request(secrets["a"], "/friends?limit=1&cursor=" + limited["next_cursor"])
    assert after["items"][0]["id"] != limited["items"][0]["id"]
    request(secrets["b"], "/friends?cursor=" + limited["next_cursor"], expected=400)
    report("Calendar field privacy, owner/accepted-friend access and signed pagination")

    def write(who, path, body, *, method="POST", key=None, expected=200):
        return request(secrets[who], path, body=body, method=method, expected=expected, key=key or str(uuid.uuid4()))

    payload = {"owner": users["b"]["id"], "title": "Agent booking fixture",
               "start": date + "T19:30:00+08:00", "end": date + "T20:30:00+08:00"}
    key = str(uuid.uuid4())
    request(secrets["a"], "/bookings", body=payload, method="POST", expected=400)
    assert write("a", "/bookings", dict(payload, unexpected=True), expected=400)["code"] == "invalid_request"
    first = write("a", "/bookings", payload, key=key)
    assert write("a", "/bookings", payload, key=key) == first
    assert write("a", "/bookings", dict(payload, title="Another title"), key=key, expected=409)["code"] == "idempotency_conflict"
    booking = "/bookings/" + first["id"]
    assert request(secrets["a"], booking)["status"] == "pending"
    write("a", booking + "/decision", {"accept": True}, expected=403)
    write("b", booking + "/decision", {"accept": True})
    participant = [x for x in request(secrets["a"], cal)["activities"] if x.get("bookingId") == first["id"]]
    assert len(participant) == 1 and participant[0]["readable"]
    changed = write("a", booking + "/proposals", {"kind": "change",
                    "start": date + "T20:30:00+08:00", "end": date + "T21:30:00+08:00"})
    decision = "/proposals/" + changed["id"] + "/decision"
    approval_key = str(uuid.uuid4())
    assert request(secrets["a"], booking)["revision"] == 1
    write("b", decision, {"accept": True}, key=approval_key)
    write("b", decision, {"accept": True}, key=approval_key)
    assert write("b", decision, {"accept": True}, expected=409)["code"] == "state_changed"
    versions = request(secrets["a"], booking)["versions"]
    assert len(versions) == 2 and versions[1]["previous"] == versions[0]["id"]
    cancelled = write("a", booking + "/proposals", {"kind": "cancel"})
    assert request(secrets["a"], booking)["status"] == "confirmed"
    write("b", "/proposals/" + cancelled["id"] + "/decision", {"accept": True})
    assert request(secrets["a"], booking)["status"] == "cancelled"
    assert any(x["booking"] == first["id"] for x in request(secrets["b"], "/notifications")["items"])
    report("Agent booking, replay, participant access, version chain and cancellation preserve business rules")

    outgoing = request(secrets["a"], "/bookings?status=cancelled&direction=outgoing")["items"]
    assert first["id"] in {item["id"] for item in outgoing}
    proposals = request(secrets["b"], "/proposals")["items"]
    assert any(item["id"] == cancelled["id"] and item["status"] == "approved" for item in proposals)
    second = write("a", "/bookings", payload)
    write("a", "/bookings/" + second["id"] + "/withdraw", {})
    assert request(secrets["a"], "/bookings/" + second["id"])["status"] == "withdrawn"
    day_override = (day + dt.timedelta(days=10)).isoformat()
    write("b", "/availability/default", {"enabled": False, "start": "09:30", "end": "21:30"}, method="PUT")
    update = write("b", "/availability/dates/" + day_override,
                   {"mode": "custom", "start": "15:00", "end": "17:00"}, method="PUT")
    assert update["timezone"] == "Asia/Shanghai"
    own_activity = write("b", "/activities", {
        "title": "Agent activity fixture", "notes": "Activity details fixture",
        "start": day_override + "T15:30:00+08:00", "end": day_override + "T16:30:00+08:00"})
    visibility = "/activities/" + own_activity["id"] + "/visibility"
    write("b", visibility, {"publish_name": True, "public_name": "Public fixture",
                            "detail_users": [users["g"]["id"]]}, method="PUT")
    new_bounds = "?" + urllib.parse.urlencode({
        "from": day_override + "T00:00:00+08:00", "to": day_override + "T23:59:00+08:00"})
    assert request(secrets["g"], "/calendars/" + users["b"]["id"] + new_bounds)["activities"][0]["notes"]
    assert request(secrets["a"], "/calendars/" + users["b"]["id"] + new_bounds)["activities"][0]["title"] == "Public fixture"
    assert len(request(secrets["b"], "/calendars/me" + new_bounds)["availability"]) == 1
    write("b", "/availability/dates/" + day_override, {"mode": "closed"}, method="PUT")
    assert request(secrets["b"], "/calendars/me" + new_bounds)["availability"] == []
    write("b", "/availability/default", {"enabled": True, "start": "09:00", "end": "21:00"}, method="PUT")
    notice = request(secrets["b"], "/notifications")["items"][0]
    write("b", "/notifications/read", {"id": notice["id"]})
    assert next(item["read"] for item in request(secrets["b"], "/notifications")["items"] if item["id"] == notice["id"])
    report("Agent availability, activity visibility, withdrawal, filtered lists and notification reads")

    events = a.request("/api/ai/tokens/" + ids["a"] + "/events")["events"]
    assert any(e["result"] == "replayed" for e in events)
    assert secrets["a"] not in json.dumps(events)
    a.request("/api/ai/tokens/" + ids["a"] + "/revoke", {})
    a.request("/api/ai/tokens/" + ids["a"] + "/revoke", {})
    assert request(secrets["a"], "/me", expected=401)["code"] == "invalid_token"
    a.state(week)
    assert request(secrets["b"], "/me")["profile"]["id"] == users["b"]["id"]
    report("Audit, immediate idempotent revocation and independent sessions")
