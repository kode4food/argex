package engine

import (
	"encoding/json"
	"fmt"
	"slices"
)

type (
	// inference is one annotation's state: the environment's globals and what the expression needs
	// from its input
	inference struct {
		env   *Env
		input *inputNeed
	}

	// typedName is a let or stage binding visible to the node being annotated, and the part of the
	// input it reads, if any
	typedName struct {
		name     string
		inferred Kind
		source   *inputNeed
	}
)

// resolve annotates a copy, keeping the expression reusable across environments, and records what
// the expression needs from its input in input
func (e *Expression) resolve(env *Env, input *inputNeed) (*node, error) {
	if env == nil {
		return nil, fmt.Errorf("%w: no environment", ErrFunction)
	}
	root := e.root.clone()
	lowerNode(root)
	inf := inference{
		env:   env,
		input: input,
	}
	if err := annotateType(root, nil, inf); err != nil {
		return nil, err
	}
	return root, nil
}

// annotateType resolves globals, infers each node's type bottom-up, and rejects any operand whose
// known type can never succeed
func annotateType(n *node, scope []typedName, inf inference) error {
	if err := annotateChildren(n, scope, inf); err != nil {
		return err
	}
	if value, ok := resolveGlobal(n, scope, inf); ok {
		n.kind = nodeLiteral
		n.value = value
	}
	n.source = inputSource(n, scope, inf)
	n.inferred = computeKind(n, scope)
	return checkNode(n)
}

// annotateChildren scopes bindings as nameCollector.collect does
func annotateChildren(n *node, scope []typedName, inf inference) error {
	switch n.kind {
	case nodeMap, nodeFilter, nodeAny, nodeAll, nodeReduce:
		if err := annotateType(n.children[0], scope, inf); err != nil {
			return err
		}
		if err := annotateAccumulator(n, scope, inf); err != nil {
			return err
		}
		if n.bindingPattern() != nil {
			return annotateStagePattern(n, scope, inf)
		}
		elem := stageElement(n)
		inner := scope[:len(scope):len(scope)]
		for _, name := range stageNames(n) {
			bound := typedName{
				name:     name,
				inferred: KindAny,
			}
			if name == n.valueBinding {
				bound.source = elem
			}
			inner = append(inner, bound)
		}
		return annotateType(n.children[1], inner, inf)

	case nodeLet:
		value := n.children[0]
		if err := annotateType(value, scope, inf); err != nil {
			return err
		}
		if n.bindingPattern() != nil {
			return annotateLetPattern(n, scope, inf)
		}
		inner := scope[:len(scope):len(scope)]
		bound := typedName{
			name:     n.valueBinding,
			inferred: value.inferred,
			source:   value.source,
		}
		return annotateType(n.children[1], append(inner, bound), inf)
	}
	for _, child := range n.children {
		if err := annotateType(child, scope, inf); err != nil {
			return err
		}
	}
	return nil
}

func computeKind(n *node, scope []typedName) Kind {
	switch n.kind {
	case nodeLiteral:
		return literalKind(n.value)

	case nodeName:
		return nameKind(n.text, scope)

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
		return binaryKind(n)

	case nodeArray, nodeMap, nodeFilter:
		return KindArray

	case nodeObject:
		return KindObject

	case nodeAny, nodeAll:
		return KindBool

	case nodeReduce:
		return n.accumulator().children[1].inferred | n.children[1].inferred

	case nodeCase:
		return caseKind(n)

	default:
		return KindAny
	}
}

func literalKind(value any) Kind {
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

func nameKind(name string, scope []typedName) Kind {
	for _, bound := range slices.Backward(scope) {
		if bound.name == name {
			return bound.inferred
		}
	}
	return KindAny
}

func resolveGlobal(n *node, scope []typedName, inf inference) (any, bool) {
	if n.kind != nodeName {
		return nil, false
	}
	for _, bound := range scope {
		if bound.name == n.text {
			return nil, false
		}
	}
	return inf.env.resolve(n.text)
}

func binaryKind(n *node) Kind {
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

func caseKind(n *node) Kind {
	var result Kind
	last := len(n.children) - 1
	for i := 1; i < last; i += 2 {
		result |= n.children[i].inferred
	}
	return result | n.children[last].inferred
}
