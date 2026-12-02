package engine

import (
	"fmt"
	"math"
	"slices"

	"github.com/kode4food/argex/internal/isa"
)

type (
	// Program is a compiled expression, safe for concurrent evaluation
	Program struct {
		code       isa.Instructions
		constants  []any
		iterations []iterationSpec
		stackSize  int
		localCount int
		input      Shape
		output     Shape
	}

	iterationSpec struct {
		valueSlot int
		keySlot   int
		top       int
		keyed     bool
	}

	callSpec struct {
		call  func(...any) (any, error)
		arity int
	}

	// iterator is a comprehension in progress, held as one operand-stack
	// value: Fetch advances it, Append grows result, Result extracts it
	iterator struct {
		keys   []any
		values []any
		result []any
	}
)

const inlineValues = 32

// Type errors the VM raises name only the type it needed
const (
	expectNumber         = "expected number"
	expectNumberOrString = "expected number or string"
	expectString         = "expected string"
	expectBoolean        = "expected Boolean"
	expectArray          = "expected array"
	expectObject         = "expected object"
	expectInteger        = "expected integer"
	expectCollection     = "expected array or object"
	expectFunction       = "expected function"
)

// Input returns the shape of input the program needs, inferred from how it reads this and bare
// names. Bare names are fields of an object input. An input that satisfies the shape lets the
// program succeed for some value
func (p *Program) Input() *Shape {
	return &p.input
}

// Output returns the shape of the program's result, inferred during compilation, with any known
// fields and elements
func (p *Program) Output() *Shape {
	return &p.output
}

