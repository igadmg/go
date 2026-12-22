package gobex

import (
	"reflect"
)

// This file decodes a value without a Go type to decode into (DecodeJson,
// and a map destination of an interface field). Structs become
// map[string]any, slices and arrays []any, maps map[any]any (map[string]any
// when the keys are strings), byte slices []byte, errors their text; an
// interface value is
// skipped and becomes nil, since its concrete type is not known here.
//
// Every value is read in full, so a value this decoder does not convert is
// still consumed and the fields after it stay in step with the stream.

func decAnyValue(state *decoderState, kind reflect.Kind) any {
	// Index by Go types.
	switch kind {
	case reflect.Bool:
		return must(decBoolValue(state))
	case reflect.Int8:
		return must(decInt8Value(state))
	case reflect.Int16:
		return must(decInt16Value(state))
	case reflect.Int32:
		return must(decInt32Value(state))
	case reflect.Int64:
		return must(decInt64Value(state))
	case reflect.Uint8:
		return must(decUint8Value(state))
	case reflect.Uint16:
		return must(decUint16Value(state))
	case reflect.Uint32:
		return must(decUint32Value(state))
	case reflect.Uint64:
		return must(decUint64Value(state))
	case reflect.Float32:
		return must(decFloat32Value(state))
	case reflect.Float64:
		return must(decFloat64Value(state))
	case reflect.Complex64:
		return must(decComplex64Value(state))
	case reflect.Complex128:
		return must(decComplex128Value(state))
	case reflect.String:
		return decStringValue(state)
	}
	errorf("decode: cannot decode %v without a type", kind)
	return nil
}

// decodeAny decodes a top-level value of the wire type id.
func (dec *Decoder) decodeAny(id typeId) (v any) {
	defer catchError(&dec.err)
	if wt := dec.wireType[id]; wt != nil && wt.StructT != nil {
		return dec.decodeAnyStruct(wt)
	}
	state := dec.newDecoderState(&dec.buf)
	defer dec.freeDecoderState(state)
	state.fieldnum = singletonField
	if state.decodeUint() != 0 {
		errorf("decode: corrupted data: non-zero delta for singleton")
	}
	return dec.decodeAnyOf(state, id)
}

// decodeAnyOf decodes one value of the wire type id from state.
func (dec *Decoder) decodeAnyOf(state *decoderState, id typeId) any {
	switch id {
	case tBytes:
		n, ok := state.getLength()
		if !ok {
			errorf("bad []byte length")
		}
		b := make([]byte, n)
		copy(b, state.b.Bytes())
		state.b.Drop(n)
		return b
	case tError:
		return decStringValue(state)
	case tInterface:
		dec.ignoreInterface(state)
		return nil
	}
	if id.isBuiltin() {
		if _, ok := builtinIdToType(id).(*CommonType); !ok {
			error_(errBadType)
		}
		return decAnyValue(state, dec.typeKind(id))
	}

	wt := dec.wire(id)
	dec.enter()
	defer dec.leave()
	switch {
	case wt.StructT != nil:
		return dec.decodeAnyStruct(wt)
	case wt.SliceT != nil:
		n, ok := state.getCount()
		if !ok {
			errorf("bad slice length")
		}
		return dec.decodeAnyElems(state, wt.SliceT.Elem, n)
	case wt.ArrayT != nil:
		if n := state.decodeUint(); n != uint64(wt.ArrayT.Len) {
			errorf("length mismatch in array")
		}
		return dec.decodeAnyElems(state, wt.ArrayT.Elem, wt.ArrayT.Len)
	case wt.MapT != nil:
		return dec.decodeAnyMap(state, wt.MapT)
	case wt.GobEncoderT != nil, wt.BinaryMarshalerT != nil, wt.TextMarshalerT != nil:
		// The bytes of a GobEncoder are its own; keep them.
		n, ok := state.getLength()
		if !ok {
			errorf("bad encoder data length")
		}
		b := make([]byte, n)
		copy(b, state.b.Bytes())
		state.b.Drop(n)
		return b
	}
	error_(errBadType)
	return nil
}

func (dec *Decoder) decodeAnyElems(state *decoderState, elem typeId, n int) []any {
	value := make([]any, 0, saferio_SliceCap[any](uint64(n)))
	for range n {
		// Every element takes input (see decodeMap).
		if state.b.Len() == 0 {
			errorf("decoding array or slice: length exceeds input size (%d elements)", n)
		}
		value = append(value, dec.decodeAnyOf(state, elem))
	}
	return value
}

func (dec *Decoder) decodeAnyMap(state *decoderState, mt *mapType) any {
	n, ok := state.getCount()
	if !ok {
		errorf("bad map length")
	}
	if mt.Key == tString {
		m := make(map[string]any, saferio_SliceCap[any](uint64(n)))
		for range n {
			if state.b.Len() == 0 {
				errorf("decoding map: length exceeds input size (%d elements)", n)
			}
			k := decStringValue(state)
			m[k] = dec.decodeAnyOf(state, mt.Elem)
		}
		return m
	}
	m := make(map[any]any, saferio_SliceCap[any](uint64(n)))
	for range n {
		if state.b.Len() == 0 {
			errorf("decoding map: length exceeds input size (%d elements)", n)
		}
		k := dec.decodeAnyOf(state, mt.Key)
		if k != nil && !reflect.TypeOf(k).Comparable() {
			errorf("decode: map key of type %T", k)
		}
		m[k] = dec.decodeAnyOf(state, mt.Elem)
	}
	return m
}

// decodeAnyStruct decodes a struct of the wire type wt into a map from
// field names to values.
func (dec *Decoder) decodeAnyStruct(wt *wireType) map[string]any {
	dec.enter()
	state := dec.newDecoderState(&dec.buf)
	defer dec.freeDecoderState(state)
	state.fieldnum = -1

	value := map[string]any{}
	fields := wt.StructT.Field
	for state.b.Len() > 0 {
		delta := int(state.decodeUint())
		if delta < 0 {
			errorf("decode: corrupted data: negative delta")
		}
		if delta == 0 { // struct terminator is zero delta fieldnum
			break
		}
		if state.fieldnum >= len(fields)-delta { // subtract to compare without overflow
			error_(errRange)
		}
		fieldnum := state.fieldnum + delta
		field := &fields[fieldnum]
		value[field.Name] = dec.decodeAnyOf(state, field.Id)
		state.fieldnum = fieldnum
	}
	dec.leave()
	return value
}
