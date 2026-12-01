// Package argex evaluates Argyll Expressions over JSON values
package argex

import "github.com/kode4food/argex/internal/engine"

type (
	// Program is a compiled expression, safe for concurrent evaluation
	Program = engine.Program

	// Expression is an immutable parsed expression
	Expression = engine.Expression

	// Env holds immutable global bindings for compiling expressions
	Env = engine.Env

	// Function is a callable value in Argyll Expressions
	Function = engine.Function

	// Missing distinguishes absent data from an explicit JSON null
	Missing = engine.Missing

	// Kind is the union of every runtime type an expression might evaluate to
	Kind = engine.Kind

	// Shape is a Kind with the known fields of its objects and the element shape of its arrays
	Shape = engine.Shape
)

const (
	KindBool     = engine.KindBool
	KindNumber   = engine.KindNumber
	KindString   = engine.KindString
	KindArray    = engine.KindArray
	KindObject   = engine.KindObject
	KindNull     = engine.KindNull
	KindMissing  = engine.KindMissing
	KindFunction = engine.KindFunction
	KindAny      = engine.KindAny
)

var (
	ErrSyntax     error = engine.ErrSyntax
	ErrType       error = engine.ErrType
	ErrMissing    error = engine.ErrMissing
	ErrArithmetic error = engine.ErrArithmetic
	ErrFunction   error = engine.ErrFunction
	ErrLimit      error = engine.ErrLimit
)

// NewEnv returns an empty environment
func NewEnv() *Env {
	return engine.NewEnv()
}

// DefaultEnv returns the shared environment containing the builtin functions
func DefaultEnv() *Env {
	return engine.DefaultEnv()
}

// Parse parses a complete expression. Whitespace never determines grouping
func Parse(source string) (*Expression, error) {
	return engine.Parse(source)
}

// Eval evaluates source against the builtins with this as its JSON input
func Eval(source string, this any) (any, error) {
	expr, err := Parse(source)
	if err != nil {
		return nil, err
	}
	program, err := DefaultEnv().Compile(expr)
	if err != nil {
		return nil, err
	}
	return program.Eval(this)
}

// IsMissing reports whether a value represents absent data
func IsMissing(value any) bool {
	return engine.IsMissing(value)
}

// Add returns left + right as Argyll Expressions computes it, or false for a non-finite operand
func Add(left, right float64) (float64, bool) {
	return engine.Add(left, right)
}

// Sub returns left - right as Argyll Expressions computes it, or false for a non-finite operand
func Sub(left, right float64) (float64, bool) {
	return engine.Sub(left, right)
}

// Mul returns left * right as Argyll Expressions computes it, or false for a non-finite operand
func Mul(left, right float64) (float64, bool) {
	return engine.Mul(left, right)
}

// Div returns left / right as Argyll Expressions computes it, or false for a non-finite operand or
// a zero divisor
func Div(left, right float64) (float64, bool) {
	return engine.Div(left, right)
}

// Mod returns left % right as Argyll Expressions computes it, or false for a non-finite operand or
// a zero divisor
func Mod(left, right float64) (float64, bool) {
	return engine.Mod(left, right)
}
