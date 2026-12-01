package engine

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

type (
	// Shape is a Kind with the known fields of its objects and the element shape of its arrays.
	// Shapes are shared with compiled programs and must not be mutated while in use
	Shape struct {
		Kind                     // Every type the value might have. Zero is unknown
		Fields map[string]*Shape // Known object fields
		Closed bool              // The object holds only its known fields
		Elem   *Shape            // Array element shape, when known
	}

	// Kind is the union of every runtime type an expression might evaluate to
	Kind uint16

	// typedName is a let or stage binding visible to the node being annotated
	typedName struct {
		name     string
		inferred Kind
		shape    *Shape
	}
)

const (
	KindBool Kind = 1 << iota
	KindNumber
	KindString
	KindArray
	KindObject
	KindNull
	KindMissing
	KindFunction
	KindAny
)

var kindNames = []struct {
	kind Kind
	name string
}{
	{KindBool, "bool"},
	{KindNumber, "number"},
	{KindString, "string"},
	{KindArray, "array"},
	{KindObject, "object"},
	{KindNull, "null"},
	{KindMissing, "missing"},
	{KindFunction, "function"},
	{KindAny, "any"},
}

// Has reports whether the kind includes any of the types in other
func (k Kind) Has(other Kind) bool {
	return other&k != 0
}

// Is reports whether the kind is exactly other
func (k Kind) Is(other Kind) bool {
	return k == other
}

// Known reports whether every possibility in the kind is statically known
func (k Kind) Known() bool {
	return !k.Has(KindAny)
}

// String renders the kind as its member type names joined with "|"
func (k Kind) String() string {
	var names []string
	for _, entry := range kindNames {
		if k.Has(entry.kind) {
			names = append(names, entry.name)
		}
	}
	return strings.Join(names, "|")
}

// StaticType returns the result types inferred during compilation
func (p *Program) StaticType() Kind {
	return p.result.Kind
}

// Shape returns the result shape inferred during compilation, with any known fields and elements
func (p *Program) Shape() *Shape {
	return &p.result
}

// resolve annotates a copy, keeping the expression reusable across environments
func (e *Expression) resolve(env *Env) (*node, error) {
	if env == nil {
		return nil, fmt.Errorf("%w: no environment", ErrFunction)
	}
	root := e.root.clone()
	lowerNode(root)
	if err := annotateType(root, nil, env); err != nil {
		return nil, err
	}
	return root, nil
}

// annotateType resolves globals, infers each node's type bottom-up, and rejects any operand whose
// known type can never succeed
func annotateType(n *node, scope []typedName, env *Env) error {
	if err := annotateChildren(n, scope, env); err != nil {
		return err
	}
	if value, ok := resolveGlobal(n, scope, env); ok {
		n.kind = nodeLiteral
		n.value = value
	}
	if n.shape = inferShape(n, scope, env); n.shape != nil {
		n.inferred = n.shape.kindOrAny()
	} else {
		n.inferred = computeType(n, scope)
	}
	return checkNode(n)
}

// annotateChildren scopes bindings as nameCollector.collect does
func annotateChildren(n *node, scope []typedName, env *Env) error {
	switch n.kind {
	case nodeMap, nodeFilter, nodeAny, nodeAll, nodeReduce:
		if err := annotateType(n.children[0], scope, env); err != nil {
			return err
		}
		if err := annotateAccumulator(n, scope, env); err != nil {
			return err
		}
		if n.bindingPattern() != nil {
			return annotateStagePattern(n, scope, env)
		}
		elem := stageElement(n)
		inner := scope[:len(scope):len(scope)]
		for _, name := range stageNames(n) {
			bound := typedName{
				name:     name,
				inferred: KindAny,
			}
			if elem != nil && name == n.valueBinding {
				bound.inferred = elem.kindOrAny()
				bound.shape = elem
			}
			inner = append(inner, bound)
		}
		return annotateType(n.children[1], inner, env)

	case nodeLet:
		value := n.children[0]
		if err := annotateType(value, scope, env); err != nil {
			return err
		}
		if n.bindingPattern() != nil {
			return annotateLetPattern(n, scope, env)
		}
		inner := scope[:len(scope):len(scope)]
		bound := typedName{
			name:     n.valueBinding,
			inferred: value.inferred,
			shape:    value.shape,
		}
		return annotateType(n.children[1], append(inner, bound), env)
	}
	for _, child := range n.children {
		if err := annotateType(child, scope, env); err != nil {
			return err
		}
	}
	return nil
}

func computeType(n *node, scope []typedName) Kind {
	switch n.kind {
	case nodeLiteral:
		return literalType(n.value)

	case nodeName:
		return nameType(n.text, scope)

	case nodeRoot:
		return KindAny

	case nodeLet:
		return n.children[1].inferred

	case nodeAccess, nodeIndex:
		if n.optional {
			return KindAny | KindMissing
		}
		return KindAny

	case nodeCall:
		callee := n.children[0]
		if fn, ok := callee.value.(*Function); ok && fn.Result != 0 {
			return fn.Result
		}
		return KindAny

	case nodeUnary:
		if n.text == opNot {
			return KindBool
		}
		return KindNumber

	case nodeBinary:
		return inferBinaryType(n)

	case nodeArray, nodeMap, nodeFilter:
		return KindArray

	case nodeObject:
		return KindObject

	case nodeAny, nodeAll:
		return KindBool

	case nodeReduce:
		return n.accumulator().children[1].inferred | n.children[1].inferred

	case nodeCase:
		return inferCaseType(n)

	default:
		return KindAny
	}
}

func literalType(value any) Kind {
	switch value.(type) {
	case nil:
		return KindNull

	case Missing:
		return KindMissing

	case bool:
		return KindBool

	case float64, int, json.Number:
		return KindNumber

	case string:
		return KindString

	case []any:
		return KindArray

	case map[string]any:
		return KindObject

	case *Function:
		return KindFunction

	default:
		return KindAny
	}
}

func nameType(name string, scope []typedName) Kind {
	for _, bound := range slices.Backward(scope) {
		if bound.name == name {
			return bound.inferred
		}
	}
	return KindAny
}

func resolveGlobal(n *node, scope []typedName, env *Env) (any, bool) {
	if n.kind != nodeName {
		return nil, false
	}
	for _, bound := range scope {
		if bound.name == n.text {
			return nil, false
		}
	}
	return env.resolve(n.text)
}

func inferBinaryType(n *node) Kind {
	switch n.text {
	case opEq, opNeq, opLt, opLte, opGt, opGte, opIn, opAnd, opOr:
		return KindBool

	case opCoalesce:
		left := n.children[0].inferred
		if left.Known() && !left.Has(KindMissing) {
			return left
		}
		left &^= KindMissing
		return left | n.children[1].inferred

	case opAdd:
		left := n.children[0].inferred
		switch {
		case left.Is(KindString):
			return KindString

		case left.Is(KindNumber):
			return KindNumber

		default:
			return KindNumber | KindString
		}

	default: // opSub, opMul, opDiv, opMod
		return KindNumber
	}
}

func inferCaseType(n *node) Kind {
	var result Kind
	last := len(n.children) - 1
	for i := 1; i < last; i += 2 {
		result |= n.children[i].inferred
	}
	return result | n.children[last].inferred
}
