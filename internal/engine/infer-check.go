package engine

import "fmt"

// operand names a checked operand, rendered only when its check fails
type operand struct {
	owner string
	role  string
	index int // 1-based argument position, or 0 for other operands
}

func (o operand) String() string {
	if o.index > 0 {
		return fmt.Sprintf("%s %s %d", o.owner, o.role, o.index)
	}
	return o.owner + " " + o.role
}

func checkNode(n *node) error {
	switch n.kind {
	case nodeCall:
		what := operand{
			owner: "call",
			role:  "callee",
		}
		callee := n.children[0]
		if err := requireKind(callee, KindFunction, what); err != nil {
			return err
		}
		if fn, ok := callee.value.(*Function); ok {
			return checkCallArgs(n, fn)
		}
		if callee.kind == nodeLiteral {
			return operandError(expectFunction)
		}
		return checkSpreads(n, KindArray)

	case nodeUnary:
		return checkUnary(n)

	case nodeBinary:
		return checkBinary(n)

	case nodeAccess:
		return checkReceiver(n, KindObject)

	case nodeIndex:
		return checkIndex(n)

	case nodeArray:
		return checkSpreads(n, KindArray)

	case nodeObject:
		return checkSpreads(n, KindObject)

	case nodeComputed:
		what := operand{
			owner: "computed member",
			role:  "key",
		}
		return requireKind(n.children[0], KindString, what)

	case nodeCase:
		return checkCase(n)

	case nodeLet:
		if n.valueBinding == caseSubject {
			return checkMatch(n)
		}

	case nodeAny, nodeAll, nodeFilter:
		return checkBoolBody(n)
	}
	return nil
}

// paramKind accepts any value when kinds are undeclared and repeats the last declared kind for
// later arguments
func paramKind(fn *Function, i int) Kind {
	if len(fn.Params) == 0 {
		return ^Kind(0)
	}
	if i < len(fn.Params) {
		return fn.Params[i]
	}
	return fn.Params[len(fn.Params)-1]
}

// checkCallArgs checks arguments by position until the first spread, after which positions are
// unknown, so only the spread sources are checked
func checkCallArgs(n *node, fn *Function) error {
	for i, child := range n.children[1:] {
		if child.kind == nodeSpread {
			return checkSpreads(n, KindArray)
		}
		expected := paramKind(fn, i)
		what := operand{
			owner: n.children[0].text,
			role:  "argument",
			index: i + 1,
		}
		if err := requireKind(child, expected, what); err != nil {
			return err
		}
	}
	return nil
}

// requireKind fails when n's known kind shares nothing with allowed, and records allowed as what n
// needs from the input it reads
func requireKind(n *node, allowed Kind, what operand) error {
	n.source.require(allowed)
	actual := n.inferred
	if !actual.Known() || actual&allowed != 0 {
		return nil
	}
	return fmt.Errorf("%w: %s must be %s, not %s", ErrType, what, allowed, actual)
}

func checkUnary(n *node) error {
	what := operand{
		owner: n.text,
		role:  "operand",
	}
	if n.text == opNot {
		return requireKind(n.children[0], KindBool, what)
	}
	return requireKind(n.children[0], KindNumber, what)
}

func checkBinary(n *node) error {
	left := n.children[0]
	right := n.children[1]
	switch n.text {
	case opAnd, opOr:
		what := operand{
			owner: n.text,
			role:  "left operand",
		}
		if err := requireKind(left, KindBool, what); err != nil {
			return err
		}
		what.role = "right operand"
		return requireKind(right, KindBool, what)

	case opIn:
		what := operand{
			owner: opIn,
			role:  "right operand",
		}
		return requireKind(right, KindArray, what)

	case opEq, opNeq, opCoalesce:
		return nil // structural equality and coalesce accept any type

	case opSub, opMul, opDiv, opMod:
		what := operand{
			owner: n.text,
			role:  "left operand",
		}
		if err := requireKind(left, KindNumber, what); err != nil {
			return err
		}
		what.role = "right operand"
		return requireKind(right, KindNumber, what)

	default: // opAdd, opLt, opLte, opGt, opGte
		return checkStringOrNumber(n.text, left, right)
	}
}

