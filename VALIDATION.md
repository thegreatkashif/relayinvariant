# Release candidate verification

- Go 1.27.5 on Linux x86-64: unit/regression tests, go vet, and race checks passed.
- Pre-rename fuzz test on the same comparison engine: 89,690 inputs, no discovered failures in 9 seconds.
- Actual Python serialization followed by JavaScript JSON.parse and JSON.stringify: unsafe integer precision changed; CLI reported number-changed at /id.
- Mapping contract traced a renamed nested value through three stages; changing the final ID was identified at stage 2.
- Native executables cross-compiled for Linux, Windows and macOS x86-64 and ARM64. Only Linux x86-64 was executed locally; other platforms require runtime CI.
- Browser edition: embedded WASM compiled; exact embedded engine ran in Node.js, including mapped divergence, private output and duplicate key rejection. UI controller passed JS syntax checking. Live browser unavailable because the local browser executable was missing and browser download was rejected; visual/mobile/browser compatibility unverified.
- All examples use invented synthetic data. No external service or network connection is needed by the finished tool.
- The GitHub CI matrix tracks native runtime validation separately from the cross-compiled release assets.
