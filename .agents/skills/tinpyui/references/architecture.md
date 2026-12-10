# TinPyUI Compiler & Runtime Architecture (Pure Python)

## 1. End-to-End Pipeline

1. **Python Frontend & AST Extractor (`src/tinpyui/core/py_compiler.py`)**:
   - Executes `main.py` with `TINPYUI_EXTRACT_AST=1` (suppressing native window launch).
   - Captures `tin.App` widget trees (`Node`), `tin.Signal` state declarations, `{state}` text bindings, `variable=` input bindings, and `on_click` callback mutations.
   - Emits the serialized AST JSON payload (`PyASTPayload`).
2. **Go Python Bridge (`src/compiler/py_bridge.go`)**:
   - Parses `PyASTPayload` via `ParsePythonASTJSON` into `[]*Component`.
   - Automatically promotes `{stateKey}` text attributes into `IsFString` / `BIND_TEXT` nodes.
3. **IR Generator (`src/compiler/generator.go`, `ir.go`, `binary_encoder.go`)**:
   - Emits `IRBlueprint` (`runtime_abi: 4`, `compiler_version: "1.8.0"`).
   - Outputs both `app.ir.json` and `app.ir.bin` (`TINB` binary format).
4. **Static HTML Hydrator (`src/compiler/html_hydrator.go`)**:
   - Generates `index.html` with `tin-node-<id>` attributes inside `<div id="tinui-root">`.
   - Hoists `<style>`, `Preload`, and `Stylesheet` (`<link rel="stylesheet">`) nodes into `<head>`.
   - Links `tin_wasm_engine.js`, `wasm_exec.js`, and `tin-runtime.js`.
5. **Rust WASM Engine (`tools/crates/tin_wasm_engine/src/`)**:
   - `BootTinUI(ir_json)` preserves SSR HTML in `#tinui-root` and hydrates `#tin-node-<id>` nodes in place.
   - `TinUIMutateState(key, new_value)` updates reactive signals and flushes O(1) DOM patches.
   - `TinUISetShaderUniform` updates WebGL shader uniforms dynamically.
6. **Live Dev Server & Fine-Grained HMR (`main.go`, `tin-runtime.js`)**:
   - Watches project files, computes `computeHMRDiff`, and pushes incremental updates over SSE (`/__tin_live_reload`) without full page reloads when possible.

---

## 2. IR Opcodes (`src/compiler/ir.go`)

| OpCode | Purpose |
| :--- | :--- |
| `CREATE_NODE` | Create or hydrate DOM node `id` with `tag` |
| `APPEND_CHILD` | Attach `child` node to `parent` (`0` = `#tinui-root`) |
| `SET_TEXT` | Set static text content on node `id` |
| `SET_ATTRIBUTE` | Set attribute/style `key` = `value` on node `id` |
| `ADD_EVENT` | Bind `event` (e.g., `click`) to mutation `mutation` on node `id` |
| `DECLARE_STATE` | Register reactive state `key`, `type`, and `initial` value |
| `BIND_TEXT` | Bind `template` and `state_keys` for O(1) text updates |
| `CREATE_CONDITIONAL` | Reactive `if`/`else` branch container |
| `BIND_INPUT` | Two-way input binding to `state_key` |
| `ASSIGN` | State assignment mutation (`=`) |
| `INCREMENT` | State increment mutation (`+=`) |
| `DECREMENT` | State decrement mutation (`-=`) |
| `RENDER_LIST` | Reactive `for` loop list container with `loop_template` |
| `BIND_LOADING` | Bind loading indicator state |

---

## 3. Multi-Platform Targets

- **Web SPA**: `tinui build main.py -o dist` -> static bundle ready for any HTTP server or CDN.
- **Native Desktop**: `tinui desktop main.py` or `python main.py` -> native window on Windows, macOS, and Linux.
- **Android / iOS**: `tinui build --mobile main.py` or `tinui export mobile main.py` -> generates Android Gradle and iOS Xcode projects embedding the WASM runtime and IR.
