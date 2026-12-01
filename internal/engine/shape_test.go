package engine_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/argex"
)

type shapeFields = map[string]*argex.Shape

func TestShapeOverlaps(t *testing.T) {
	str := &argex.Shape{Kind: argex.KindString}
	num := &argex.Shape{Kind: argex.KindNumber}
	unknown := &argex.Shape{Kind: argex.KindAny}
	strOrNull := &argex.Shape{Kind: argex.KindString | argex.KindNull}
	optStr := &argex.Shape{Kind: argex.KindString | argex.KindMissing}
	optNum := &argex.Shape{Kind: argex.KindNumber | argex.KindMissing}
	array := func(kind argex.Kind, elem *argex.Shape) *argex.Shape {
		return &argex.Shape{
			Kind: kind,
			Elem: elem,
		}
	}
	object := func(closed bool, fields shapeFields) *argex.Shape {
		return &argex.Shape{
			Kind:   argex.KindObject,
			Fields: fields,
			Closed: closed,
		}
	}
	strs := array(argex.KindArray, str)
	nums := array(argex.KindArray, num)
	nullStrs := array(argex.KindArray|argex.KindNull, str)
	nullNums := array(argex.KindArray|argex.KindNull, num)
	aStr := object(true, shapeFields{"a": str})
	aNum := object(true, shapeFields{"a": num})
	aOpen := object(false, shapeFields{"a": str})
	abNum := object(true, shapeFields{"a": str, "b": num})
	abOpt := object(true, shapeFields{"a": str, "b": optNum})
	aOptStr := object(true, shapeFields{"a": optStr})
	aOptNum := object(true, shapeFields{"a": optNum})
	bUnknown := object(true, shapeFields{"b": nil})
	empty := object(true, nil)

	cases := map[string]struct {
		left  *argex.Shape
		right *argex.Shape
		want  bool
	}{
		"same scalar":             {left: str, right: str, want: true},
		"other scalar":            {left: str, right: num, want: false},
		"shared scalar":           {left: strOrNull, right: str, want: true},
		"unknown side":            {left: unknown, right: num, want: true},
		"zero kind":               {left: &argex.Shape{}, right: num, want: true},
		"nil shape":               {left: nil, right: num, want: true},
		"elements fit":            {left: strs, right: strs, want: true},
		"elements clash":          {left: strs, right: nums, want: false},
		"unknown elements":        {left: array(argex.KindArray, nil), right: nums, want: true},
		"scalar beside clash":     {left: nullStrs, right: nullNums, want: true},
		"shared field fits":       {left: aStr, right: aStr, want: true},
		"shared field clashes":    {left: aStr, right: aNum, want: false},
		"extra field into open":   {left: abNum, right: aOpen, want: true},
		"extra field into closed": {left: abNum, right: aStr, want: false},
		"optional extra field":    {left: abOpt, right: aStr, want: true},
		"unknown extra field":     {left: bUnknown, right: empty, want: true},
		"optional shared fields":  {left: aOptStr, right: aOptNum, want: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.left.Overlaps(tc.right))
			assert.Equal(t, tc.want, tc.right.Overlaps(tc.left))
		})
	}
}

func TestShapeOverlapsRecursive(t *testing.T) {
	tree := func(leaf argex.Kind) *argex.Shape {
		node := &argex.Shape{
			Kind:   argex.KindObject,
			Closed: true,
		}
		node.Fields = shapeFields{
			"value":    {Kind: leaf},
			"children": {Kind: argex.KindArray, Elem: node},
		}
		return node
	}
	numbers := tree(argex.KindNumber)
	assert.True(t, numbers.Overlaps(numbers))
	assert.True(t, numbers.Overlaps(tree(argex.KindNumber)))
	assert.False(t, numbers.Overlaps(tree(argex.KindString)))
}

func TestDeclaredNilField(t *testing.T) {
	order := &argex.Shape{
		Kind:   argex.KindObject,
		Fields: shapeFields{"total": nil},
		Closed: true,
	}
	env, err := argex.DefaultEnv().Declare("order", order)
	if !assert.NoError(t, err) {
		return
	}
	program, err := compileWith(t, env, `order.total`)
	if assert.NoError(t, err) {
		assert.Equal(t, "any", program.StaticType().String())
	}
	program, err = compileWith(t, env, `order?.total`)
	if assert.NoError(t, err) {
		assert.Equal(t, "missing|any", program.StaticType().String())
	}
}
