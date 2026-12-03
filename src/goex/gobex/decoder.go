// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gobex

import (
	"bufio"
	"errors"
	"io"
	"reflect"
	"sync"
)

// tooBig provides a sanity check for sizes; used in several places. Upper limit
// of is 1GB on 32-bit systems, 8GB on 64-bit, allowing room to grow a little
// without overflow.
const tooBig = (1 << 30) << (^uint(0) >> 62)

// A Decoder manages the receipt of type and data information read from the
// remote side of a connection.  It is safe for concurrent use by multiple
// goroutines.
//
// Broken or hostile input (a damaged save, data from another program) is
// an error, never a panic or a hang: counts are checked against the input
// before anything is sized by them, type ids must name a type the stream
// defined, and values nested deeper than 10000 levels are rejected, so a
// recursive type cannot exhaust the stack. The limits are not
// configurable; a GobDecoder method gets its bytes and checks them itself.
type Decoder struct {
	mutex        sync.Mutex                             // each item must be received atomically
	r            io.Reader                              // source of the data
	buf          decBuffer                              // buffer for more efficient i/o from r
	wireType     map[typeId]*wireType                   // map from remote ID to local description
	decoderCache map[reflect.Type]map[typeId]*decEngine // cache of compiled engines
	ignorerCache map[typeId]*decEngine                  // ditto for ignored objects
	freeList     *decoderState                          // list of free decoderStates; avoids reallocation
	countBuf     []byte                                 // used for decoding integers while parsing messages
	err          error
	// ignoreDepth tracks the depth of recursively parsed ignored fields
	ignoreDepth int
	// depth tracks the nesting of decoded values (see enter); a Decoder
	// made for a GobDecoderEx starts at the depth of its parent.
	depth, baseDepth       int
	TypeTransformFunctions map[int]func(any) any
}

// NewDecoder returns a new decoder that reads from the [io.Reader].
// If r does not also implement [io.ByteReader], it will be wrapped in a
// [bufio.Reader].
func NewDecoder(r io.Reader) *Decoder {
	dec := new(Decoder)
	dec.Make()
	dec.SetReader(r)

	return dec
}

func (dec *Decoder) Make() {
	dec.wireType = make(map[typeId]*wireType)
	dec.decoderCache = make(map[reflect.Type]map[typeId]*decEngine)
	dec.ignorerCache = make(map[typeId]*decEngine)
	dec.countBuf = make([]byte, 9) // counts may be uint64s (unlikely!), require 9 bytes
	dec.TypeTransformFunctions = map[int]func(any) any{}
}

func (dec *Decoder) SetReader(r io.Reader) {
	if _, ok := r.(io.ByteReader); !ok {
		r = bufio.NewReader(r)
	}
	dec.r = r
}

func (dec *Decoder) SetTypeTransform(typeid int, fn func(any) any) {
	dec.TypeTransformFunctions[typeid] = fn
}

// wire returns the definition of a type received on the stream, or fails
// with errBadType: ids in the data are not trusted.
func (dec *Decoder) wire(id typeId) *wireType {
	w := dec.wireType[id]
	if w == nil {
		error_(errBadType)
	}
	return w
}

// typeKind returns the kind of a builtin or received type. A builtin id
// that is not a value type (the ids of the wire type descriptions) and an
// unknown id fail with errBadType.
func (dec *Decoder) typeKind(id typeId) reflect.Kind {
	if id.isBuiltin() {
		if t, ok := builtinIdToType(id).(*CommonType); ok {
			return t.Kind
		}
		error_(errBadType)
	}
	return dec.wire(id).Kind()
}

// enter counts one more level of nested values; leave undoes it. A value
// nested deeper than maxNestingDepth is an error: the decoder recurses once
// per level and must not run out of stack on hostile input. The count is
// reset by every top-level Decode, so a level left by a panic does not leak.
func (dec *Decoder) enter() {
	dec.depth++
	if dec.depth > maxNestingDepth {
		error_(errNesting)
	}
}

