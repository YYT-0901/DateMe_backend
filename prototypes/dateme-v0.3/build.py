"""Export an offline, portable HTML prototype using only the Python standard library."""

from pathlib import Path
import re


def build() -> Path:
    source = Path(__file__).resolve().parent
    document = (source / "index.html").read_text(encoding="utf-8")
    css = (source / "styles.css").read_text(encoding="utf-8")
    scripts = "\n".join(
        (source / name).read_text(encoding="utf-8")
        for name in ("model.js", "app.js")
    )
    if "</script" in scripts.lower() or "</style" in css.lower():
        raise ValueError("Source includes an HTML raw-text terminator; inspect before exporting")
    document = re.sub(r'<link\s+rel="stylesheet"\s+href="styles.css"\s*/?>', lambda _: f"<style>\n{css}\n</style>", document)
    document = re.sub(r'\s*<script\s+defer\s+src="(?:model|app)\.js"></script>', "", document)
    document = document.replace("</body>", f"<script>\n{scripts}\n</script>\n</body>")
    target = source.parent / "DateMe-v0.3.html"
    target.write_bytes(document.encode("utf-8"))
    return target


if __name__ == "__main__":
    output = build()
    print(f"Exported {output.name}: {output.stat().st_size} bytes")
