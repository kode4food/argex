---
title: "Type Checking"
weight: 75
---

# Type Checking

`program.StaticType()` reports the possible result types, as a `Kind`, without running the expression. Bindings keep their values' types. Unknown types, including undeclared input properties, use `KindAny`.

```go
expression, _ := argex.Parse(`case { str == "hello": true, -1 }`)
env := argex.DefaultEnv()
program, err := env.Compile(expression)
result := program.StaticType() // bool|number

expression, _ = argex.Parse(`str == "hello"`)
program, err = env.Compile(expression)
program.StaticType().Is(argex.KindBool) // true
```

A `Kind` combines `KindBool`, `KindNumber`, `KindString`, `KindArray`, `KindObject`, `KindNull`, `KindMissing`, `KindFunction`, and `KindAny` with `|`.

| Method | Result |
| --- | --- |
| `Has(kind)` | Whether the kind includes any of the given types |
| `Is(kind)` | Whether the kind is exactly the given types |
| `Known()` | Whether the kind excludes `KindAny` |
| `String()` | A label such as `"bool|number"` |

## Input Shapes

A `Shape` is a `Kind` plus the known fields of an object and the element shape of an array. `env.Declare(name, shape)` gives an input property a shape before compiling. Field access, indexing, `let` bindings, and collection bindings then follow the declared shapes, so the usual checks apply to the values they reach.

```go
item := &argex.Shape{
	Kind:   argex.KindObject,
	Fields: map[string]*argex.Shape{"sku": {Kind: argex.KindString}},
	Closed: true,
}
order := &argex.Shape{
	Kind: argex.KindObject,
	Fields: map[string]*argex.Shape{
		"total": {Kind: argex.KindNumber},
		"items": {Kind: argex.KindArray, Elem: item},
	},
	Closed: true,
}
env, _ := argex.DefaultEnv().Declare("order", order)

expression, _ := argex.Parse(`order.total + "x"`)
_, err := env.Compile(expression)
// ErrType: + right operand must be number, not string

expression, _ = argex.Parse(`order.items | map i: i.qty`)
_, err = env.Compile(expression)
// ErrMissing: field qty is always missing
```

- A `Closed` object holds only its known fields, so plain access to any other field fails to compile. `?.` reads it as missing.
- A property that may be absent includes `KindMissing`. Plain access yields the other kinds, and `?.` keeps `KindMissing`.
- Computed object keys read `KindAny`. Any numeric index reads the array's element shape.
- A zero `Kind` reads as `KindAny`.

`program.Shape()` reports the result shape. An object literal result lists its fields, and a `map` result carries its element shape, so a caller can check each field it receives.

```go
expression, _ := argex.Parse(`{total: order.total, skus: order.items | map i: i.sku}`)
program, _ := env.Compile(expression)
shape := program.Shape()
shape.Fields["total"].Kind     // number
shape.Fields["skus"].Elem.Kind // string
```

`shape.Overlaps(other)` reports whether a value can fit both shapes, which lets a caller compare a result shape with the shape it expects. Arrays overlap when their element shapes overlap. Objects overlap when their shared fields overlap and each side's other fields fit: an open object takes any field, and a closed one takes a field that may be absent. Recursive shapes compare safely.

## Type Errors

`Compile` rejects known type errors such as `length(-1)` and `true + 1`, even in unused branches. Input-dependent types are checked during evaluation.

Direct global calls also check function names and fixed argument counts during compilation. Calls through other expressions check counts during evaluation. Spreads defer count checks and parameter checks for arguments after the first spread, but invalid expressions such as `true + 1` still fail compilation.

```go
expression, _ := argex.Parse(`false || "hello"`)
_, err := argex.DefaultEnv().Compile(expression)
// ErrType: || right operand must be bool, not string
```
