package compiler

import (
	"encoding/json"
	"fmt"
)

// PyASTPayload represents the serialized component tree emitted by tinpyui.core.py_compiler.
type PyASTPayload struct {
	Components []PyComponent `json:"components"`
}

type PyComponent struct {
	Name      string       `json:"name"`
	States    []PyState    `json:"states,omitempty"`
	Mutations []PyMutation `json:"mutations,omitempty"`
	RootNodes []PyNode     `json:"root_nodes"`
}

type PyState struct {
	Name    string `json:"name"`
	Initial string `json:"initial"`
}

type PyMutation struct {
	FuncName string       `json:"func_name"`
	Body     []PyMutOp    `json:"body"`
}

type PyMutOp struct {
	Op       string `json:"op"`
	StateKey string `json:"state_key"`
	Value    string `json:"value"`
}

type PyNode struct {
	Name       string            `json:"name"`
	Args       []string          `json:"args,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
	Children   []PyNode          `json:"children,omitempty"`
	IsFString  bool              `json:"is_fstring,omitempty"`
}

// ParsePythonASTJSON converts a Python-emitted AST JSON payload into compiler Components.
func ParsePythonASTJSON(data []byte) ([]*Component, error) {
	var payload PyASTPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("invalid Python AST JSON: %w", err)
	}

	var components []*Component
	for _, pc := range payload.Components {
		comp := &Component{
			Name:      pc.Name,
			States:    make([]*StateDecl, 0, len(pc.States)),
			Mutations: make([]*DefNode, 0, len(pc.Mutations)),
			RootNodes: make([]ASTNode, 0, len(pc.RootNodes)),
		}
		for _, ps := range pc.States {
			comp.States = append(comp.States, &StateDecl{
				Name:    ps.Name,
				Initial: ps.Initial,
			})
		}
		for _, pm := range pc.Mutations {
			mut := &DefNode{
				FuncName:  pm.FuncName,
				Mutations: make([]MutationNode, 0, len(pm.Body)),
			}
			for _, op := range pm.Body {
				operator := op.Op
				switch operator {
				case "INCREMENT":
					operator = "+="
				case "DECREMENT":
					operator = "-="
				case "ASSIGN", "":
					operator = "="
				}
				mut.Mutations = append(mut.Mutations, MutationNode{
					Operator: operator,
					StateKey: op.StateKey,
					Value:    op.Value,
				})
			}
			comp.Mutations = append(comp.Mutations, mut)
		}
		for _, pn := range pc.RootNodes {
			comp.RootNodes = append(comp.RootNodes, convertPyNode(pn))
		}
		components = append(components, comp)
	}

	return components, nil
}

func convertPyNode(pn PyNode) *Node {
	attrs := make(map[string]string, len(pn.Attributes))
	for k, v := range pn.Attributes {
		attrs[k] = v
	}
	args := append([]string(nil), pn.Args...)
	isFString := pn.IsFString
	if len(args) == 0 {
		if txt, ok := attrs["text"]; ok && fStringRegex.MatchString(txt) {
			args = []string{txt}
			isFString = true
			delete(attrs, "text")
		}
	}
	children := make([]ASTNode, 0, len(pn.Children))
	for _, c := range pn.Children {
		children = append(children, convertPyNode(c))
	}
	return &Node{
		Name:       pn.Name,
		Args:       args,
		Attributes: attrs,
		Children:   children,
		IsFString:  isFString,
	}
}
