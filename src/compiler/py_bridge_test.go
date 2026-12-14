package compiler

import (
	"testing"
)

func TestParsePythonASTJSONAndGenerateIR(t *testing.T) {
	payload := []byte(`{
		"components": [
			{
				"name": "Main",
				"states": [
					{"name": "count", "initial": "0"}
				],
				"mutations": [
					{
						"func_name": "__py_mut_1",
						"body": [
							{"op": "INCREMENT", "state_key": "count", "value": "1"}
						]
					}
				],
				"root_nodes": [
					{
						"name": "Container",
						"attributes": {"class_": "p-8"},
						"children": [
							{
								"name": "Heading",
								"attributes": {"text": "Python Counter"}
							},
							{
								"name": "Text",
								"attributes": {"text": "Count: {count}", "color": "neon-cyan"}
							},
							{
								"name": "Button",
								"attributes": {"text": "Add 1", "on_click": "__py_mut_1"}
							}
						]
					}
				]
			}
		]
	}`)

	comps, err := ParsePythonASTJSON(payload)
	if err != nil {
		t.Fatalf("ParsePythonASTJSON failed: %v", err)
	}
	if len(comps) != 1 || comps[0].Name != "Main" {
		t.Fatalf("Expected Main component, got %+v", comps)
	}

	gen := NewIRGenerator()
	blueprint := gen.Generate(comps)

	if blueprint.Metadata.RuntimeABI != 4 {
		t.Errorf("Expected ABI 4, got %d", blueprint.Metadata.RuntimeABI)
	}
	if _, ok := blueprint.Mutations["__py_mut_1"]; !ok {
		t.Errorf("Expected mutation __py_mut_1 in blueprint")
	}

	hasState := false
	hasBindText := false
	hasEvent := false
	for _, inst := range blueprint.Nodes {
		if inst.Op == OpDeclareState && inst.Key == "count" {
			hasState = true
		}
		if inst.Op == OpBindText && inst.Template == "Count: {}" && len(inst.StateKeys) == 1 && inst.StateKeys[0] == "count" {
			hasBindText = true
		}
		if inst.Op == OpAddEvent && inst.Mutation == "__py_mut_1" {
			hasEvent = true
		}
	}
	if !hasState || !hasBindText || !hasEvent {
		t.Errorf("Missing IR instructions: state=%v bindText=%v event=%v", hasState, hasBindText, hasEvent)
	}

	html := GenerateHydrationShell(blueprint)
	if len(html) == 0 || !containsSubstr(html, `<div id="tinui-root"></div>`) {
		t.Errorf("Expected clean root mount <div id=\"tinui-root\"></div> in HTML shell")
	}
}

func containsSubstr(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