// checkStringOrNumber mirrors vm.go's Add/Lt/Lte/Gt/Gte. A string left operand requires a string
// right operand. Anything else runs both through number()
func checkStringOrNumber(op string, left, right *node) error {
	leftKind := left.inferred
	if !leftKind.Known() {
		requireStringOrNumber(left, right)
		return nil
	}
	what := operand{
		owner: op,
		role:  "right operand",
	}
	if leftKind.Is(KindString) {
		return requireKind(right, KindString, what)
	}
	if leftKind&KindNumber == 0 {
		allowed := KindNumber | KindString
		return fmt.Errorf("%w: %s left operand must be %s, not %s", ErrType, op, allowed, leftKind)
	}
	return requireKind(right, KindNumber, what)
}

// requireStringOrNumber records what an unknown left operand needs: a string or a number, matching
// the right operand when its kind is known, and a right operand of either kind
func requireStringOrNumber(left, right *node) {
	allowed := KindNumber | KindString
	if rightKind := right.inferred; rightKind.Known() && rightKind&allowed != 0 {
		allowed &= rightKind
	}
	left.source.require(allowed)
	right.source.require(KindNumber | KindString)
}

func checkIndex(n *node) error {
	if err := checkReceiver(n, collectionKind); err != nil {
		return err
	}
	key := n.children[1]
	what := operand{
		owner: "index",
		role:  "key",
	}
	switch receiverKind := effectiveReceiverKind(n); {
	case receiverKind.Is(KindObject):
		return requireKind(key, KindString, what)

	case receiverKind.Is(KindArray):
		return requireKind(key, KindNumber, what)

	default:
		return nil
	}
}

// effectiveReceiverKind excludes missing for optional access/index, since it short-circuits before
// the container check
func effectiveReceiverKind(n *node) Kind {
	receiverKind := n.children[0].inferred
	if n.optional {
		receiverKind &^= KindMissing
	}
	return receiverKind
}

// checkReceiver mirrors accessChild: missing or null receivers fail with ErrMissing, not ErrType.
// Optional access also takes a missing receiver
func checkReceiver(n *node, allowed Kind) error {
	needed := allowed
	if n.optional {
		needed |= KindMissing
	}
	n.children[0].source.require(needed)
	receiverKind := effectiveReceiverKind(n)
	if !receiverKind.Known() || receiverKind == 0 {
		return nil
	}
	if receiverKind&^(KindMissing|KindNull) == 0 {
		return fmt.Errorf("%w: access receiver is always missing or null", ErrMissing)
	}
	if receiverKind&allowed == 0 {
		return fmt.Errorf("%w: access receiver must be %s, not %s", ErrType, allowed, receiverKind)
	}
	return nil
}

// checkSpreads validates spread entries in arrays, objects, and calls
func checkSpreads(n *node, want Kind) error {
	for _, child := range n.children {
		if child.kind != nodeSpread {
			continue
		}
		source := child.children[0]
		if err := checkContainerSource(source, want); err != nil {
			return err
		}
	}
	return nil
}

// checkContainerSource mirrors vm.go's Concat/Merge: missing and null sources are skipped, so only
// the remaining types are checked
func checkContainerSource(n *node, want Kind) error {
	n.source.require(want | absentKind)
	sourceKind := n.inferred &^ (KindMissing | KindNull)
	if !sourceKind.Known() || sourceKind == 0 {
		return nil
	}
	if !sourceKind.Has(want) {
		return fmt.Errorf("%w: spread source must be %s, not %s", ErrType, want, sourceKind)
	}
	return nil
}

// checkCase mirrors vm.go's CondJump: every arm's condition must be boolean
func checkCase(n *node) error {
	last := len(n.children) - 1
	what := operand{
		owner: "case",
		role:  "condition",
	}
	for i := 0; i < last; i += 2 {
		condition := n.children[i]
		if err := requireKind(condition, KindBool, what); err != nil {
			return err
		}
	}
	return nil
}

// checkMatch mirrors vm.go's Eq: values of different types are never equal, so an arm whose value
// can't share a type with the subject never matches
func checkMatch(n *node) error {
	subject := n.children[0].inferred
	if !subject.Known() {
		return nil
	}
	arms := n.children[1].children
	what := operand{
		owner: "case",
		role:  "value",
	}
	for i := 0; i < len(arms)-1; i += 2 {
		value := arms[i].children[1]
		if err := requireKind(value, subject, what); err != nil {
			return err
		}
	}
	return nil
}

// checkBoolBody mirrors vm.go's CondJump: any/all/filter re-check their body as a condition on
// every iteration
func checkBoolBody(n *node) error {
	what := operand{
		owner: collectionNames[n.kind],
		role:  "body",
	}
	return requireKind(n.children[1], KindBool, what)
}
