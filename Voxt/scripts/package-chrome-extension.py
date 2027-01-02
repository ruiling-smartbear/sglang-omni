"""Build a Chrome Web Store draft archive without tests or symlinks."""

import json
import subprocess
import sys
import tempfile
import zipfile
from pathlib import Path

root = Path(__file__).resolve().parents[1]
extension = root / "chrome-extension"
manifest = json.loads((extension / "manifest.json").read_text())
files = [
    "popup.css",
    "popup.html",
    "popup.mjs",
    "worker.mjs",
    "task.mjs",
    "takeover.js",
    "browser-world.js",
    "_locales/en/messages.json",
    "_locales/zh_CN/messages.json",
]
with (
    tempfile.TemporaryDirectory() as folder,
    zipfile.ZipFile(sys.argv[1], "x", zipfile.ZIP_DEFLATED) as archive,
):
    for name in files:
        archive.writestr(name, (extension / name).read_bytes())
    manifest["icons"] = {}
    for size in (16, 48, 128):
        name = f"icon{size}.png"
        dest = Path(folder) / name
        subprocess.run(
            [
                "sips",
                "-z",
                str(size),
                str(size),
                root / "resources/icon.png",
                "--out",
                dest,
            ],
            check=True,
            stdout=subprocess.DEVNULL,
        )
        archive.write(dest, name)
        manifest["icons"][str(size)] = name
    archive.writestr("manifest.json", json.dumps(manifest, indent=2))
