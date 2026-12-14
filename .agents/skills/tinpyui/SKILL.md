---
name: tinpyui
description: >-
  Comprehensive guide and canonical specification for building, structuring,
  debugging, and compiling pure-Python TinPyUI applications using the `tinpyui`
  Python API. Use this skill whenever creating, editing, refactoring, or
  building a TinPyUI project to enforce pure compiler output, exact Python UI
  syntax, static DOM hydration, and clean build artifacts.
---

# TinPyUI Complete Developer & AI Skill (Pure Python)

TinPyUI (`v1.8.0`, Runtime ABI `4`) is a Zero-Virtual-DOM UI framework that compiles pure Python (`import tinpyui as tin`) applications into:
1. **Intermediate Representation**: `app.ir.json` (JSON AST blueprint) and `app.ir.bin` (`TINB` binary opcodes).
2. **Static SEO Hydration Shell**: `index.html` with pre-rendered semantic HTML5 elements (`id="tin-node-<id>"`).
3. **WebAssembly + WebGL Runtime**: `tinui_engine.wasm` (Rust WASM engine), `tin_wasm_engine.js`, `wasm_exec.js`, and `tin-runtime.js`.

---

## 1. Non-Negotiable Rules (Pure TinPyUI Policy)

1. **100% Pure Python — No `.tin` Files**:
   - Write all TinPyUI applications in standard Python (`main.py`) using `import tinpyui as tin`.
   - Do not create `.tin` files for new projects; use `tin.App`, `tin.Signal`, `with tin.Container(...)`, and `tinui build main.py -o dist`.
2. **Zero Post-Build HTML or Script Injection**:
   - Always compile directly with the canonical compiler: `tinui build main.py -o dist`.
   - **NEVER** create Node/Python wrapper scripts (e.g., `scripts/build.js`) that read `dist/index.html` and modify it with regex, inject synthetic `<div>` trees outside the TinPyUI AST, or inject `<script>` monkey-patches.
   - Express every UI element, background layer, custom stylesheet (`tin.Node("Stylesheet", href="assets/...")`), modal, and WebGL canvas natively in Python.
3. **Clean Root Mount (`#tinui-root`)**:
   - `html_hydrator.go` emits a clean `<div id="tinui-root"></div>` root mount in `index.html`.
   - `tinui_engine.wasm` (`BootTinUI`) mounts and manages every `tin-node-<id>` element inside `#tinui-root` directly with Zero Virtual DOM. Never edit `index.html` manually.