func (dec *Decoder) leave() { dec.depth-- }

// sliceElem returns the element type of a builtin or received slice type.
func (dec *Decoder) sliceElem(id typeId) typeId {
	if t := builtinIdToType(id); t != nil {
		if st, ok := t.(*sliceType); ok {
			return st.Elem
		}
		error_(errBadType)
	}
	if st := dec.wire(id).SliceT; st != nil {
		return st.Elem
	}
	error_(errBadType)
	return 0
}

// recvType loads the definition of a type.
func (dec *Decoder) recvType(id typeId) {
	// Have we already seen this type? That's an error
	if id.isBuiltin() || dec.wireType[id] != nil {
		dec.err = errors.New("gob: duplicate type received")
		return
	}

	// Type:
	wire := new(wireType)
	dec.decodeValue(tWireType, reflect.ValueOf(wire))
	if dec.err != nil {
		return
	}
	// Remember we've seen this type.
	dec.wireType[id] = wire
}

var errBadCount = errors.New("invalid message length")

// recvMessage reads the next count-delimited item from the input. It is the converse
// of Encoder.writeMessage. It returns false on EOF or other error reading the message.
func (dec *Decoder) recvMessage() bool {
	// Read a count.
	nbytes, _, err := decodeUintReader(dec.r, dec.countBuf)
	if err != nil {
		dec.err = err
		return false
	}
	if nbytes >= tooBig {
		dec.err = errBadCount
		return false
	}
	dec.readMessage(int(nbytes))
	return dec.err == nil
}

// readMessage reads the next nbytes bytes from the input.
func (dec *Decoder) readMessage(nbytes int) {
	if dec.buf.Len() != 0 {
		// The buffer should always be empty now.
		panic("non-empty decoder buffer")
	}
	// Read the data
	dec.buf.data, dec.err = saferio_ReadData(dec.buf.data, dec.r, uint64(nbytes))
	dec.buf.offset = 0
	if dec.err == io.EOF {
		dec.err = io.ErrUnexpectedEOF
	}
}

// toInt turns an encoded uint64 into an int, according to the marshaling rules.
func toInt(x uint64) int64 {
	i := int64(x >> 1)
	if x&1 != 0 {
		i = ^i
	}
	return i
}

func (dec *Decoder) nextInt() int64 {
	n, _, err := decodeUintReader(&dec.buf, dec.countBuf)
	if err != nil {
		dec.err = err
	}
	return toInt(n)
}

func (dec *Decoder) nextUint() uint64 {
	n, _, err := decodeUintReader(&dec.buf, dec.countBuf)
	if err != nil {
		dec.err = err
	}
	return n
}

// decodeTypeSequence parses:
// TypeSequence
//
//	(TypeDefinition DelimitedTypeDefinition*)?
//
// and returns the type id of the next value. It returns -1 at
// EOF.  Upon return, the remainder of dec.buf is the value to be
// decoded. If this is an interface value, it can be ignored by
// resetting that buffer.
func (dec *Decoder) decodeTypeSequence(isInterface bool) typeId {
	firstMessage := true
	for dec.err == nil {
		if dec.buf.Len() == 0 {
			if !dec.recvMessage() {
				// We can only return io.EOF if the input was empty.
				// If we read one or more type spec messages,
				// require a data item message to follow.
				// If we hit an EOF before that, then give ErrUnexpectedEOF.
				if !firstMessage && dec.err == io.EOF {
					dec.err = io.ErrUnexpectedEOF
				}
				break
			}
		}
		// Receive a type id.
		id := typeId(dec.nextInt())
		if id >= 0 {
			// Value follows.
			return typeId(id)
		}
		// Type definition for (-id) follows.
		dec.recvType(typeId(-id))
		if dec.err != nil {
			break
		}
		// When decoding an interface, after a type there may be a
		// DelimitedValue still in the buffer. Skip its count.
		// (Alternatively, the buffer is empty and the byte count
		// will be absorbed by recvMessage.)
		if dec.buf.Len() > 0 {
			if !isInterface {
				dec.err = errors.New("extra data in buffer")
				break
			}
			dec.nextUint()
		}
		firstMessage = false
	}
	return invalidTypeId
}

