package engine

import "slices"

// absentKind holds the receiver types that fail access before any lookup
const absentKind = KindMissing | KindNull

// kindOrAny treats a zero Kind as unknown
func (s *Shape) kindOrAny() Kind {
	if s.Kind == 0 {
		return KindAny
	}
	return s.Kind
}

// inferShape types declared inputs and the fields and elements they lead to. Literals keep their
// kind alone, so their access errors stay evaluation errors. Other nodes return nil
func inferShape(n *node, scope []typedName, env *Env) *Shape {
	switch n.kind {
	case nodeName:
		return nameShape(n.text, scope, env)

	case nodeRoot:
		return env.this

	case nodeLet:
		return n.children[1].shape

	case nodeAccess:
		return fieldShape(n, n.text)

	case nodeIndex:
		return indexShape(n)

	default:
		return nil
	}
}

// rootResult keeps the root's inferred kind, which resolves a zero Kind to unknown
func rootResult(root *node) Shape {
	result := Shape{Kind: root.inferred}
	if shape := resultShape(root); shape != nil {
		result = *shape
		result.Kind = root.inferred
	}
	return result
}

// resultShape adds the fields of an object literal result and the element shape of a map result
// to the inferred shape
func resultShape(n *node) *Shape {
	switch n.kind {
	case nodeLet:
		return resultShape(n.children[1])

	case nodeObject:
		return objectShape(n)

	case nodeMap:
		return mapShape(n)

	default:
		return n.shape
	}
}

func resultOf(n *node) *Shape {
	if shape := resultShape(n); shape != nil {
		return shape
	}
	return &Shape{Kind: n.inferred}
}

// nameShape lets a local binding hide a declared input of the same name
func nameShape(name string, scope []typedName, env *Env) *Shape {
	for _, bound := range slices.Backward(scope) {
		if bound.name == name {
			return bound.shape
		}
	}
	return env.input(name)
}

func fieldShape(n *node, name string) *Shape {
	receiver := receiverShape(n, KindObject)
	if receiver == nil {
		return nil
	}
	if field, ok := receiver.Fields[name]; ok {
		return memberShape(field, n.optional)
	}
	if receiver.Closed && n.optional {
		return &Shape{Kind: KindMissing}
	}
	return nil
}

func indexShape(n *node) *Shape {
	if name, ok := literalKey(n); ok {
		return fieldShape(n, name)
	}
	receiver := receiverShape(n, KindArray)
	if receiver == nil || receiver.Elem == nil {
		return nil
	}
	return memberShape(receiver.Elem, n.optional)
}

func objectShape(n *node) *Shape {
	for _, child := range n.children {
		if child.kind != nodeField {
			return nil
		}
	}
	fields := make(map[string]*Shape, len(n.children))
	for _, child := range n.children {
		fields[child.text] = resultOf(child.children[0])
	}
	return &Shape{
		Kind:   KindObject,
		Fields: fields,
		Closed: true,
	}
}

// mapShape keeps the body's shape as the element shape when the body's kind is known
func mapShape(n *node) *Shape {
	body := n.children[1]
	elem := resultShape(body)
	if elem == nil && !body.inferred.Known() {
		return nil
	}
	if elem == nil {
		elem = &Shape{Kind: body.inferred}
	}
	return &Shape{
		Kind: KindArray,
		Elem: elem,
	}
}

// memberShape types a present member. Plain access fails on an absent member, so it drops missing,
// and optional access adds it
func memberShape(member *Shape, optional bool) *Shape {
	kind := member.kindOrAny() &^ KindMissing
	if optional {
		kind |= KindMissing
	}
	if kind == member.Kind {
		return member
	}
	res := *member
	res.Kind = kind
	return &res
}

// receiverShape returns the receiver's shape when every value that reaches the lookup is want
func receiverShape(n *node, want Kind) *Shape {
	receiver := n.children[0]
	if receiver.shape == nil || receiver.inferred&^absentKind != want {
		return nil
	}
	return receiver.shape
}

// stageElement types the value binding of an unchained stage over an array
func stageElement(n *node) *Shape {
	if n.chained {
		return nil
	}
	if receiver := receiverShape(n, KindArray); receiver != nil {
		return receiver.Elem
	}
	return nil
}

func literalKey(n *node) (string, bool) {
	key := n.children[1]
	name, ok := key.value.(string)
	return name, ok && key.kind == nodeLiteral
}
