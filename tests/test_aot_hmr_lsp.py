import os
import sys
import shutil
import tempfile
import unittest
from pathlib import Path

# Add project root to sys.path
PROJECT_ROOT = Path(__file__).resolve().parent.parent
if str(PROJECT_ROOT) not in sys.path:
    sys.path.insert(0, str(PROJECT_ROOT))

from tinpyui.core.aot_compiler import AOTCompiler, build_aot_static_bundle
from tinpyui.core.binary_ir import decode_binary_ir
from tinpyui.core.hmr import HMRTracker
from tinpyui.core.wasm_memory_bridge import WasmMemoryBridge, WASM_BRIDGE_MAGIC



class TestAOTCompiler(unittest.TestCase):
    def setUp(self):
        self.compiler = AOTCompiler()
        self.sample_py = """
import tinpyui as tin

app = tin.App(title="Sample App")
with app:
    with tin.Section():
        with tin.Card(morphism="glass", class_="p-6"):
            tin.Heading("Welcome to TinPyUI")
            tin.Button("Click Me", onClick="doSomething")
        tin.Node("ShaderLayer", effect="black_hole", speed="1.2")
app.run()
"""

    def test_compile_py_source_to_ir(self):
        ir = self.compiler.compile_py_source(self.sample_py)
        self.assertIn("nodes", ir)
        nodes = ir["nodes"]
        self.assertTrue(len(nodes) > 0)

        ops = [n["op"] for n in nodes]
        self.assertIn("CREATE_NODE", ops)
        self.assertIn("SET_TEXT", ops)
        self.assertIn("SET_ATTRIBUTE", ops)
        self.assertIn("APPEND_CHILD", ops)

        class_attrs = [n for n in nodes if n.get("key") == "data-morphism"]
        self.assertTrue(len(class_attrs) > 0)
        self.assertEqual("glass-morphism", class_attrs[0]["value"])

        texts = [n for n in nodes if n["op"] == "SET_TEXT"]
        self.assertTrue(any("Welcome to TinPyUI" in t["value"] for t in texts))

    def test_compile_to_binary_matrix(self):
        bin_matrix = self.compiler.compile_to_binary_matrix(self.sample_py)
        self.assertIsInstance(bin_matrix, bytes)
        self.assertTrue(bin_matrix.startswith(b"TINB\x01"))
        
        # Decode back to verify roundtrip integrity
        decoded = decode_binary_ir(bin_matrix)
        self.assertIn("nodes", decoded)
        self.assertTrue(len(decoded["nodes"]) > 0)

    def test_build_aot_static_bundle(self):
        tmp_dir = tempfile.mkdtemp()
        try:
            entry_file = os.path.join(tmp_dir, "test_app.py")
            with open(entry_file, "w", encoding="utf-8") as f:
                f.write(self.sample_py)

            dist_dir = os.path.join(tmp_dir, "dist")
            result = build_aot_static_bundle(entry_file, out_dir=dist_dir, app_name="Test App")

            self.assertEqual(result["status"], "success")
            self.assertTrue(os.path.exists(os.path.join(dist_dir, "index.html")))
            self.assertTrue(os.path.exists(os.path.join(dist_dir, "app.ir.bin")))
            self.assertTrue(os.path.exists(os.path.join(dist_dir, "app.ir.json")))
            self.assertTrue(os.path.exists(os.path.join(dist_dir, "tin-runtime.js")))
            self.assertTrue(os.path.exists(os.path.join(dist_dir, "tinui_engine.wasm")))

            
            # Verify generated index.html contains the application title
            with open(os.path.join(dist_dir, "index.html"), "r", encoding="utf-8") as hf:
                html_content = hf.read()
                self.assertIn("Test App", html_content)
                self.assertIn("app.ir.bin", html_content)
        finally:
            shutil.rmtree(tmp_dir, ignore_errors=True)

    def test_regression_aot_absolute_path_dist_resolution(self):
        """Verifies that an absolute entry path delegates with filename cwd so dist/app.ir.json is created."""
        tmp_dir = tempfile.mkdtemp()
        try:
            entry_abs = os.path.abspath(os.path.join(tmp_dir, "abs_app.py"))
            with open(entry_abs, "w", encoding="utf-8") as f:
                f.write(self.sample_py)

            custom_out = os.path.abspath(os.path.join(tmp_dir, "custom_dist"))
            result = build_aot_static_bundle(entry_abs, out_dir=custom_out, app_name="Absolute Path Test")

            self.assertEqual(result["status"], "success")
            self.assertTrue(os.path.exists(os.path.join(custom_out, "app.ir.json")))
            self.assertTrue(os.path.exists(os.path.join(custom_out, "app.ir.bin")))
            self.assertTrue(os.path.exists(os.path.join(custom_out, "index.html")))
            self.assertGreater(os.path.getsize(os.path.join(custom_out, "app.ir.json")), 0)
            self.assertGreater(os.path.getsize(os.path.join(custom_out, "app.ir.bin")), 0)
        finally:
            shutil.rmtree(tmp_dir, ignore_errors=True)


