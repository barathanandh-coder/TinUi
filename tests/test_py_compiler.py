import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from tinpyui.core.py_compiler import extract_ast_from_file


class TestPythonCompiler(unittest.TestCase):
    def test_extract_ast_from_py_app(self):
        code = '''
import tinpyui as tin

app = tin.App(title="Pure Python Test")
count = tin.Signal(0)

with app:
    with tin.Container(class_="p-8"):
        tin.Heading("Pure Python App")
        tin.Text(text="Count: {count}", color="neon-cyan")
        tin.Button("Increment", on_click=lambda: count.set(count.value + 1))

if __name__ == "__main__":
    app.run()
'''
        with tempfile.TemporaryDirectory() as tmpdir:
            py_file = Path(tmpdir) / "main.py"
            py_file.write_text(code, encoding="utf-8")

            payload = extract_ast_from_file(str(py_file))
            self.assertEqual(len(payload["components"]), 1)
            main_comp = payload["components"][0]
            self.assertEqual(main_comp["name"], "Main")
            self.assertEqual(main_comp["states"], [{"name": "count", "initial": "0"}])
            self.assertEqual(len(main_comp["mutations"]), 1)
            mut = main_comp["mutations"][0]
            self.assertEqual(mut["body"][0]["op"], "INCREMENT")
            self.assertEqual(mut["body"][0]["state_key"], "count")
            self.assertEqual(mut["body"][0]["value"], "1")

            container = main_comp["root_nodes"][0]
            self.assertEqual(container["name"], "Container")
            self.assertEqual(container["attributes"]["class_"], "p-8")
            self.assertEqual(len(container["children"]), 3)
            self.assertEqual(container["children"][2]["name"], "Button")
            self.assertEqual(container["children"][2]["attributes"]["on_click"], mut["func_name"])

    def test_tinui_cli_builds_py_app_to_dist(self):
        repo_root = Path(__file__).resolve().parent.parent
        exe = repo_root / "tinui.exe"
        if not exe.exists():
            self.skipTest("tinui.exe not built")

        code = '''
import tinpyui as tin

app = tin.App(title="CLI Build Test")
count = tin.Signal(5)

with app:
    with tin.Container(class_="p-6"):
        tin.Heading("Built From Python")
        tin.Text(text="Value: {count}")
        tin.Button("Add", on_click=lambda: count.set(count.value + 1))

app.run()
'''
        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            py_file = tmp / "main.py"
            py_file.write_text(code, encoding="utf-8")
            out_dir = tmp / "dist"

            env = dict(os.environ)
            env["TINPYUI_PYTHON"] = sys.executable
            res = subprocess.run(
                [str(exe), "build", str(py_file), "-o", str(out_dir)],
                cwd=str(repo_root),
                env=env,
                capture_output=True,
                text=True,
            )
            self.assertEqual(res.returncode, 0, msg=res.stdout + res.stderr)
            for fname in ("index.html", "app.ir.json", "app.ir.bin", "tin-runtime.js", "tinui_engine.wasm", "tin_wasm_engine.js", "wasm_exec.js"):
                self.assertTrue((out_dir / fname).exists(), f"Missing {fname} in dist/")

            ir = json.loads((out_dir / "app.ir.json").read_text(encoding="utf-8"))
            self.assertEqual(ir["_tinpyui"]["runtime_abi"], 4)
            self.assertTrue(any(n.get("value") == "Built From Python" for n in ir["nodes"]))
            html = (out_dir / "index.html").read_text(encoding="utf-8")
            self.assertIn('<div id="tinui-root"></div>', html)


if __name__ == "__main__":
    unittest.main()
