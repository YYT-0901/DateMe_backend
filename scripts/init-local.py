"""Prepare a local session/OTP secret without printing it or replacing existing settings."""
from pathlib import Path
import re
import secrets

root = Path(__file__).resolve().parent.parent
environment = root / ".env"
if not environment.exists():
    environment.write_bytes((root / ".env.example").read_bytes())
text = environment.read_text(encoding="utf-8")
if not re.search(r"(?m)^APP_SECRET=.+$", text):
    text = re.sub(r"(?m)^APP_SECRET=.*\n?", "", text)
    text = text.rstrip() + "\nAPP_SECRET=" + secrets.token_hex(32) + "\n"
defaults = {
    "PUBLIC_URL": "http://127.0.0.1:8080",
    "SMTP_HOST": "127.0.0.1",
    "SMTP_PORT": "1025",
    "SMTP_FROM": "noreply@dateme.local",
    "SMTP_TLS": "none",
    "COOKIE_SECURE": "false",
}
for key, value in defaults.items():
    if not re.search(r"(?m)^" + re.escape(key) + r"=", text):
        text += f"{key}={value}\n"
environment.write_bytes(text.encode("utf-8"))
print("Local settings prepared; private values were not displayed.")
