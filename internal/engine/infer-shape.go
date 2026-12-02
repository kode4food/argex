package engine

import "slices"

// inputNeed is what an expression needs from one part of its input: the kinds its uses accept, and
// the fields and elements it reads
type inputNeed struct {
	kind   Kind
	joined bool
	fields map[string]*inputNeed
	elem   *inputNeed
}

// field returns the need of a field, creating it on its first read
func (n *inputNeed) field(name string) *inputNeed {
	if n == nil {
		return nil
	}
	if res, ok := n.fields[name]; ok {
		return res
	}
	if n.fields == nil {
		n.fields = map[string]*inputNeed{}
	}
	res := &inputNeed{}
	n.fields[name] = res
	return res
}

// element returns the need of the elements, creating it on their first read
func (n *inputNeed) element() *inputNeed {
	if n == nil {
		return nil
	}
	if n.elem == nil {
		n.elem = &inputNeed{}
	}
	return n.elem
}

// require narrows the kinds this part of the input may have to those a use accepts. Uses that
// disagree may sit in different branches, so from then on the kinds every such use accepts stay,
// and a later use only adds kinds when it disagrees with all of them
func (n *inputNeed) require(allowed Kind) {
	if n == nil || !allowed.Known() {
		return
	}
	switch {
	case n.kind == 0:
		n.kind = allowed

	case n.kind&allowed == 0:
		n.joined = true
		n.kind |= allowed

	case !n.joined:
		n.kind &= allowed
	}
}

// shape reports the need as a Shape. Reading fields or elements implies an object or an array when
// no use names the kinds
func (n *inputNeed) shape() Shape {
	res := Shape{Kind: n.kind}
	if res.Kind == 0 && len(n.fields) > 0 {
		res.Kind |= KindObject
	}
	if res.Kind == 0 && n.elem != nil {
		res.Kind |= KindArray
	}
	if len(n.fields) > 0 {
		res.Fields = make(map[string]*Shape, len(n.fields))
		for name, need := range n.fields {
			field := need.shape()
			res.Fields[name] = &field
		}
	}
	if n.elem != nil {
		elem := n.elem.shape()
		res.Elem = &elem
	}
	return res
}

// inputSource returns the part of the input a node reads: this, a bare name, or a field or element
// reached from them. Other nodes return nil
func inputSource(n *node, scope []typedName, inf inference) *inputNeed {
	switch n.kind {
	case nodeName:
		return nameSource(n.text, scope, inf.input)

	case nodeRoot:
		return inf.input

	case nodeLet:
		return n.children[1].source

	case nodeAccess:
		return memberSource(n, n.children[0].source.field(n.text))

	case nodeIndex:
		receiver := n.children[0].source
		if name, ok := literalKey(n); ok {
			return memberSource(n, receiver.field(name))
		}
		return memberSource(n, receiver.element())

	default:
		return nil
	}
}

// nameSource lets a local binding hide the input field a bare name reads
func nameSource(name string, scope []typedName, input *inputNeed) *inputNeed {
	for _, bound := range slices.Backward(scope) {
		if bound.name == name {
			return bound.source
		}
	}
	return input.field(name)
}

// memberSource records that plain access fails on an absent member, so the member is present
func memberSource(n *node, member *inputNeed) *inputNeed {
	if !n.optional {
		member.require(presentKind)
	}
	return member
}

func literalKey(n *node) (string, bool) {
	key := n.children[1]
	name, ok := key.value.(string)
	return name, ok && key.kind == nodeLiteral
}

// stageElement returns the input part an unchained stage binds to each element. Every stage needs a
// collection to iterate
func stageElement(n *node) *inputNeed {
	receiver := n.children[0].source
	receiver.require(collectionKind)
	if n.chained {
		return nil
	}
	return receiver.element()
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

// resultShape returns the fields of an object literal result and the element shape of a map result,
// or nil for any other result
func resultShape(n *node) *Shape {
	switch n.kind {
	case nodeLet:
		return resultShape(n.children[1])

	case nodeObject:
		return objectShape(n)

	case nodeMap:
		return mapShape(n)

	default:
		return nil
	}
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

func resultOf(n *node) *Shape {
	if shape := resultShape(n); shape != nil {
		return shape
	}
	return &Shape{Kind: n.inferred}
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
