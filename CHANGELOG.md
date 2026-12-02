# Changelog

Notable changes to Argyll Expressions.

## 0.1.12-0.1.13

- Inspect the input shape an expression needs with `Program.Input`
- Inspect the result's kind, fields, and element shape with `Program.Output`
- Check whether shapes satisfy each other with `Shape.Satisfies`
- `Kind` merges `TypeSet` and `TypeTag`

## 0.1.11

- `argex.Add`, `Sub`, `Mul`, `Div`, and `Mod` expose the decimal arithmetic to Go code

## 0.1.10

- Fold collections into a single value with `reduce`

## 0.1.9

- Decimal arithmetic so `0.1 + 0.2` returns `0.3`, with `sum` avoiding intermediate rounding

## 0.1.8

- Object and array destructuring in `let` and pipeline bindings
- Destructuring defaults
- Clarify missing-value handling for `?.` and `??`
- Faster compilation with fewer allocations

## 0.1.7

- Immutable environments with custom functions and global bindings
- Functions as values, argument spreads, and object shorthand
- Breaking Go API changes: compile through an environment, evaluate with `Program.Eval`, and inspect types with `Program.StaticType`
- Type checking now happens during compilation instead of parsing

## 0.1.6

- Faster pipelines that build results with `map` and `filter`, with fewer allocations
- Faster parsing with fewer allocations
- String literals containing invalid UTF-8 or unpaired surrogate escapes are rejected instead of silently altered

## 0.1.5

- Faster conditions, filters, and collection pipelines

## 0.1.4

- Name intermediate values with `let` and reuse them anywhere in an expression
- Match one value against a list of candidates with `case value { ... }`

## 0.1.3

- Type errors that can never succeed are reported when an expression is parsed
- Inspect the possible result types of an expression without evaluating it
- Type error messages name the operand and the type it needs

## 0.1.2

- `//` line comments

## 0.1.1

- Pipeline stages see earlier bindings
- Bindings are optional, and `_` discards one
- `map v:` works on objects

## 0.1

First public release.

- Query and reshape JSON with familiar JavaScript-style syntax
- Chain `map`, `filter`, `any`, and `all` into pipelines that transform collections in one expression
- Build new objects and arrays from input data, with spreads and computed keys
- Pick values conditionally with `case`
- Navigate uncertain data safely with optional access and `??` defaults
- Pure and sandboxed, so expressions from configs or users can run safely inside Go programs
- Compile once and evaluate many times, concurrently
- `aq` brings the same expressions to the command line
