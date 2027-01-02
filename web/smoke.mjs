// Execute the exact compressed WebAssembly shipped in the offline HTML.
import fs from "node:fs";
import vm from "node:vm";
import assert from "node:assert/strict";
import zlib from "node:zlib";
const html = fs.readFileSync(new URL("../final-dist/RelayInvariant.html", import.meta.url), "utf8");
const scripts = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)].map(m => m[1]);
assert.equal(scripts.length, 3);
new vm.Script(scripts[2]);
vm.runInThisContext(scripts[0]);
vm.runInThisContext(scripts[1]);
const bytes = zlib.gunzipSync(Buffer.from(scripts[2].match(/atob\('([A-Za-z0-9+/=]+)'\)/)[1], "base64"));
const go = new Go();
const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
go.run(instance);
// The actual browser input encoder must not silently repair malformed text
// or strip invalid non-JSON whitespace from a contract.
for (const bad of ['"\ud800"', '"\udc00"', '"a\ud800x"']) {
  assert.throws(() => encodeJSONText(bad, "Invalid checkpoint 0"), /unpaired Unicode surrogate/);
  assert.throws(() => encodeJSONText(bad, "Invalid contract", true), /unpaired Unicode surrogate/);
}
const blank = encodeJSONText(" \t\r\n", "Invalid contract", true);
assert.equal(blank.byteLength, 0);
const a = encodeJSONText('"😀"', "Invalid checkpoint 0");
const b = encodeJSONText('"\\uD83D\\uDE00"', "Invalid checkpoint 1");
assert.equal(JSON.parse(runRelayInvariant([a, b], blank, false)).first_changed_stage, null);
const text = '{"version":1,"fields":[["",""]]}';
const ordinary = encodeJSONText(" \t" + text + "\r\n", "Invalid contract", true);
assert.equal(new TextDecoder().decode(ordinary), " \t" + text + "\r\n");
assert.equal(JSON.parse(runRelayInvariant([a, b], ordinary, false)).first_changed_stage, null);
for (const bad of ["\ufeff" + text, text + "\u00a0", "\u00a0", "\u2028"]) {
  const mapping = encodeJSONText(bad, "Invalid contract", true);
  assert.ok(mapping.byteLength > 0);
  assert.ok(JSON.parse(runRelayInvariant([a, b], mapping, false)).error);
}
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
