package engine

import "fmt"

// operand names a checked operand, rendered only when its check fails
type operand struct {
	owner string
	role  string
	index int // 1-based argument position, or 0 for other operands
}

var (
	numericSet    = KindNumber
	collectionSet = KindArray | KindObject
)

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
		if err := requireType(callee, KindFunction, what); err != nil {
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
		if err := checkReceiver(n, KindObject); err != nil {
			return err
		}
		return checkField(n, n.text)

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
		return requireType(n.children[0], KindString, what)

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

// paramType accepts any value when types are undeclared and repeats the last declared type for
// later arguments
func paramType(fn *Function, i int) Kind {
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
		expected := paramType(fn, i)
		what := operand{
			owner: n.children[0].text,
			role:  "argument",
			index: i + 1,
		}
		if err := requireType(child, expected, what); err != nil {
			return err
		}
	}
	return nil
}

// requireType fails when n's known type has no overlap with allowed
func requireType(n *node, allowed Kind, what operand) error {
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
		return requireType(n.children[0], KindBool, what)
	}
	return requireType(n.children[0], numericSet, what)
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
		if err := requireType(left, KindBool, what); err != nil {
			return err
		}
		what.role = "right operand"
		return requireType(right, KindBool, what)

	case opIn:
		what := operand{
			owner: opIn,
			role:  "right operand",
		}
		return requireType(right, KindArray, what)

	case opEq, opNeq, opCoalesce:
		return nil // structural equality and coalesce accept any type

	case opSub, opMul, opDiv, opMod:
		what := operand{
			owner: n.text,
			role:  "left operand",
		}
		if err := requireType(left, numericSet, what); err != nil {
			return err
		}
		what.role = "right operand"
		return requireType(right, numericSet, what)

	default: // opAdd, opLt, opLte, opGt, opGte
		return checkStringOrNumber(n.text, left, right)
	}
}

// checkStringOrNumber mirrors vm.go's Add/Lt/Lte/Gt/Gte. A string left operand requires a string
// right operand. Anything else runs both through number()
func checkStringOrNumber(op string, left, right *node) error {
	leftType := left.inferred
	if !leftType.Known() {
		return nil
	}
	what := operand{
		owner: op,
		role:  "right operand",
	}
	if leftType.Is(KindString) {
		return requireType(right, KindString, what)
	}
	if leftType&numericSet == 0 {
		allowed := numericSet | KindString
		return fmt.Errorf("%w: %s left operand must be %s, not %s", ErrType, op, allowed, leftType)
	}
	return requireType(right, numericSet, what)
}

func checkIndex(n *node) error {
	if err := checkReceiver(n, collectionSet); err != nil {
		return err
	}
	if name, ok := literalKey(n); ok {
		if err := checkField(n, name); err != nil {
			return err
		}
	}
	key := n.children[1]
	what := operand{
		owner: "index",
		role:  "key",
	}
	switch receiverType := effectiveReceiverType(n); {
	case receiverType.Is(KindObject):
		return requireType(key, KindString, what)

	case receiverType.Is(KindArray):
		return requireType(key, numericSet, what)

	default:
		return nil
	}
}

// effectiveReceiverType excludes missing for optional access/index, since it short-circuits before
// the container check
func effectiveReceiverType(n *node) Kind {
	receiverType := n.children[0].inferred
	if n.optional {
		receiverType &^= KindMissing
	}
	return receiverType
}

// checkReceiver mirrors accessChild: missing or null receivers fail with ErrMissing, not ErrType
func checkReceiver(n *node, allowed Kind) error {
	receiverType := effectiveReceiverType(n)
	if !receiverType.Known() || receiverType == 0 {
		return nil
	}
	if receiverType&^(KindMissing|KindNull) == 0 {
		return fmt.Errorf("%w: access receiver is always missing or null", ErrMissing)
	}
	if receiverType&allowed == 0 {
		return fmt.Errorf("%w: access receiver must be %s, not %s", ErrType, allowed, receiverType)
	}
	return nil
}

// checkField mirrors accessChild: plain access to a field that a closed object lacks always fails
func checkField(n *node, name string) error {
	receiver := receiverShape(n, KindObject)
	if n.optional || receiver == nil || !receiver.Closed {
		return nil
	}
	if _, ok := receiver.Fields[name]; ok {
		return nil
	}
	return fmt.Errorf("%w: field %s is always missing", ErrMissing, name)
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
	sourceType := n.inferred &^ (KindMissing | KindNull)
	if !sourceType.Known() || sourceType == 0 {
		return nil
	}
	if !sourceType.Has(want) {
		return fmt.Errorf("%w: spread source must be %s, not %s", ErrType, want, sourceType)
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
		if err := requireType(condition, KindBool, what); err != nil {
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
		if err := requireType(value, subject, what); err != nil {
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
	return requireType(n.children[1], KindBool, what)
}