// Eval runs the program with this as its input. Bare names read the properties of an object and are
// missing for any other value
func (p *Program) Eval(this any) (any, error) {
	variables, _ := this.(map[string]any)
	var values [inlineValues]any
	MEM := values[:]
	var arguments []any
	if size := p.stackSize + p.localCount; size > len(MEM) {
		MEM = make([]any, size)
	}
	CODE := p.code
	LP := p.stackSize
	MEM[LP+rootSlot] = this
	SP := 0
	for PC := 0; PC < len(CODE); PC++ {
		INST := CODE[PC]
		op := int(INST.Operand())
		switch INST.Opcode() {
		case isa.Const:
			MEM[SP] = p.constants[op]
			SP++

		case isa.Global:
			name := p.constants[op].(string)
			value, ok := variables[name]
			if !ok {
				value = Missing{}
			}
			MEM[SP] = value
			SP++

		case isa.Load:
			MEM[SP] = MEM[LP+op]
			SP++

		case isa.Store:
			SP--
			MEM[LP+op] = MEM[SP]

		case isa.Zero:
			MEM[LP+op] = float64(0)

		case isa.Inc:
			MEM[LP+op] = MEM[LP+op].(float64) + 1

		case isa.Access:
			key := p.constants[op]
			value := MEM[SP-1]
			if value == nil || IsMissing(value) {
				return nil, fmt.Errorf("%w: access %v", ErrMissing, key)
			}
			child, ok, err := accessChild(accessChildArgs{
				container: value,
				key:       key,
			})
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, fmt.Errorf("%w: key %v", ErrMissing, key)
			}
			MEM[SP-1] = child

		case isa.OptionalAccess:
			key := p.constants[op]
			value := MEM[SP-1]
			if IsMissing(value) {
				continue
			}
			if value == nil {
				return nil, fmt.Errorf("%w: access %v", ErrMissing, key)
			}
			child, ok, err := accessChild(accessChildArgs{
				container: value,
				key:       key,
			})
			if err != nil {
				return nil, err
			}
			if !ok {
				MEM[SP-1] = Missing{}
				continue
			}
			MEM[SP-1] = child

		case isa.Index:
			SP--
			key := MEM[SP]
			value := MEM[SP-1]
			if value == nil || IsMissing(value) {
				return nil, fmt.Errorf("%w: access %v", ErrMissing, key)
			}
			child, ok, err := accessChild(accessChildArgs{
				container: value,
				key:       key,
			})
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, fmt.Errorf("%w: key %v", ErrMissing, key)
			}
			MEM[SP-1] = child

		case isa.OptionalIndex:
			SP--
			key := MEM[SP]
			value := MEM[SP-1]
			if IsMissing(value) {
				continue
			}
			if value == nil {
				return nil, fmt.Errorf("%w: access %v", ErrMissing, key)
			}
			child, ok, err := accessChild(accessChildArgs{
				container: value,
				key:       key,
			})
			if err != nil {
				return nil, err
			}
			if !ok {
				MEM[SP-1] = Missing{}
				continue
			}
			MEM[SP-1] = child

		case isa.Optional:
			if IsMissing(MEM[SP-1]) {
				PC = op - 1
			}

		case isa.AssertType:
			actual := literalKind(MEM[SP-1])
			if actual&Kind(op) != 0 {
				continue
			}
			if actual.Is(KindMissing) || actual.Is(KindNull) {
				return nil, fmt.Errorf("%w: value is missing or null", ErrMissing)
			}
			return nil, fmt.Errorf("%w: expected %s, got %s", ErrType, Kind(op), actual)

		case isa.Not:
			value, ok := MEM[SP-1].(bool)
			if !ok {
				return nil, operandError(expectBoolean)
			}
			MEM[SP-1] = !value

		case isa.Pos:
			value := number(MEM[SP-1])
			if value-value != 0 {
				return nil, operandError(expectNumber)
			}
			MEM[SP-1] = value

		case isa.Neg:
			value := number(MEM[SP-1])
			if value-value != 0 {
				return nil, operandError(expectNumber)
			}
			MEM[SP-1] = -value

		case isa.Add:
			if left, ok := MEM[SP-2].(string); ok {
				right, ok := MEM[SP-1].(string)
				if !ok {
					return nil, operandError(expectString)
				}
				SP--
				MEM[SP-1] = left + right
				continue
			}
			left := number(MEM[SP-2])
			right := number(MEM[SP-1])
			value, ok := Add(left, right)
			if !ok {
				return nil, arithmeticError(arithmeticErrorArgs{
					left:       left,
					right:      right,
					leftExpect: expectNumberOrString,
					operator:   "+",
				})
			}
			if math.IsInf(value, 0) {
				return nil, fmt.Errorf("%w: +", ErrArithmetic)
			}
			SP--
			MEM[SP-1] = value

		case isa.Sub:
			left := number(MEM[SP-2])
			right := number(MEM[SP-1])
			value, ok := Sub(left, right)
			if !ok {
				return nil, arithmeticError(arithmeticErrorArgs{
					left:       left,
					right:      right,
					leftExpect: expectNumber,
					operator:   "-",
				})
			}
			if math.IsInf(value, 0) {
				return nil, fmt.Errorf("%w: -", ErrArithmetic)
			}
			SP--
			MEM[SP-1] = value

		case isa.Mul:
			left := number(MEM[SP-2])
			right := number(MEM[SP-1])
			value, ok := Mul(left, right)
			if !ok {
				return nil, arithmeticError(arithmeticErrorArgs{
					left:       left,
					right:      right,
					leftExpect: expectNumber,
					operator:   "*",
				})
			}
			if math.IsInf(value, 0) {
				return nil, fmt.Errorf("%w: *", ErrArithmetic)
			}
			SP--
			MEM[SP-1] = value

		case isa.Div:
			left := number(MEM[SP-2])
			right := number(MEM[SP-1])
			value, ok := Div(left, right)
			if !ok {
				return nil, arithmeticError(arithmeticErrorArgs{
					left:       left,
					right:      right,
					leftExpect: expectNumber,
					operator:   "/",
				})
			}
			if math.IsInf(value, 0) {
				return nil, fmt.Errorf("%w: /", ErrArithmetic)
			}
			SP--
			MEM[SP-1] = value

		case isa.Mod:
			left := number(MEM[SP-2])
			right := number(MEM[SP-1])
			value, ok := Mod(left, right)
			if !ok {
				return nil, arithmeticError(arithmeticErrorArgs{
					left:       left,
					right:      right,
					leftExpect: expectNumber,
					operator:   "%",
				})
			}
			SP--
			MEM[SP-1] = value

		case isa.Eq:
			left := MEM[SP-2]
			right := MEM[SP-1]
			SP--
			MEM[SP-1] = structuralEqual(left, right)

		case isa.Neq:
			left := MEM[SP-2]
			right := MEM[SP-1]
			SP--
			MEM[SP-1] = !structuralEqual(left, right)

		case isa.In:
			left := MEM[SP-2]
			candidates, ok := MEM[SP-1].([]any)
			if !ok {
				return nil, operandError(expectArray)
			}
			matched := false
			for _, candidate := range candidates {
				if structuralEqual(left, candidate) {
					matched = true
					break
				}
			}
			SP--
			MEM[SP-1] = matched

		case isa.Lt:
			if left, ok := MEM[SP-2].(string); ok {
				right, ok := MEM[SP-1].(string)
				if !ok {
					return nil, operandError(expectString)
				}
				SP--
				MEM[SP-1] = left < right
				continue
			}
			left := number(MEM[SP-2])
			if left-left != 0 {
				return nil, operandError(expectNumberOrString)
			}
			right := number(MEM[SP-1])
			if right-right != 0 {
				return nil, operandError(expectNumber)
			}
			SP--
			MEM[SP-1] = left < right

		case isa.Lte:
			if left, ok := MEM[SP-2].(string); ok {
				right, ok := MEM[SP-1].(string)
				if !ok {
					return nil, operandError(expectString)
				}
				SP--
				MEM[SP-1] = left <= right
				continue
			}
			left := number(MEM[SP-2])
			if left-left != 0 {
				return nil, operandError(expectNumberOrString)
			}
			right := number(MEM[SP-1])
			if right-right != 0 {
				return nil, operandError(expectNumber)
			}
			SP--
			MEM[SP-1] = left <= right

		case isa.Gt:
			if left, ok := MEM[SP-2].(string); ok {
				right, ok := MEM[SP-1].(string)
				if !ok {
					return nil, operandError(expectString)
				}
				SP--
				MEM[SP-1] = left > right
				continue
			}
			left := number(MEM[SP-2])
			if left-left != 0 {
				return nil, operandError(expectNumberOrString)
			}
			right := number(MEM[SP-1])
			if right-right != 0 {
				return nil, operandError(expectNumber)
			}
			SP--
			MEM[SP-1] = left > right

		case isa.Gte:
			if left, ok := MEM[SP-2].(string); ok {
				right, ok := MEM[SP-1].(string)
				if !ok {
					return nil, operandError(expectString)
				}
				SP--
				MEM[SP-1] = left >= right
				continue
			}
			left := number(MEM[SP-2])
			if left-left != 0 {
				return nil, operandError(expectNumberOrString)
			}
			right := number(MEM[SP-1])
			if right-right != 0 {
				return nil, operandError(expectNumber)
			}
			SP--
			MEM[SP-1] = left >= right

		case isa.And:
			value, ok := MEM[SP-1].(bool)
			if !ok {
				return nil, operandError(expectBoolean)
			}
			if !value {
				PC = op - 1
			} else {
				SP--
			}

		case isa.Or:
			value, ok := MEM[SP-1].(bool)
			if !ok {
				return nil, operandError(expectBoolean)
			}
			if value {
				PC = op - 1
			} else {
				SP--
			}

		case isa.Coalesce:
			if !IsMissing(MEM[SP-1]) {
				PC = op - 1
			} else {
				SP--
			}

		case isa.Boolean:
			if _, ok := MEM[SP-1].(bool); !ok {
				return nil, operandError(expectBoolean)
			}

		case isa.CondJump:
			SP--
			value, ok := MEM[SP].(bool)
			if !ok {
				return nil, operandError(expectBoolean)
			}
			if !value {
				PC = op - 1
			}

		case isa.Jump:
			PC = op - 1

		case isa.JumpIf:
			SP--
			value, ok := MEM[SP].(bool)
			if !ok {
				return nil, operandError(expectBoolean)
			}
			if value {
				PC = op - 1
			}

		case isa.JumpIfLt:
			SP -= 2
			if left, ok := MEM[SP].(string); ok {
				right, ok := MEM[SP+1].(string)
				if !ok {
					return nil, operandError(expectString)
				}
				if left < right {
					PC = op - 1
				}
				continue
			}
			left := number(MEM[SP])
			if left-left != 0 {
				return nil, operandError(expectNumberOrString)
			}
			right := number(MEM[SP+1])
			if right-right != 0 {
				return nil, operandError(expectNumber)
			}
			if left < right {
				PC = op - 1
			}

		case isa.JumpIfLte:
			SP -= 2
			if left, ok := MEM[SP].(string); ok {
				right, ok := MEM[SP+1].(string)
				if !ok {
					return nil, operandError(expectString)
				}
				if left <= right {
					PC = op - 1
				}
				continue
			}
			left := number(MEM[SP])
			if left-left != 0 {
				return nil, operandError(expectNumberOrString)
			}
			right := number(MEM[SP+1])
			if right-right != 0 {
				return nil, operandError(expectNumber)
			}
			if left <= right {
				PC = op - 1
			}

		case isa.JumpIfGt:
			SP -= 2
			if left, ok := MEM[SP].(string); ok {
				right, ok := MEM[SP+1].(string)
				if !ok {
					return nil, operandError(expectString)
				}
				if left > right {
					PC = op - 1
				}
				continue
			}
			left := number(MEM[SP])
			if left-left != 0 {
				return nil, operandError(expectNumberOrString)
			}
			right := number(MEM[SP+1])
			if right-right != 0 {
				return nil, operandError(expectNumber)
			}
			if left > right {
				PC = op - 1
			}

		case isa.JumpIfGte:
			SP -= 2
			if left, ok := MEM[SP].(string); ok {
				right, ok := MEM[SP+1].(string)
				if !ok {
					return nil, operandError(expectString)
				}
				if left >= right {
					PC = op - 1
				}
				continue
			}
			left := number(MEM[SP])
			if left-left != 0 {
				return nil, operandError(expectNumberOrString)
			}
			right := number(MEM[SP+1])
			if right-right != 0 {
				return nil, operandError(expectNumber)
			}
			if left >= right {
				PC = op - 1
			}

		case isa.Array:
			RES := SP - op
			result := append([]any{}, MEM[RES:SP]...)
			MEM[RES] = result
			SP = RES + 1

		case isa.Object:
			keys := p.constants[op].([]string)
			RES := SP - len(keys)
			result := make(map[string]any, len(keys))
			for i, key := range keys {
				if value := MEM[RES+i]; !IsMissing(value) {
					result[key] = value
				}
			}
			MEM[RES] = result
			SP = RES + 1

		case isa.Push:
			SP--
			value := MEM[SP]
			MEM[SP-1] = append(MEM[SP-1].([]any), value)

		case isa.Put:
			SP -= 2
			key, ok := MEM[SP].(string)
			if !ok {
				return nil, operandError(expectString)
			}
			if value := MEM[SP+1]; !IsMissing(value) {
				MEM[SP-1].(map[string]any)[key] = value
			}

		case isa.Concat:
			SP--
			if MEM[SP] == nil || IsMissing(MEM[SP]) {
				continue
			}
			source, ok := MEM[SP].([]any)
			if !ok {
				return nil, operandError(expectArray)
			}
			MEM[SP-1] = append(MEM[SP-1].([]any), source...)

		case isa.Merge:
			SP--
			if MEM[SP] == nil || IsMissing(MEM[SP]) {
				continue
			}
			source, ok := MEM[SP].(map[string]any)
			if !ok {
				return nil, operandError(expectObject)
			}
			target := MEM[SP-1].(map[string]any)
			for key, value := range source {
				if !IsMissing(value) {
					target[key] = value
				}
			}

		case isa.Call:
			spec := p.constants[op].(callSpec)
			RES := SP - spec.arity
			if cap(arguments) < spec.arity {
				arguments = make([]any, spec.arity)
			}
			args := arguments[:spec.arity]
			for i := range args {
				value := MEM[RES+i]
				args[i] = value
			}
			result, err := spec.call(args...)
			if err != nil {
				return nil, err
			}
			MEM[RES] = result
			SP = RES + 1

		case isa.CallDynamic:
			RES := SP - op - 1
			fn, ok := MEM[RES].(*Function)
			if !ok {
				return nil, operandError(expectFunction)
			}
			if !fn.valid() {
				return nil, ErrFunction
			}
			if !fn.accepts(op) {
				return nil, ErrFunction
			}
			if cap(arguments) < op {
				arguments = make([]any, op)
			}
			args := arguments[:op]
			copy(args, MEM[RES+1:SP])
			result, err := fn.Call(args...)
			if err != nil {
				return nil, err
			}
			MEM[RES] = result
			SP = RES + 1

		case isa.CallWith:
			SP--
			fn, ok := MEM[SP-1].(*Function)
			if !ok {
				return nil, operandError(expectFunction)
			}
			if !fn.valid() {
				return nil, ErrFunction
			}
			args := MEM[SP].([]any)
			if !fn.accepts(len(args)) {
				return nil, ErrFunction
			}
			result, err := fn.Call(args...)
			if err != nil {
				return nil, err
			}
			MEM[SP-1] = result

		case isa.Iterate:
			spec := p.iterations[op]
			keys, values, err := collectionEntries(MEM[SP-1], spec.keyed)
			if err != nil {
				return nil, err
			}
			MEM[SP-1] = &iterator{
				keys:   keys,
				values: values,
			}

		case isa.Fetch:
			it := MEM[SP-1].(*iterator)
			if len(it.values) == 0 {
				continue
			}
			spec := &p.iterations[op]
			MEM[LP+spec.valueSlot] = it.values[0]
			it.values = it.values[1:]
			if spec.keyed {
				MEM[LP+spec.keySlot] = it.keys[0]
				it.keys = it.keys[1:]
			}
			PC = spec.top - 1

		case isa.Append:
			SP--
			value := MEM[SP]
			it := MEM[SP-1].(*iterator)
			if it.result == nil {
				it.result = make([]any, 0, len(it.values)+1)
			}
			it.result = append(it.result, value)

		case isa.Result:
			it := MEM[SP-1].(*iterator)
			if it.result == nil {
				it.result = []any{}
			}
			MEM[SP-1] = it.result

		case isa.Pop:
			SP--
		}
	}
	return MEM[0], nil
}

