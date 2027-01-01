# RelayInvariant

**Find the exact handoff where your data changes.** A local, language-independent command-line tool for checking JSON data as it travels between services, languages, databases, and AI tool chains.

An ID such as 9007199254740993 can turn into 9007199254740992 when a JavaScript application parses it as a number. Other systems may turn null into a missing field, alter a boolean, or change a string's Unicode representation. An ordinary end-to-end comparison can miss a temporary change that is later restored.

RelayInvariant identifies the first changed checkpoint and reports each adjacent transition, including recovery. Unlike schema validation, it compares **actual captured values**. With a field mapping contract it can follow an invariant even when the receiving system renames or moves the field.

## Browser edition (experimental)

Open the generated `RelayInvariant.html` in a recent browser with WebAssembly and gzip DecompressionStream support. It accepts pasted JSON, compares 2–8 checkpoints (4 MiB total), and runs the same Go engine locally. The page has no network requests by design; paths are hidden by default. Build it with `python web/build.py` using Python 3 and Go 1.24+. The WebAssembly engine was tested in Node.js; live browser UI execution still needs verification.

## Quick start

Download the matching platform archive or offline HTML from [GitHub Releases](https://github.com/thegreatkashif/relayinvariant/releases). Unzip the archive; native builds require no installed Go runtime. On Linux or macOS, run `chmod +x relayinvariant` if needed.

To build from source, install Go 1.24 or later:

```sh
go build -trimpath -o relayinvariant ./cmd/relayinvariant
./relayinvariant examples/original.json examples/relay.json examples/browser.json
```

On Windows, use `go build -trimpath -o relayinvariant.exe ./cmd/relayinvariant` and ` .\\relayinvariant.exe`. The portable executable supports offline use. Run `relayinvariant --version` (or `relayinvariant version`) to check the installed release.

Protect one field across all stages (ignoring changes elsewhere):

```sh
./relayinvariant --protect /account_id examples/original.json examples/relay.json examples/browser.json
```

Expected result:

```text
Stage 0 -> 1: 0 change(s)
Stage 1 -> 2: 1 change(s)
  number-changed at "/account_id"
First changed stage: 2; final matches initial: false
```

Use `--json` in CI, or `--redact-paths` to hide keys and indexes. One input may be `-` for stdin. Options precede the snapshot filenames.

## Follow data across differently shaped messages

Save a contract such as:

```json
{"version":1,"fields":[["/account_id","/payload/customer/id","/accountId"],["/amount","/payload/total","/amount"]]}
```

Every row is an invariant, with one RFC 6901 JSON Pointer per checkpoint, in the same order as the snapshot filenames. The first pointer must exist. All later pointers are compared against the corresponding previous snapshot; the initial and final values are also compared. Different field names are not treated as a change if the selected values match.

```sh
./relayinvariant --contract contract.json before.json relay.json after.json
```

A report identifies the 1-based contract field number and the destination pointer. Repeated or overlapping scopes are rejected. Protect paths and mapping contracts cannot be combined. By default the whole document is compared.

## What counts as a change?

- Different JSON types, missing/added keys (including null versus absence), boolean or string changes.
- Exact decimal-number comparisons without floating-point conversion. Numeric formatting alone, such as 1.00 versus 1e0, is not a change. Positive and negative zero are treated as equal.
- Array ordering matters; object property ordering and JSON whitespace do not. Escaped and literal representations of the same Unicode sequence compare equal; Unicode normalization is not automatic.
- Ambiguous or malformed JSON, duplicate decoded keys, invalid UTF-8, or unpaired surrogate escapes fail rather than being silently accepted.

Exit codes: **0** = all selected values unchanged, **1** = at least one handoff changed, **2** = invalid input, invocation, or report write error. Any intermediate change fails even if the final snapshot matches the first.

## Privacy and boundaries

No network access, shell execution, telemetry, configuration writes, or modification of inputs. Reports omit scalar values by design, but field names can themselves be sensitive: use `--redact-paths` for shareable reports and review any result before sending it externally.

Limits: 2–32 snapshots, 16 MiB per snapshot, 64 MiB combined CLI input, maximum depth 128, maximum numeric-token length 4096 bytes, maximum 128 protected fields, 1 MiB mapping contract, 1,000 reported changes per transition. Escaped JSON Pointer paths over 1,024 bytes are omitted without building oversized descendant path strings. Truncation is explicitly indicated. The CLI handles files supplied by the caller, not live production streams; use resource limits for untrusted input.

RelayInvariant v0.1.0 is an experimental starting point, not a formal proof of data provenance or correctness. It only observes the checkpoints supplied. It cannot locate a change inside an unobserved service, determine intent, establish that logs are complete, authenticate data, or handle arbitrary languages' native object types. The mapping format is a small project-specific JSON format rather than an existing industry standard. Future adapters can emit snapshots from different data formats.

## Developer checks

```sh
go test ./...
go vet ./...
go test -race ./...
```

The Go API provides immutable parsed snapshots, comparison options, and a structured report. Other languages can use the standalone CLI and JSON reports without Go runtime dependencies.

MIT licensed. Created by Mohammad Kashif Rather.