class TestHMRTracker(unittest.TestCase):
    def setUp(self):
        self.tracker = HMRTracker()

    def test_parse_line(self):
        parsed = self.tracker.parse_line('    Button(text="Submit", class_="btn-primary"):')
        self.assertIsNotNone(parsed)
        self.assertEqual(parsed["tag"], "Button")
        self.assertEqual(parsed["props"]["text"], "Submit")
        self.assertEqual(parsed["props"]["class_"], "btn-primary")
        self.assertEqual(parsed["indent"], 4)

    def test_compute_diff_node_patch(self):
        old_src = """
component App():
    Heading(text="Old Title"):
    Button(text="Submit"):
"""
        new_src = """
component App():
    Heading(text="New Title"):
    Button(text="Submit"):
"""
        patches = self.tracker.compute_diff(old_src, new_src)
        self.assertEqual(len(patches), 1)
        self.assertEqual(patches[0]["type"], "patch_node")
        self.assertEqual(patches[0]["action"], "SET_TEXT")
        self.assertEqual(patches[0]["value"], "New Title")

    def test_compute_diff_shader_reload(self):
        old_src = """
component App():
    ShaderLayer(effect="black_hole", speed="1.0"):
"""
        new_src = """
component App():
    ShaderLayer(effect="black_hole", speed="2.5"):
"""
        patches = self.tracker.compute_diff(old_src, new_src)
        self.assertTrue(len(patches) > 0)
        shader_reloads = [p for p in patches if p["type"] == "reload_shader"]
        self.assertEqual(len(shader_reloads), 1)
        self.assertEqual(shader_reloads[0]["param"], "speed")
        self.assertEqual(shader_reloads[0]["value"], "2.5")

    def test_compute_diff_structural_change(self):
        old_src = """
component App():
    Heading(text="Title"):
"""
        new_src = """
component App():
    Heading(text="Title"):
    Button(text="New Button"):
"""
        patches = self.tracker.compute_diff(old_src, new_src)
        self.assertEqual(len(patches), 1)
        self.assertEqual(patches[0]["type"], "reload_ir")


class TestWasmMemoryBridge(unittest.TestCase):
    def setUp(self):
        self.bridge = WasmMemoryBridge(capacity_nodes=64)

    def test_header_initialization(self):
        ctrl = self.bridge.read_control()
        self.assertEqual(ctrl["magic"], WASM_BRIDGE_MAGIC)
        self.assertEqual(ctrl["frame_counter"], 0)
        self.assertEqual(ctrl["active_nodes"], 0)

    def test_write_and_read_node_state(self):
        self.bridge.write_node_state(
            node_id=3,
            pos_x=12.5,
            pos_y=45.0,
            scale_x=2.0,
            scale_y=1.5,
            rotation=3.14159,
            opacity=0.85,
            speed=2.0
        )

        state = self.bridge.read_node_state(3)
        self.assertAlmostEqual(state["pos_x"], 12.5, places=4)
        self.assertAlmostEqual(state["pos_y"], 45.0, places=4)
        self.assertAlmostEqual(state["scale_x"], 2.0, places=4)
        self.assertAlmostEqual(state["scale_y"], 1.5, places=4)
        self.assertAlmostEqual(state["rotation"], 3.14159, places=4)
        self.assertAlmostEqual(state["opacity"], 0.85, places=4)
        self.assertAlmostEqual(state["speed"], 2.0, places=4)

    def test_advance_frame(self):
        initial = self.bridge.read_control()["frame_counter"]
        new_fc = self.bridge.advance_frame(active_nodes=10)
        self.assertEqual(new_fc, initial + 1)
        ctrl = self.bridge.read_control()
        self.assertEqual(ctrl["frame_counter"], initial + 1)
        self.assertEqual(ctrl["active_nodes"], 10)





class TestAOTCompilerEdgeCases(unittest.TestCase):
    def setUp(self):
        self.compiler = AOTCompiler()

    def test_deep_nested_hierarchy_with_comments(self):
        deep_src = """
import tinpyui as tin
app = tin.App(title="Deep")
with app:
    with tin.Container():
        with tin.Section():
            with tin.Grid(cols=3, gap=16):
                with tin.Card(morphism="clay"):
                    tin.Heading("Deep Header")
                    tin.Text("Nested Text")
app.run()
"""
        ir = self.compiler.compile_py_source(deep_src)
        nodes = ir["nodes"]
        self.assertTrue(len(nodes) > 0)

        creates = [n for n in nodes if n["op"] == "CREATE_NODE"]
        self.assertEqual(len(creates), 11)

        appends = [n for n in nodes if n["op"] == "APPEND_CHILD"]
        self.assertEqual(len(appends), 11)

        texts = {n["id"]: n["value"] for n in nodes if n["op"] == "SET_TEXT"}
        self.assertTrue(any("Deep Header" in v for v in texts.values()))
        self.assertTrue(any("Nested Text" in v for v in texts.values()))

    def test_all_morphism_variants(self):
        for morph in ["glass", "neu", "clay", "holo"]:
            src = f"""
import tinpyui as tin
app = tin.App(title="Morph")
with app:
    tin.Card(morphism="{morph}")
app.run()
"""
            ir = self.compiler.compile_py_source(src)
            class_nodes = [n for n in ir["nodes"] if n.get("key") == "data-morphism" and n["value"] == f"{morph}-morphism"]
            self.assertEqual(len(class_nodes), 1)


