---
title: "Type Checking"
weight: 75
---

# Type Checking

`program.Output().Kind` reports the possible result types, as a `Kind`, without running the expression. Bindings keep their values' types. Unknown types, including input properties, use `KindAny`.

```go
expression, _ := argex.Parse(`case { str == "hello": true, -1 }`)
env := argex.DefaultEnv()
program, err := env.Compile(expression)
result := program.Output().Kind // bool|number

expression, _ = argex.Parse(`str == "hello"`)
program, err = env.Compile(expression)
program.Output().Kind.Is(argex.KindBool) // true
```

A `Kind` combines `KindBool`, `KindNumber`, `KindString`, `KindArray`, `KindObject`, `KindNull`, `KindMissing`, `KindFunction`, and `KindAny` with `|`.

| Method | Result |
| --- | --- |
| `Has(kind)` | Whether the kind includes any of the given types |
| `Is(kind)` | Whether the kind is exactly the given types |
| `Known()` | Whether the kind excludes `KindAny` |
| `String()` | A label such as `"bool|number"` |

## Shapes

A `Shape` is a `Kind` plus the known fields of an object and the element shape of an array. A field that may be absent includes `KindMissing`, a `Closed` object holds only its known fields, and a zero `Kind` reads as `KindAny`.

`program.Input()` reports the input shape the expression needs, inferred from how it reads `this` and bare names. Bare names are fields of an object input. Field access and indexing add fields and elements, single-name `let` bindings and the element binding of a single collection stage carry the value they bind, and each operator or function records the kinds it accepts. Plain access needs its member present, and `?.` lets it be absent. Destructured names and the bindings of chained stages leave their input open.

```go
expression, _ := argex.Parse(`order.items | any i: i.sku == "a" && order.total > 1`)
program, _ := argex.DefaultEnv().Compile(expression)
input := program.Input()
input.Fields["order"].Fields["total"].Kind // number
```

`program.Output()` reports the result shape. An object literal result lists its fields, and a `map` result carries its element shape.

```go
expression, _ := argex.Parse(`{total: 1 + 2, doubled: [1, 2] | map x: x * 2}`)
program, _ := argex.DefaultEnv().Compile(expression)
output := program.Output()
output.Fields["total"].Kind        // number
output.Fields["doubled"].Elem.Kind // number
```

`shape.Satisfies(other)` reports whether a value can fit both shapes. A caller checks a program's input shape against the shape of the input it will pass, or a result shape against the shape it expects. Arrays need element shapes that satisfy each other. Objects need shared fields that satisfy each other, and each side's other fields must fit the other side: an open object takes any field, and a closed one takes a field that may be absent. Recursive shapes compare safely.

```go
order := &argex.Shape{
	Kind:   argex.KindObject,
	Fields: map[string]*argex.Shape{"total": {Kind: argex.KindNumber}},
	Closed: true,
}
given := &argex.Shape{
	Kind:   argex.KindObject,
	Fields: map[string]*argex.Shape{"order": order},
}
expression, _ := argex.Parse(`order.total + "x"`)
program, _ := argex.DefaultEnv().Compile(expression)
program.Input().Satisfies(given) // false, because total needs a string
```

## Type Errors

`Compile` rejects known type errors such as `length(-1)` and `true + 1`, even in unused branches. Input-dependent types are checked during evaluation.

Direct global calls also check function names and fixed argument counts during compilation. Calls through other expressions check counts during evaluation. Spreads defer count checks and parameter checks for arguments after the first spread, but invalid expressions such as `true + 1` still fail compilation.

```go
expression, _ := argex.Parse(`false || "hello"`)
_, err := argex.DefaultEnv().Compile(expression)
// ErrType: || right operand must be bool, not string
```