type accessChildArgs struct {
	container any
	key       any
}

func accessChild(args accessChildArgs) (any, bool, error) {
	key := args.key
	switch c := args.container.(type) {
	case map[string]any:
		name, ok := key.(string)
		if !ok {
			return nil, false, operandError(expectString)
		}
		child, ok := c[name]
		return child, ok, nil

	case []any:
		index := number(key)
		if index-index != 0 || math.Trunc(index) != index {
			return nil, false, operandError(expectInteger)
		}
		if index >= 0 && index < float64(len(c)) {
			return c[int(index)], true, nil
		}
		return nil, false, nil

	default:
		return nil, false, operandError(expectCollection)
	}
}

// collectionEntries materializes a comprehension receiver into parallel key/value slices. keys is
// nil when the binding form doesn't need it
func collectionEntries(receiver any, keyed bool) ([]any, []any, error) {
	switch c := receiver.(type) {
	case []any:
		var keys []any
		if keyed {
			keys = make([]any, len(c))
			for i := range c {
				keys[i] = float64(i)
			}
		}
		return keys, c, nil

	case map[string]any:
		names := make([]string, 0, len(c))
		for name := range c {
			names = append(names, name)
		}
		slices.Sort(names)
		values := make([]any, len(names))
		for i, name := range names {
			values[i] = c[name]
		}
		if !keyed {
			return nil, values, nil
		}
		keys := make([]any, len(names))
		for i, name := range names {
			keys[i] = name
		}
		return keys, values, nil

	default:
		return nil, nil, operandError(expectCollection)
	}
}

type arithmeticErrorArgs struct {
	left       float64
	right      float64
	leftExpect string
	operator   string
}

// arithmeticError explains why checked arithmetic refused its operands
func arithmeticError(args arithmeticErrorArgs) error {
	if args.left-args.left != 0 {
		return operandError(args.leftExpect)
	}
	if args.right-args.right != 0 {
		return operandError(expectNumber)
	}
	return fmt.Errorf("%w: %s", ErrArithmetic, args.operator)
}