class TestHMRTrackerEdgeCases(unittest.TestCase):
    def setUp(self):
        self.tracker = HMRTracker()

    def test_identical_sources_return_empty_patches(self):
        src = """
component App():
    Heading(text="Static"):
    Button(text="Ok"):
"""
        patches = self.tracker.compute_diff(src, src)
        self.assertEqual(len(patches), 0)

    def test_compute_diff_attribute_change(self):
        old_src = """
component App():
    Button(text="Submit", class_="btn-primary"):
"""
        new_src = """
component App():
    Button(text="Submit", class_="btn-accent neon-glow"):
"""
        patches = self.tracker.compute_diff(old_src, new_src)
        self.assertEqual(len(patches), 1)
        self.assertEqual(patches[0]["type"], "patch_node")
        self.assertEqual(patches[0]["action"], "SET_ATTRIBUTE")
        self.assertEqual(patches[0]["key"], "class")
        self.assertEqual(patches[0]["value"], "btn-accent neon-glow")

    def test_compute_diff_multiple_simultaneous_node_edits(self):
        old_src = """
component App():
    Heading(text="Title 1"):
    Button(text="Action 1"):
"""
        new_src = """
component App():
    Heading(text="Title 2"):
    Button(text="Action 2"):
"""
        patches = self.tracker.compute_diff(old_src, new_src)
        self.assertEqual(len(patches), 2)
        self.assertEqual(patches[0]["value"], "Title 2")
        self.assertEqual(patches[1]["value"], "Action 2")


class TestWasmMemoryBridgeStress(unittest.TestCase):
    def setUp(self):
        self.bridge = WasmMemoryBridge(capacity_nodes=32)

    def test_capacity_wrapping_modulo(self):
        # Node ID 35 should wrap to slot 35 % 32 = 3
        self.bridge.write_node_state(node_id=35, pos_x=99.5, pos_y=120.0)
        state = self.bridge.read_node_state(3)
        self.assertAlmostEqual(state["pos_x"], 99.5, places=4)
        self.assertAlmostEqual(state["pos_y"], 120.0, places=4)

    def test_batch_node_writes_integrity(self):
        for i in range(32):
            self.bridge.write_node_state(
                node_id=i,
                pos_x=float(i * 10),
                pos_y=float(i * 20),
                scale_x=1.0 + (i * 0.1),
                speed=float(i)
            )

        for i in range(32):
            state = self.bridge.read_node_state(i)
            self.assertAlmostEqual(state["pos_x"], float(i * 10), places=3)
            self.assertAlmostEqual(state["pos_y"], float(i * 20), places=3)
            self.assertAlmostEqual(state["scale_x"], 1.0 + (i * 0.1), places=3)
            self.assertAlmostEqual(state["speed"], float(i), places=3)


class TestCliBuildProgrammatic(unittest.TestCase):
    def test_cli_cmd_build_webgl_execution(self):
        import argparse
        from tinpyui.cli import cmd_build

        tmp_dir = tempfile.mkdtemp()
        try:
            entry = os.path.join(tmp_dir, "cli_test.py")
            with open(entry, "w", encoding="utf-8") as f:
                f.write("""
import tinpyui as tin
app = tin.App(title="CLI App")
with app:
    with tin.Section():
        tin.Heading("CLI Build Test")
app.run()
""")
            out_dist = os.path.join(tmp_dir, "dist_output")
            args = argparse.Namespace(
                file=entry,
                target_file=None,
                target="webgl",
                out=out_dist,
                app_name="CLI App",
                mobile=False,
                android=False,
                ios=False,
                desktop=False,
                package="com.cli.app",
                bundle_id="com.cli.app",
                apk=False,
                ipa=False
            )
            cmd_build(args)

            self.assertTrue(os.path.exists(os.path.join(out_dist, "index.html")))
            self.assertTrue(os.path.exists(os.path.join(out_dist, "app.ir.bin")))
            self.assertTrue(os.path.exists(os.path.join(out_dist, "app.ir.json")))
        finally:
            shutil.rmtree(tmp_dir, ignore_errors=True)


if __name__ == "__main__":
    unittest.main()
