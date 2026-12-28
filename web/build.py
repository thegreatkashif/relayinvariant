import base64
import gzip
import pathlib
import subprocess
import os

root = pathlib.Path(__file__).resolve().parents[1]
out = root / "final-dist"
out.mkdir(exist_ok=True)
goroot = pathlib.Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())
wasm = out / "relayinvariant.wasm"
subprocess.run(["go", "build", "-buildvcs=false", "-trimpath", "-ldflags=-s -w", "-o", str(wasm), "./cmd/web"], cwd=root, check=True, env={**os.environ, "GOOS": "js", "GOARCH": "wasm", "CGO_ENABLED": "0"})
runtime = (goroot / "lib/wasm/wasm_exec.js").read_text()
license_text = (root / "LICENSE").read_text() + "\n\n" + (goroot / "LICENSE").read_text()
template = (root / "web/index.template.html").read_text()
html = template.replace("__WASM_RUNTIME__", "/* Go runtime license:\n"+license_text.replace("*/","* /")+"\n*/\n"+runtime).replace("__WASM_BINARY__",base64.b64encode(gzip.compress(wasm.read_bytes(),mtime=0)).decode())
(out / "RelayInvariant.html").write_text(html,encoding="utf-8")
print("Built offline HTML:", len(html.encode()),"bytes")
