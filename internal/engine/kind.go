package engine

import "strings"

// Kind is the union of every runtime type an expression might evaluate to
type Kind uint16

// Each Kind constant is one runtime type, and KindAny marks a type known only at evaluation
const (
	KindBool Kind = 1 << iota
	KindNumber
	KindString
	KindArray
	KindObject
	KindNull
	KindMissing
	KindFunction
	KindAny
)

const (
	// absentKind holds the receiver types that fail access before any lookup
	absentKind = KindMissing | KindNull

	// collectionKind holds the types with members
	collectionKind = KindArray | KindObject

	// presentKind holds every value a present member can have
	presentKind = KindBool | KindNumber | KindString | collectionKind | KindNull | KindFunction

	lengthableKind = KindString | collectionKind
	textableKind   = KindString | KindNumber | KindBool | KindNull
)

var kindNames = []struct {
	kind Kind
	name string
}{
	{KindBool, "bool"},
	{KindNumber, "number"},
	{KindString, "string"},
	{KindArray, "array"},
	{KindObject, "object"},
	{KindNull, "null"},
	{KindMissing, "missing"},
	{KindFunction, "function"},
	{KindAny, "any"},
}

// Has reports whether the kind includes any of the types in other
func (k Kind) Has(other Kind) bool {
	return other&k != 0
}

// Is reports whether the kind is exactly other
func (k Kind) Is(other Kind) bool {
	return k == other
}

// Known reports whether every possibility in the kind is statically known
func (k Kind) Known() bool {
	return !k.Has(KindAny)
}

// String renders the kind as its member type names joined with "|"
func (k Kind) String() string {
	var names []string
	for _, entry := range kindNames {
		if k.Has(entry.kind) {
			names = append(names, entry.name)
		}
	}
	return strings.Join(names, "|")
}
