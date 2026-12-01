package engine_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/argex"
)

func TestDeclaredInputKinds(t *testing.T) {
	cases := map[string]struct {
		src  string
		want string
	}{
		"declared field":         {src: `order.total`, want: "number"},
		"plain access drops":     {src: `order.note`, want: "string"},
		"optional access adds":   {src: `order?.note`, want: "string|missing"},
		"element field":          {src: `order.items[0].sku`, want: "string"},
		"dynamic array index":    {src: `order.items[i]`, want: "object"},
		"optional element field": {src: `order.items?.[0]?.sku`, want: "string|missing"},
		"literal key":            {src: `order["total"]`, want: "number"},
		"dynamic key":            {src: `order[key]`, want: "any"},
		"through this":           {src: `this.order.total`, want: "number"},
		"open object field":      {src: `order.meta.x`, want: "any"},
		"closed optional absent": {src: `order?.extra`, want: "missing"},
		"let carries shape":      {src: `let o = order: o.total`, want: "number"},
		"stage element binding":  {src: `order.items | any i: i.sku == "a"`, want: "bool"},
		"local hides declared":   {src: `let order = 1: order`, want: "number"},
		"undeclared is any":      {src: `other.x`, want: "any"},
	}
	env := declaredEnv(t)
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			program, err := compileWith(t, env, tc.src)
			if !assert.NoError(t, err) {
				return
			}
			assert.Equal(t, tc.want, program.StaticType().String())
		})
	}
}

func TestDeclaredInputErrors(t *testing.T) {
	cases := map[string]struct {
		src  string
		want error
	}{
		"absent closed field":  {src: `order.extra`, want: argex.ErrMissing},
		"absent literal key":   {src: `order["extra"]`, want: argex.ErrMissing},
		"absent element field": {src: `order.items[0].qty`, want: argex.ErrMissing},
		"absent stage field":   {src: `order.items | map i: i.qty`, want: argex.ErrMissing},
		"number plus string":   {src: `order.total + "x"`, want: argex.ErrType},
		"access into a string": {src: `order.note.x`, want: argex.ErrType},
		"negate a string":      {src: `-order.note`, want: argex.ErrType},
		"string stage body":    {src: `order.items | any i: i.sku`, want: argex.ErrType},
	}
	env := declaredEnv(t)
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := compileWith(t, env, tc.src)
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func TestProgramShape(t *testing.T) {
	env := declaredEnv(t)
	program, err := compileWith(t, env,
		`let t = order.total: {t, skus: order.items | map i: i.sku, nested: {n: order.note}}`,
	)
	if !assert.NoError(t, err) {
		return
	}
	shape := program.Shape()
	assert.Equal(t, "object", shape.String())
	assert.True(t, shape.Closed)
	assert.Equal(t, "number", shape.Fields["t"].String())
	assert.Equal(t, "array", shape.Fields["skus"].String())
	assert.Equal(t, "string", shape.Fields["skus"].Elem.String())
	assert.Equal(t, "string", shape.Fields["nested"].Fields["n"].String())

	program, err = compileWith(t, env, `order.items`)
	if !assert.NoError(t, err) {
		return
	}
	elem := program.Shape().Elem
	if !assert.NotNil(t, elem) {
		return
	}
	assert.Equal(t, "string", elem.Fields["sku"].String())

	loose, err := env.Declare("loose", &argex.Shape{})
	if !assert.NoError(t, err) {
		return
	}
	program, err = compileWith(t, loose, `loose`)
	if assert.NoError(t, err) {
		assert.Equal(t, argex.KindAny, program.Shape().Kind)
	}
}

func TestProgramShapeKindOnly(t *testing.T) {
	cases := map[string]string{
		"number literal":   `1`,
		"object spread":    `{...order}`,
		"unknown map body": `[1] | map x: x`,
	}
	env := declaredEnv(t)
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			program, err := compileWith(t, env, src)
			if !assert.NoError(t, err) {
				return
			}
			shape := program.Shape()
			assert.Equal(t, program.StaticType(), shape.Kind)
			assert.Nil(t, shape.Fields)
			assert.Nil(t, shape.Elem)
		})
	}
}

func TestEnvDeclare(t *testing.T) {
	var empty *argex.Env
	_, err := empty.Declare("order", &argex.Shape{Kind: argex.KindObject})
	assert.ErrorIs(t, err, argex.ErrFunction)

	_, err = argex.NewEnv().Declare("order", nil)
	assert.ErrorIs(t, err, argex.ErrType)

	declared := declaredEnv(t)
	_, err = compileWith(t, argex.DefaultEnv(), `order.extra`)
	assert.NoError(t, err)

	bound, err := declared.Bind("order", 1.0)
	if !assert.NoError(t, err) {
		return
	}
	program, err := compileWith(t, bound, `order`)
	if assert.NoError(t, err) {
		assert.Equal(t, "number", program.StaticType().String())
	}
	program, err = compileWith(t, bound, `this.order.total`)
	if assert.NoError(t, err) {
		assert.Equal(t, "number", program.StaticType().String())
	}

	loose, err := declared.Declare("loose", &argex.Shape{})
	if !assert.NoError(t, err) {
		return
	}
	program, err = compileWith(t, loose, `loose.x`)
	if assert.NoError(t, err) {
		assert.Equal(t, "any", program.StaticType().String())
	}
	_, err = compileWith(t, loose, `order.extra`)
	assert.ErrorIs(t, err, argex.ErrMissing)
}

func declaredEnv(t *testing.T) *argex.Env {
	t.Helper()
	item := &argex.Shape{
		Kind:   argex.KindObject,
		Fields: map[string]*argex.Shape{"sku": {Kind: argex.KindString}},
		Closed: true,
	}
	order := &argex.Shape{
		Kind: argex.KindObject,
		Fields: map[string]*argex.Shape{
			"total": {Kind: argex.KindNumber},
			"note":  {Kind: argex.KindString | argex.KindMissing},
			"items": {Kind: argex.KindArray, Elem: item},
			"meta":  {Kind: argex.KindObject},
		},
		Closed: true,
	}
	env, err := argex.DefaultEnv().Declare("order", order)
	assert.NoError(t, err)
	return env
}

func compileWith(t *testing.T, env *argex.Env, src string) (*argex.Program, error) {
	t.Helper()
	expr, err := argex.Parse(src)
	if err != nil {
		return nil, err
	}
	return env.Compile(expr)
}
