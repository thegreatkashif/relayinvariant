// Execute the exact compressed WebAssembly shipped in the offline HTML.
import fs from "node:fs";
import vm from "node:vm";
import assert from "node:assert/strict";
import zlib from "node:zlib";
const html = fs.readFileSync(new URL("../final-dist/RelayInvariant.html", import.meta.url), "utf8");
const scripts = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)].map(m => m[1]);
assert.equal(scripts.length, 2);
new vm.Script(scripts[1]);
vm.runInThisContext(scripts[0]);
const bytes = zlib.gunzipSync(Buffer.from(scripts[1].match(/atob\('([A-Za-z0-9+/=]+)'\)/)[1], "base64"));
const go = new Go();
const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
go.run(instance);
const enc = new TextEncoder();
const stages = [
  '{"id":9007199254740993}',
  '{"payload":{"id":9007199254740993}}',
  '{"accountId":9007199254740992}'
].map(s => enc.encode(s));
const contract = enc.encode('{"version":1,"fields":[["/id","/payload/id","/accountId"]]}');
let r = JSON.parse(runRelayInvariant(stages, contract, false));
assert.equal(r.first_changed_stage, 2);
assert.equal(r.transitions[1].findings[0].path, "/accountId");
assert.equal(r.transitions[1].findings[0].code, "number-changed");
r = JSON.parse(runRelayInvariant(stages, contract, true));
assert.equal(r.transitions[1].findings[0].path, undefined);
r = JSON.parse(runRelayInvariant([enc.encode('{"id":1}'), enc.encode('{"id":1,"id":2}')], enc.encode(""), false));
assert.match(r.error, /duplicate/);
// Bad API arguments must return an error without terminating the WASM engine.
for (const args of [
  [null, contract, false],
  [stages, null, false],
  [stages, contract, "true"],
  [[stages[0], null], contract, false],
  [[stages[0], "not bytes"], contract, false],
  [stages, "not bytes", false],
  [stages, contract],
]) {
  assert.match(JSON.parse(runRelayInvariant(...args)).error, /Invalid input/);
}
r = JSON.parse(runRelayInvariant(stages, contract, false));
assert.equal(r.first_changed_stage, 2);
console.log("Offline WASM smoke passed.");
process.exit(0);