4. **Keep Build Outputs Out of Project Root**:
   - Always pass `-o dist` (or rely on `tinui build`'s default `dist/` directory).
   - Never leave `app.ir.json`, `app.ir.bin`, or generated `index.html` in the project root.
   - Use `tinui check main.py` for syntax validation — it runs in memory and writes zero files to disk.
5. **Static Assets Placement**:
   - Place custom CSS, images, and media in `public/assets/` (or `assets/`).
   - `tinui build` automatically copies `public/assets/` (or `assets/`) into `<outDir>/assets/`.

---

## 2. Canonical CLI Reference

```powershell
# Live development server (localhost:3000) with fine-grained HMR (/ __tin_live_reload)
tinui main.py
tinui run main.py

# Static validation (writes NO files to disk)
tinui check main.py

# Compile IR only (JSON + TINB binary)
tinui compile main.py -o dist/app.ir.json

# Production bundle (index.html + app.ir.json + app.ir.bin + WASM + runtime JS + assets/)
tinui build main.py -o dist

# Native desktop window (Windows / macOS / Linux)
tinui desktop main.py
python main.py

# Native mobile export (Android Gradle APK / iOS Xcode project)
tinui build --mobile main.py
tinui export mobile main.py

# Project scaffolding & diagnostics
tinui init [project-name]
tinui doctor
tinui schema
tinui context
```

---

## 3. Recommended Project Structure

```text
my-tinpyui-app/
├── main.py               # Entry Python app (uses tinpyui.App)
├── tinpyui.config.json   # Optional project config (entry: "main.py")
├── public/
│   └── assets/           # Static CSS, images, fonts copied to dist/assets/
│       └── app.css
└── dist/                 # Compiler output only (do not hand-edit)
    ├── index.html
    ├── app.ir.json
    ├── app.ir.bin
    ├── tin-runtime.js
    ├── tinui_engine.wasm
    ├── tin_wasm_engine.js
    ├── wasm_exec.js
    └── assets/
```

---

## 4. Writing Pure Python TinPyUI Apps

```python
import tinpyui as tin

app = tin.App(title="My TinPyUI App", width=1280, height=820)
count = tin.Signal(0)
username = tin.Signal("")

with app:
    tin.Node("Stylesheet", href="assets/app.css")
    with tin.Container(width="full", class_="min-h-screen p-8 bg-slate-950 text-white"):
        tin.Heading("Counter App", size="h1")
        tin.Text(text="Current count: {count}", color="neon-cyan")

        tin.Input(placeholder="Enter name", variable=username)
        tin.Text(text="Hello, {username}", color="muted")

        with tin.Row(gap=12, class_="mt-4"):
            tin.Button("Add 1", variant="neon-cyan", on_click=lambda: count.set(count.value + 1))
            tin.Button("Reset", variant="outline", on_click=lambda: count.set(0))

if __name__ == "__main__":
    app.run()
```

### Key Python Patterns
- **Reactive State**: `count = tin.Signal(0)` at module or `App` scope.
- **Text Bindings**: `tin.Text(text="Count: {count}")` automatically compiles to `BIND_TEXT` for O(1) WASM updates.
- **Two-Way Input Binding**: `tin.Input(variable=username)` compiles to `BIND_INPUT`.
- **Event Mutations**: `on_click=lambda: count.set(count.value + 1)` (or `count.set(0)`) is statically extracted by `py_compiler.py` into ABI v4 mutations (`INCREMENT`, `DECREMENT`, `ASSIGN`).
- **Styling**: Use `class_="..."` (maps to HTML `class`) and `Stylesheet` (`tin.Node("Stylesheet", href="assets/app.css")`).
- **Key Modules**:
  - Core & Hooks: `App`, `Signal`, `State`, `use_state`, `use_signal`, `use_effect`, `use_memo`, `use_ref`, `create_context`
  - Layout & UI: `Container`, `Row`, `Column`, `Grid`, `Card`, `Section`, `Navbar`, `Dialog`, `Modal`, `Tabs`, `Accordion`, `Form`, `FormField`, `ToastContainer`
  - Shaders & Graphics: `AnimatedBackground`, `ShaderLayer`, `WebGLCanvas`, `ParticleField`, `ShaderPreset`, `GpuPerformanceMode`
  - Data & Net: `connect` (SQLite, PostgreSQL, MongoDB, Redis, DuckDB, ClickHouse), `Router`, `Route`, `use_socket`, `use_sse`
  - Mobile Export: `export_mobile`, `export_android`, `export_ios`

---

## 5. Deep References

- **Components, Attributes & Color Tokens**: See [references/components.md](./references/components.md)
- **Compiler Pipeline, IR Opcodes & Runtime Architecture**: See [references/architecture.md](./references/architecture.md)

---

## 6. Verification Checklist

1. **Syntax & Extraction Check**: Run `tinui check main.py` -> must print `Success!` and create no root artifacts.
2. **Production Build**: Run `tinui build main.py -o dist` -> verify `dist/` has `index.html`, `app.ir.json`, `app.ir.bin`, `tin-runtime.js`, `tinui_engine.wasm`, `tin_wasm_engine.js`, `wasm_exec.js`, and `assets/` (if present).
3. **Pure Output Audit**: Inspect `dist/index.html` -> confirm `<!-- TINPYUI GENERATED FILE` header, clean `<div id="tinui-root"></div>` root mount, and zero injected post-build `<script>` or wrapper `<div>` hacks.
4. **Compiler & Runtime Development Tests** (when modifying TinPyUI itself):
   - Go compiler & agent: `go test -count=1 ./src/compiler/... ./src/agent/...`
   - Python suite: `$env:PYTHONPATH="src"; python -m unittest discover -s tests`
   - Rebuild CLI after Go/JS changes: `go build -o tinui.exe main.go` (and sync to `src/tinpyui/bin/tinui-windows-amd64.exe`).
