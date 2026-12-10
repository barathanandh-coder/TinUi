"""
TinPyUI Python-to-IR (ABI v4) AST Bridge.

Executes a TinPyUI Python application module in AST-extraction mode
(without opening GUI windows) and serializes its Node hierarchy,
Signals, and mutations into the canonical JSON AST payload consumed
by the Go compiler's IRGenerator, HTML Hydrator, and Binary Encoder.
"""

import ast
import inspect
import json
import os
import runpy
import sys
from pathlib import Path
from typing import Any, Callable, Dict, List, Optional, Tuple

from .node import Node
from .primitives import _context_stack
from .signals import Signal


def _prop_to_str(val: Any, signal_names: Dict[int, str]) -> Optional[str]:
    """Converts a Python Node prop value into a compiler attribute string."""
    if val is None or callable(val):
        return None
    if isinstance(val, Signal):
        name = signal_names.get(val.slot_id, f"signal_{val.slot_id}")
        return f"{{{name}}}"
    if isinstance(val, bool):
        return "true" if val else "false"
    if isinstance(val, (list, dict)):
        return json.dumps(val)
    return str(val)


def _extract_mutation_ops_from_callable(
    fn: Callable[..., Any],
    signal_names: Dict[int, str],
) -> List[Dict[str, str]]:
    """Best-effort extraction of state mutations from a Python callback or lambda."""
    ops: List[Dict[str, str]] = []
    tree = None
    try:
        src = inspect.cleandoc(inspect.getsource(fn))
        tree = ast.parse(src)
    except Exception:
        try:
            code_obj = getattr(fn, "__code__", None)
            if code_obj and os.path.exists(code_obj.co_filename):
                lines = Path(code_obj.co_filename).read_text(encoding="utf-8").splitlines()
                line_idx = max(0, code_obj.co_firstlineno - 1)
                snippet = lines[line_idx].strip()
                if "lambda" in snippet:
                    snippet = snippet[snippet.index("lambda"):]
                    # Trim trailing unmatched ')' or ',' from call arguments
                    while snippet.endswith((",", ")")):
                        try:
                            tree = ast.parse(snippet)
                            break
                        except SyntaxError:
                            snippet = snippet[:-1].rstrip()
                if tree is None:
                    tree = ast.parse(inspect.cleandoc("\n".join(lines[line_idx:])))
        except Exception:
            return ops

    if tree is None:
        return ops

    for node in ast.walk(tree):
        # Match: sig.set(expr)
        if isinstance(node, ast.Call) and isinstance(node.func, ast.Attribute):
            if node.func.attr == "set" and isinstance(node.func.value, ast.Name):
                state_key = node.func.value.id
                if node.args:
                    arg = node.args[0]
                    # Check sig.value + 1 / sig.value - 1
                    if isinstance(arg, ast.BinOp) and isinstance(arg.right, ast.Constant):
                        val_str = str(arg.right.value)
                        if isinstance(arg.op, ast.Add):
                            ops.append({"op": "INCREMENT", "state_key": state_key, "value": val_str})
                            continue
                        if isinstance(arg.op, ast.Sub):
                            ops.append({"op": "DECREMENT", "state_key": state_key, "value": val_str})
                            continue
                    if isinstance(arg, ast.Constant):
                        ops.append({"op": "ASSIGN", "state_key": state_key, "value": str(arg.value)})
                        continue
        # Match: sig.value += 1 / sig.value -= 1 / count += 1
        if isinstance(node, ast.AugAssign):
            target_name = None
            if isinstance(node.target, ast.Name):
                target_name = node.target.id
            elif isinstance(node.target, ast.Attribute) and isinstance(node.target.value, ast.Name):
                target_name = node.target.value.id
            if target_name and isinstance(node.value, ast.Constant):
                op_name = "INCREMENT" if isinstance(node.op, ast.Add) else "DECREMENT" if isinstance(node.op, ast.Sub) else ""
                if op_name:
                    ops.append({"op": op_name, "state_key": target_name, "value": str(node.value.value)})
        # Match: sig.value = val
        if isinstance(node, ast.Assign) and len(node.targets) == 1:
            tgt = node.targets[0]
            target_name = None
            if isinstance(tgt, ast.Attribute) and tgt.attr == "value" and isinstance(tgt.value, ast.Name):
                target_name = tgt.value.id
            if target_name and isinstance(node.value, ast.Constant):
                ops.append({"op": "ASSIGN", "state_key": target_name, "value": str(node.value.value)})

    return ops


