package engine

import "slices"

type (
	// Shape is a Kind with the known fields of its objects and the element shape of its arrays.
	// Shapes are shared with compiled programs and must not be mutated while in use
	Shape struct {
		Kind                     // Every type the value might have. Zero is unknown
		Fields map[string]*Shape // Known object fields
		Closed bool              // The object holds only its known fields
		Elem   *Shape            // Array element shape, when known
	}

	// overlapCheck holds the shape pairs under comparison, so a recursive shape that meets itself
	// counts as overlapping
	overlapCheck struct {
		pending []shapePair
	}

	shapePair struct {
		left  *Shape
		right *Shape
	}
)

// Overlaps reports whether a value can fit both shapes. Arrays overlap when their element shapes
// overlap, and objects overlap when their shared fields overlap and each side's other fields fit
func (s *Shape) Overlaps(other *Shape) bool {
	var c overlapCheck
	return c.overlaps(s, other)
}

// kindOrAny treats a nil Shape and a zero Kind as unknown
func (s *Shape) kindOrAny() Kind {
	if s == nil || s.Kind == 0 {
		return KindAny
	}
	return s.Kind
}

func (c *overlapCheck) overlaps(left, right *Shape) bool {
	leftKind := left.kindOrAny()
	rightKind := right.kindOrAny()
	if !leftKind.Known() || !rightKind.Known() {
		return true
	}
	common := leftKind & rightKind
	if common == 0 {
		return false
	}
	if common&^collectionKind != 0 {
		return true
	}
	pair := shapePair{
		left:  left,
		right: right,
	}
	if slices.Contains(c.pending, pair) {
		return true
	}
	c.pending = append(c.pending, pair)
	res := common.Has(KindObject) && c.fieldsOverlap(left, right) ||
		common.Has(KindArray) && c.overlaps(left.Elem, right.Elem)
	c.pending = c.pending[:len(c.pending)-1]
	return res
}

func (c *overlapCheck) fieldsOverlap(left, right *Shape) bool {
	for name, field := range left.Fields {
		if other, ok := right.Fields[name]; ok && !c.overlaps(field, other) {
			return false
		}
	}
	return extraFieldsFit(left, right) && extraFieldsFit(right, left)
}

// extraFieldsFit reports whether the fields left knows and right lacks fit right. An open object
// takes any field, and a closed one takes a field that may be absent
func extraFieldsFit(left, right *Shape) bool {
	if !right.Closed {
		return true
	}
	for name, field := range left.Fields {
		if _, ok := right.Fields[name]; ok {
			continue
		}
		if kind := field.kindOrAny(); kind.Known() && !kind.Has(KindMissing) {
			return false
		}
	}
	return true
}
