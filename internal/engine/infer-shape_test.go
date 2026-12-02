package engine_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/argex"
)

func TestProgramInput(t *testing.T) {
	cases := map[string]struct {
		src  string
		path string
		want string
	}{
		"compared field":     {src: `order.total > 1`, path: "order.total", want: "number"},
		"accessed receiver":  {src: `order.total > 1`, path: "order", want: "object"},
		"bare names":         {src: `order.total > 1`, path: "", want: "object"},
		"optional receiver":  {src: `order?.note == "x"`, path: "order", want: "object|missing"},
		"optional member":    {src: `order?.note == "x"`, path: "order.note", want: "any"},
		"present member":     {src: `order.note == "x"`, path: "order.note.", want: "present"},
		"stage receiver":     {src: `items | any i: i.ok`, path: "items", want: "array|object"},
		"stage element":      {src: `items | any i: i.ok`, path: "items[].ok", want: "bool"},
		"let binding":        {src: `let o = a: o.total + 1`, path: "a.total", want: "number"},
		"string concatenate": {src: `name + "x"`, path: "name", want: "string"},
		"negation":           {src: `-count`, path: "count", want: "number"},
		"element read":       {src: `list[0] > 1`, path: "list[]", want: "number"},
		"index receiver":     {src: `list[0] > 1`, path: "list", want: "array|object"},
		"literal key":        {src: `order["total"] > 1`, path: "order.total", want: "number"},
		"through this":       {src: `this.total > 1`, path: "total", want: "number"},
		"spread source":      {src: `{...extra}`, path: "extra", want: "object|null|missing"},
		"function argument":  {src: `length(value)`, path: "value", want: "string|array|object"},
		"conflicting uses":   {src: `case { f: x + 1, x && true }`, path: "x", want: "bool|number"},
		"local binding":      {src: `let x = 1: x + 1`, path: "x", want: "absent"},
		"global binding":     {src: `length`, path: "length", want: "absent"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			program, err := compile(t, tc.src)
			if !assert.NoError(t, err) {
				return
			}
			assert.Equal(t, tc.want, describeAt(program.Input(), tc.path))
		})
	}
}

func TestProgramInputJoined(t *testing.T) {
	program, err := compile(t, `-x > 1 || case { a: x && b, -x > 0 }`)
	if assert.NoError(t, err) {
		assert.Equal(t, "bool|number", describeAt(program.Input(), "x"))
	}
}

func TestInputSatisfies(t *testing.T) {
	cases := map[string]struct {
		src  string
		want bool
	}{
		"compared field":       {src: `order.total > 1`, want: true},
		"optional field":       {src: `order.note == "x"`, want: true},
		"element field":        {src: `order.items | any i: i.sku == "a"`, want: true},
		"open object field":    {src: `order.meta.x == 1`, want: true},
		"optional absent":      {src: `order?.extra == 1`, want: true},
		"untyped name":         {src: `other.x == 1`, want: true},
		"number plus string":   {src: `order.total + "x" == "a"`, want: false},
		"absent closed field":  {src: `order.extra == 1`, want: false},
		"absent element field": {src: `order.items | any i: i.qty == 1`, want: false},
		"access into a string": {src: `order.note.x == 1`, want: false},
		"negate a string":      {src: `-order.note`, want: false},
		"string stage body":    {src: `order.items | any i: i.sku && true`, want: false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			program, err := compile(t, tc.src)
			if !assert.NoError(t, err) {
				return
			}
			assert.Equal(t, tc.want, program.Input().Satisfies(orderInput()))
		})
	}
}

func TestProgramOutput(t *testing.T) {
	program, err := compile(t,
		`{n: 1 + 2, s: "x", items: [1] | map x: x * 2, nested: {b: true}}`,
	)
	if !assert.NoError(t, err) {
		return
	}
	shape := program.Output()
	assert.Equal(t, "object", shape.String())
	assert.True(t, shape.Closed)
	assert.Equal(t, "number", shape.Fields["n"].String())
	assert.Equal(t, "string", shape.Fields["s"].String())
	assert.Equal(t, "array", shape.Fields["items"].String())
	assert.Equal(t, "number", shape.Fields["items"].Elem.String())
	assert.Equal(t, "bool", shape.Fields["nested"].Fields["b"].String())
}

func TestProgramOutputKindOnly(t *testing.T) {
	cases := map[string]string{
		"number literal":   `1`,
		"input field":      `order.items`,
		"object spread":    `{...order}`,
		"unknown map body": `[1] | map x: x`,
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			program, err := compile(t, src)
			if !assert.NoError(t, err) {
				return
			}
			shape := program.Output()
			assert.Nil(t, shape.Fields)
			assert.Nil(t, shape.Elem)
		})
	}
}

// describeAt renders the kind at a path of field names, where "[]" steps into the elements and a
// trailing "." names a member that every concrete kind fits
func describeAt(shape *argex.Shape, path string) string {
	present := strings.HasSuffix(path, ".")
	path = strings.TrimSuffix(path, ".")
	for _, part := range splitPath(path) {
		if shape == nil {
			return "absent"
		}
		if part == "[]" {
			shape = shape.Elem
			continue
		}
		shape = shape.Fields[part]
	}
	switch {
	case shape == nil:
		return "absent"

	case present && shape.Kind == presentKind():
		return "present"

	case shape.Kind == 0:
		return "any"

	default:
		return shape.String()
	}
}

func splitPath(path string) []string {
	var res []string
	for part := range strings.SplitSeq(path, ".") {
		if part == "" {
			continue
		}
		name, elem := strings.CutSuffix(part, "[]")
		res = append(res, name)
		if elem {
			res = append(res, "[]")
		}
	}
	return res
}

func presentKind() argex.Kind {
	return argex.KindBool | argex.KindNumber | argex.KindString | argex.KindArray |
		argex.KindObject | argex.KindNull | argex.KindFunction
}

func inputShape(fields shapeFields) *argex.Shape {
	return &argex.Shape{
		Kind:   argex.KindObject,
		Fields: fields,
	}
}

func orderInput() *argex.Shape {
	item := &argex.Shape{
		Kind:   argex.KindObject,
		Fields: shapeFields{"sku": {Kind: argex.KindString}},
		Closed: true,
	}
	order := &argex.Shape{
		Kind: argex.KindObject,
		Fields: shapeFields{
			"total": {Kind: argex.KindNumber},
			"note":  {Kind: argex.KindString | argex.KindMissing},
			"items": {Kind: argex.KindArray, Elem: item},
			"meta":  {Kind: argex.KindObject},
		},
		Closed: true,
	}
	return inputShape(shapeFields{"order": order})
}

func compile(t *testing.T, src string) (*argex.Program, error) {
	t.Helper()
	expr, err := argex.Parse(src)
	if err != nil {
		return nil, err
	}
	return argex.DefaultEnv().Compile(expr)
}