def _node_to_py_node(
    node: Node,
    signal_names: Dict[int, str],
    mutations: List[Dict[str, Any]],
    mut_counter: List[int],
) -> Dict[str, Any]:
    """Converts a runtime Node tree into a PyNode dict for Go IRGenerator."""
    tag = node.tag
    if tag == "Window":
        tag = "Container"

    attrs: Dict[str, str] = {}
    for k, v in node.props.items():
        if k in ("on_click", "onClick") and callable(v):
            ops = _extract_mutation_ops_from_callable(v, signal_names)
            if ops:
                mut_counter[0] += 1
                fn_name = f"__py_mut_{mut_counter[0]}"
                mutations.append({"func_name": fn_name, "body": ops})
                attrs["on_click"] = fn_name
            continue

        if k in ("variable", "value") and isinstance(v, Signal):
            sig_name = signal_names.get(v.slot_id, f"signal_{v.slot_id}")
            attrs["bind"] = sig_name
            continue

        if k == "class":
            k = "class_"

        if k == "text" and callable(v):
            # Support lambda: f"Count: {count.value}" by inspecting closure or evaluating
            try:
                attrs["text"] = str(v())
            except Exception:
                pass
            continue

        sval = _prop_to_str(v, signal_names)
        if sval is not None and sval != "":
            attrs[k] = sval

    children = [
        _node_to_py_node(c, signal_names, mutations, mut_counter)
        for c in node.children
    ]

    return {
        "name": tag,
        "attributes": attrs,
        "children": children,
    }


def extract_ast_from_app(
    app: Any,
    extra_namespace: Optional[Dict[str, Any]] = None,
) -> Dict[str, Any]:
    """Extracts PyASTPayload from an App instance and optional module namespace."""
    signal_names: Dict[int, str] = {}
    states: List[Dict[str, str]] = []
    seen_slots: set = set()

    sources = []
    if extra_namespace:
        sources.append(extra_namespace)
    sources.append(getattr(app, "__dict__", {}))

    for src in sources:
        for name, val in src.items():
            if isinstance(val, Signal) and val.slot_id not in seen_slots:
                seen_slots.add(val.slot_id)
                signal_names[val.slot_id] = name
                states.append({"name": name, "initial": str(val.value)})

    root_nodes_src: List[Node] = []
    if getattr(app, "root_node", None) is not None:
        if app.root_node.tag == "Main":
            root_nodes_src.extend(app.root_node.children)
        else:
            root_nodes_src.append(app.root_node)
    if not root_nodes_src and getattr(app, "widgets", None):
        root_nodes_src.extend(app.widgets)
    if not root_nodes_src and hasattr(app, "build"):
        built = app.build()
        if isinstance(built, Node):
            root_nodes_src.append(built)

    mutations: List[Dict[str, Any]] = []
    mut_counter = [0]
    root_nodes = [
        _node_to_py_node(n, signal_names, mutations, mut_counter)
        for n in root_nodes_src
    ]

    return {
        "components": [
            {
                "name": "Main",
                "states": states,
                "mutations": mutations,
                "root_nodes": root_nodes,
            }
        ]
    }


def extract_ast_from_file(py_path: str) -> Dict[str, Any]:
    """Executes a TinPyUI .py file in AST-extraction mode and returns PyASTPayload."""
    from .. import app as app_mod

    abs_path = str(Path(py_path).resolve())
    parent_dir = str(Path(abs_path).parent)

    old_env = os.environ.get("TINPYUI_EXTRACT_AST")
    os.environ["TINPYUI_EXTRACT_AST"] = "1"
    app_mod._LAST_EXTRACTED_APP = None
    _context_stack.clear()

    added_sys_path = False
    if parent_dir not in sys.path:
        sys.path.insert(0, parent_dir)
        added_sys_path = True

    try:
        ns = runpy.run_path(abs_path, run_name="__main__")
    finally:
        if added_sys_path and parent_dir in sys.path:
            sys.path.remove(parent_dir)
        _context_stack.clear()
        if old_env is None:
            os.environ.pop("TINPYUI_EXTRACT_AST", None)
        else:
            os.environ["TINPYUI_EXTRACT_AST"] = old_env

    target_app = app_mod._LAST_EXTRACTED_APP
    if target_app is None:
        for val in ns.values():
            if isinstance(val, app_mod.App):
                target_app = val
                break
            if isinstance(val, type) and issubclass(val, app_mod.App) and val is not app_mod.App:
                target_app = val()
                break

    if target_app is None:
        raise ValueError(f"No tinpyui.App instance or subclass found in {py_path}")

    return extract_ast_from_app(target_app, extra_namespace=ns)


def main():
    import argparse

    parser = argparse.ArgumentParser(description="TinPyUI Python AST Emitter")
    parser.add_argument("--emit-ast", required=True, help="Path to .py entry file")
    args = parser.parse_args()

    payload = extract_ast_from_file(args.emit_ast)
    print(json.dumps(payload))


if __name__ == "__main__":
    main()
