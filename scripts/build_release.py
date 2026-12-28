"""Build clean release archives for six target platforms using Go and Python."""
import hashlib
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import zipfile

root = Path(__file__).resolve().parents[1]
dist = root / "final-dist"
dist.mkdir(exist_ok=True)
goroot = Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())
platforms = [(os_, arch) for os_ in ("linux", "windows", "darwin") for arch in ("amd64", "arm64")]
assets = []
with tempfile.TemporaryDirectory(dir=dist) as tmp:
    for os_, arch in platforms:
        executable = "relayinvariant.exe" if os_ == "windows" else "relayinvariant"
        binary = Path(tmp) / executable
        subprocess.run(["go", "build", "-buildvcs=false", "-trimpath", "-ldflags=-s -w", "-o", str(binary), "./cmd/relayinvariant"], cwd=root, env={**os.environ, "GOOS": os_, "GOARCH": arch, "CGO_ENABLED": "0"}, check=True)
        archive = dist / f"relayinvariant-{os_}-{arch}.zip"
        with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as z:
            z.write(binary, executable)
            for name in ("README.md", "LICENSE", "CHANGELOG.md", "VALIDATION.md"):
                z.write(root / name, name)
            z.write(goroot / "LICENSE", "GO-LICENSE.txt")
            if (goroot / "PATENTS").is_file():
                z.write(goroot / "PATENTS", "GO-PATENTS.txt")
            for example in sorted((root / "examples").glob("*.json")):
                z.write(example, f"examples/{example.name}")
        with zipfile.ZipFile(archive) as z:
            assert z.testzip() is None
        assets.append(archive)

subprocess.run([sys.executable, str(root / "web/build.py")], cwd=root, check=True)
assets.append(dist / "RelayInvariant.html")
with (dist / "SHA256SUMS.txt").open("w", encoding="ascii") as f:
    for asset in sorted(assets):
        f.write(hashlib.sha256(asset.read_bytes()).hexdigest() + "  " + asset.name + "\n")
print("Prepared", len(assets), "release assets plus checksums.")
