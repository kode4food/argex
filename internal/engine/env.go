package engine

import (
	"fmt"
	"maps"
)

// Env holds immutable global bindings and input shapes for compiling expressions. Locals shadow
// globals, and globals shadow input properties
type Env struct {
	entries map[string]any
	this    *Shape
}

// NewEnv returns an empty environment
func NewEnv() *Env {
	return &Env{}
}

// Bind returns an environment binding name to value, leaving e unchanged. Values are shared with
// compiled programs and must not be mutated while in use
func (e *Env) Bind(name string, value any) (*Env, error) {
	if e == nil {
		return nil, fmt.Errorf("%w: no environment", ErrFunction)
	}
	if fn, ok := value.(*Function); ok && !fn.valid() {
		return nil, fmt.Errorf("%w: %s", ErrFunction, name)
	}
	entries := maps.Clone(e.entries)
	if entries == nil {
		entries = map[string]any{}
	}
	entries[name] = value
	return &Env{
		entries: entries,
		this:    e.this,
	}, nil
}

// Declare returns an environment giving the input property name a shape, leaving e unchanged. Any
// declaration types this as an object. An absent property reads as missing, so the shape of an
// optional property includes KindMissing. Shapes are shared with compiled programs
func (e *Env) Declare(name string, shape *Shape) (*Env, error) {
	if e == nil {
		return nil, fmt.Errorf("%w: no environment", ErrFunction)
	}
	if shape == nil {
		return nil, fmt.Errorf("%w: %s needs a shape", ErrType, name)
	}
	var fields map[string]*Shape
	if e.this != nil {
		fields = maps.Clone(e.this.Fields)
	}
	if fields == nil {
		fields = map[string]*Shape{}
	}
	fields[name] = shape
	return &Env{
		entries: e.entries,
		this: &Shape{
			Kind:   KindObject,
			Fields: fields,
		},
	}, nil
}

func (e *Env) resolve(name string) (any, bool) {
	value, ok := e.entries[name]
	return value, ok
}

// input returns the declared shape of an input property, or nil when it is undeclared
func (e *Env) input(name string) *Shape {
	if e.this == nil {
		return nil
	}
	return e.this.Fields[name]
}