// Decode reads the next value from the input stream and stores
// it in the data represented by the empty interface value.
// If e is nil, the value will be discarded. Otherwise,
// the value underlying e must be a pointer to the
// correct type for the next data item received.
// If the input is at EOF, Decode returns [io.EOF] and
// does not modify e.
func (dec *Decoder) Decode(e any) error {
	if e == nil {
		return dec.DecodeValue(reflect.Value{})
	}
	value := reflect.ValueOf(e)
	// If e represents a value as opposed to a pointer, the answer won't
	// get back to the caller. Make sure it's a pointer.
	if value.Kind() != reflect.Pointer {
		dec.err = errors.New("gob: attempt to decode into a non-pointer")
		return dec.err
	}
	return dec.DecodeValue(value)
}

// DecodeValue reads the next value from the input stream.
// If v is the zero reflect.Value (v.Kind() == Invalid), DecodeValue discards the value.
// Otherwise, it stores the value into v. In that case, v must represent
// a non-nil pointer to data or be an assignable reflect.Value (v.CanSet())
// If the input is at EOF, DecodeValue returns [io.EOF] and
// does not modify v.
func (dec *Decoder) DecodeValue(v reflect.Value) error {
	if v.IsValid() {
		if v.Kind() == reflect.Pointer && !v.IsNil() {
			// That's okay, we'll store through the pointer.
		} else if !v.CanSet() {
			return errors.New("gob: DecodeValue of unassignable value")
		}
	}
	// Make sure we're single-threaded through here.
	dec.mutex.Lock()
	defer dec.mutex.Unlock()

	dec.buf.Reset() // In case data lingers from previous invocation.
	dec.err = nil
	dec.depth = dec.baseDepth
	id := dec.decodeTypeSequence(false)
	if dec.err == nil {
		dec.decodeValue(id, v)
	}
	return dec.err
}

// DecodeValue reads the next value from the input stream.
// If v is the zero reflect.Value (v.Kind() == Invalid), DecodeValue discards the value.
// Otherwise, it stores the value into v. In that case, v must represent
// a non-nil pointer to data or be an assignable reflect.Value (v.CanSet())
// If the input is at EOF, DecodeValue returns [io.EOF] and
// does not modify v.
func (dec *Decoder) DecodeJson() (v any, err error) {
	// Make sure we're single-threaded through here.
	dec.mutex.Lock()
	defer dec.mutex.Unlock()

	dec.buf.Reset() // In case data lingers from previous invocation.
	dec.err = nil
	dec.depth = dec.baseDepth
	id := dec.decodeTypeSequence(false)
	if dec.err == nil {
		v = dec.decodeAny(id)
	}
	return v, dec.err
}

// DecodeValue reads the next value from the input stream.
// If v is the zero reflect.Value (v.Kind() == Invalid), DecodeValue discards the value.
// Otherwise, it stores the value into v. In that case, v must represent
// a non-nil pointer to data or be an assignable reflect.Value (v.CanSet())
// If the input is at EOF, DecodeValue returns [io.EOF] and
// does not modify v.
func (dec *Decoder) DecodeType() (int, error) {
	dec.mutex.Lock()
	defer dec.mutex.Unlock()

	dec.buf.Reset() // In case data lingers from previous invocation.
	dec.err = nil
	id := dec.decodeTypeSequence(false)
	return int(id), dec.err
}

// If debug.go is compiled into the program, debugFunc prints a human-readable
// representation of the gob data read from r by calling that file's Debug function.
// Otherwise it is nil.
var debugFunc func(io.Reader)
