package lock

import (
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const fastKeyMagic = "GLK2"

const (
	stateNil byte = iota
	stateString
	stateBytes
	stateBool
	stateInt
	stateInt8
	stateInt16
	stateInt32
	stateInt64
	stateUint
	stateUint8
	stateUint16
	stateUint32
	stateUint64
	stateUintptr
	stateFloat32
	stateFloat64
	stateDuration
	stateTime
	stateStrings
	stateGob byte = 255
)

func (k *Key) MarshalBinary() ([]byte, error) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if !k.serializable {
		return nil, ErrUnserializableKey
	}

	output := make([]byte, 0, estimateKeySize(k))
	output = append(output, fastKeyMagic...)
	var flags byte
	if k.hasExpiry {
		flags |= 1
	}
	output = append(output, flags)
	output = appendUint64(output, k.owner.Prefix)
	output = appendUint64(output, k.owner.Sequence)
	output = appendInt64(output, k.expiresAt.UnixNano())
	output = appendString(output, k.resource)
	output = appendString(output, k.backendTokenKey)
	output = appendString(output, k.backendToken)
	output = binary.AppendUvarint(output, uint64(len(k.state)))
	for name, value := range k.state {
		output = appendString(output, name)
		var err error
		output, err = appendStateValue(output, value)
		if err != nil {
			return nil, fmt.Errorf("encode key state %q: %w", name, err)
		}
	}
	return output, nil
}

func estimateKeySize(k *Key) int {
	size := 64 + len(k.resource) + len(k.backendTokenKey) + len(k.backendToken)
	for name, value := range k.state {
		size += len(name) + 12
		switch typed := value.(type) {
		case string:
			size += len(typed)
		case []byte:
			size += len(typed)
		case []string:
			for _, item := range typed {
				size += len(item) + 10
			}
		case time.Time:
			size += 32
		default:
			size += 16
		}
	}
	return size
}

func appendStateValue(output []byte, value any) ([]byte, error) {
	switch typed := value.(type) {
	case nil:
		return append(output, stateNil), nil
	case string:
		output = append(output, stateString)
		return appendString(output, typed), nil
	case []byte:
		output = append(output, stateBytes)
		output = binary.AppendUvarint(output, uint64(len(typed)))
		return append(output, typed...), nil
	case bool:
		output = append(output, stateBool, 0)
		if typed {
			output[len(output)-1] = 1
		}
		return output, nil
	case int:
		return appendIntState(output, stateInt, int64(typed)), nil
	case int8:
		return appendIntState(output, stateInt8, int64(typed)), nil
	case int16:
		return appendIntState(output, stateInt16, int64(typed)), nil
	case int32:
		return appendIntState(output, stateInt32, int64(typed)), nil
	case int64:
		return appendIntState(output, stateInt64, typed), nil
	case uint:
		return appendUintState(output, stateUint, uint64(typed)), nil
	case uint8:
		return appendUintState(output, stateUint8, uint64(typed)), nil
	case uint16:
		return appendUintState(output, stateUint16, uint64(typed)), nil
	case uint32:
		return appendUintState(output, stateUint32, uint64(typed)), nil
	case uint64:
		return appendUintState(output, stateUint64, typed), nil
	case uintptr:
		return appendUintState(output, stateUintptr, uint64(typed)), nil
	case float32:
		return appendUintState(output, stateFloat32, uint64(math.Float32bits(typed))), nil
	case float64:
		return appendUintState(output, stateFloat64, math.Float64bits(typed)), nil
	case time.Duration:
		return appendIntState(output, stateDuration, int64(typed)), nil
	case time.Time:
		payload, err := typed.MarshalBinary()
		if err != nil {
			return nil, err
		}
		output = append(output, stateTime)
		output = binary.AppendUvarint(output, uint64(len(payload)))
		return append(output, payload...), nil
	case []string:
		output = append(output, stateStrings)
		output = binary.AppendUvarint(output, uint64(len(typed)))
		for _, item := range typed {
			output = appendString(output, item)
		}
		return output, nil
	default:
		var buffer bytes.Buffer
		if err := gob.NewEncoder(&buffer).Encode(&value); err != nil {
			return nil, err
		}
		output = append(output, stateGob)
		output = binary.AppendUvarint(output, uint64(buffer.Len()))
		return append(output, buffer.Bytes()...), nil
	}
}

func appendIntState(output []byte, tag byte, value int64) []byte {
	output = append(output, tag)
	return appendInt64(output, value)
}

func appendUintState(output []byte, tag byte, value uint64) []byte {
	output = append(output, tag)
	return appendUint64(output, value)
}

func appendInt64(output []byte, value int64) []byte {
	return appendUint64(output, uint64(value))
}

func appendUint64(output []byte, value uint64) []byte {
	var encoded [8]byte
	binary.LittleEndian.PutUint64(encoded[:], value)
	return append(output, encoded[:]...)
}

func appendString(output []byte, value string) []byte {
	output = binary.AppendUvarint(output, uint64(len(value)))
	return append(output, value...)
}

func DecodeKey(payload []byte) (*Key, error) {
	return decodeKey(payload)
}

func decodeKey(payload []byte) (*Key, error) {
	if bytes.HasPrefix(payload, []byte(fastKeyMagic)) {
		return decodeFastKey(payload)
	}
	if bytes.HasPrefix(payload, []byte("O:")) {
		return decodeLegacyObjectKey(payload)
	}
	return decodeGobKey(payload)
}

func decodeFastKey(payload []byte) (*Key, error) {
	parser := keyParser{data: payload, text: string(payload), offset: len(fastKeyMagic)}
	flags, err := parser.byte()
	if err != nil || flags&^byte(1) != 0 {
		return nil, fmt.Errorf("decode key: invalid flags")
	}
	prefix, err := parser.uint64()
	if err != nil {
		return nil, err
	}
	sequence, err := parser.uint64()
	if err != nil {
		return nil, err
	}
	expiresAt, err := parser.uint64()
	if err != nil {
		return nil, err
	}
	resource, err := parser.string()
	if err != nil {
		return nil, err
	}
	tokenKey, err := parser.string()
	if err != nil {
		return nil, err
	}
	token, err := parser.string()
	if err != nil {
		return nil, err
	}
	count, err := parser.uvarint()
	if err != nil || count > uint64(parser.remaining()) {
		return nil, fmt.Errorf("decode key: invalid state count")
	}
	var state map[string]any
	if count > 0 {
		state = make(map[string]any, int(count))
	}
	for range count {
		name, nameErr := parser.string()
		if nameErr != nil {
			return nil, nameErr
		}
		value, valueErr := parser.stateValue()
		if valueErr != nil {
			return nil, fmt.Errorf("decode key state %q: %w", name, valueErr)
		}
		state[name] = value
	}
	if parser.remaining() != 0 {
		return nil, fmt.Errorf("decode key: trailing data")
	}
	owner := ownerID{Prefix: prefix, Sequence: sequence}
	if owner.isZero() {
		owner = newOwnerID()
	}
	key := &Key{
		resource:        resource,
		owner:           owner,
		backendTokenKey: tokenKey,
		backendToken:    token,
		hasExpiry:       flags&1 != 0,
		state:           state,
		serializable:    true,
	}
	if key.hasExpiry {
		key.expiresAt = time.Unix(0, int64(expiresAt)).Round(0)
	}
	return key, nil
}

type keyParser struct {
	data   []byte
	text   string
	offset int
}

func (p *keyParser) remaining() int { return len(p.data) - p.offset }

func (p *keyParser) byte() (byte, error) {
	if p.remaining() < 1 {
		return 0, fmt.Errorf("decode key: truncated payload")
	}
	value := p.data[p.offset]
	p.offset++
	return value, nil
}

func (p *keyParser) uint64() (uint64, error) {
	if p.remaining() < 8 {
		return 0, fmt.Errorf("decode key: truncated integer")
	}
	value := binary.LittleEndian.Uint64(p.data[p.offset : p.offset+8])
	p.offset += 8
	return value, nil
}

func (p *keyParser) uvarint() (uint64, error) {
	value, size := binary.Uvarint(p.data[p.offset:])
	if size <= 0 {
		return 0, fmt.Errorf("decode key: invalid length")
	}
	p.offset += size
	return value, nil
}

func (p *keyParser) string() (string, error) {
	length, err := p.uvarint()
	if err != nil || length > uint64(p.remaining()) {
		return "", fmt.Errorf("decode key: invalid string length")
	}
	start := p.offset
	p.offset += int(length)
	return p.text[start:p.offset], nil
}

func (p *keyParser) bytes() ([]byte, error) {
	length, err := p.uvarint()
	if err != nil || length > uint64(p.remaining()) {
		return nil, fmt.Errorf("decode key: invalid byte length")
	}
	start := p.offset
	p.offset += int(length)
	return append([]byte(nil), p.data[start:p.offset]...), nil
}

func (p *keyParser) stateValue() (any, error) {
	tag, err := p.byte()
	if err != nil {
		return nil, err
	}
	switch tag {
	case stateNil:
		return nil, nil
	case stateString:
		return p.string()
	case stateBytes:
		return p.bytes()
	case stateBool:
		value, boolErr := p.byte()
		if boolErr != nil || value > 1 {
			return nil, fmt.Errorf("invalid bool")
		}
		return value == 1, nil
	case stateInt, stateInt8, stateInt16, stateInt32, stateInt64, stateDuration:
		value, intErr := p.uint64()
		if intErr != nil {
			return nil, intErr
		}
		return decodedSignedState(tag, int64(value)), nil
	case stateUint, stateUint8, stateUint16, stateUint32, stateUint64, stateUintptr, stateFloat32, stateFloat64:
		value, uintErr := p.uint64()
		if uintErr != nil {
			return nil, uintErr
		}
		return decodedUnsignedState(tag, value), nil
	case stateTime:
		value, timeErr := p.bytes()
		if timeErr != nil {
			return nil, timeErr
		}
		var decoded time.Time
		if timeErr = decoded.UnmarshalBinary(value); timeErr != nil {
			return nil, timeErr
		}
		return decoded, nil
	case stateStrings:
		count, countErr := p.uvarint()
		if countErr != nil || count > uint64(p.remaining()) {
			return nil, fmt.Errorf("invalid string slice count")
		}
		values := make([]string, int(count))
		for i := range values {
			values[i], countErr = p.string()
			if countErr != nil {
				return nil, countErr
			}
		}
		return values, nil
	case stateGob:
		value, gobErr := p.bytes()
		if gobErr != nil {
			return nil, gobErr
		}
		var decoded any
		if gobErr = gob.NewDecoder(bytes.NewReader(value)).Decode(&decoded); gobErr != nil {
			return nil, gobErr
		}
		return decoded, nil
	default:
		return nil, fmt.Errorf("unsupported state tag %d", tag)
	}
}

func decodedSignedState(tag byte, value int64) any {
	switch tag {
	case stateInt:
		return int(value)
	case stateInt8:
		return int8(value)
	case stateInt16:
		return int16(value)
	case stateInt32:
		return int32(value)
	case stateDuration:
		return time.Duration(value)
	default:
		return value
	}
}

func decodedUnsignedState(tag byte, value uint64) any {
	switch tag {
	case stateUint:
		return uint(value)
	case stateUint8:
		return uint8(value)
	case stateUint16:
		return uint16(value)
	case stateUint32:
		return uint32(value)
	case stateUintptr:
		return uintptr(value)
	case stateFloat32:
		return math.Float32frombits(uint32(value))
	case stateFloat64:
		return math.Float64frombits(value)
	default:
		return value
	}
}

func decodeGobKey(payload []byte) (*Key, error) {
	var wire keyWire
	if err := gob.NewDecoder(bytes.NewReader(payload)).Decode(&wire); err != nil {
		return nil, fmt.Errorf("decode key: %w", err)
	}
	if wire.Version != keyEncodingVersion {
		return nil, fmt.Errorf("decode key: unsupported version %d", wire.Version)
	}
	if wire.Owner.isZero() {
		wire.Owner = newOwnerID()
	}
	return &Key{
		resource:        wire.Resource,
		owner:           wire.Owner,
		backendTokenKey: wire.TokenKey,
		backendToken:    wire.Token,
		expiresAt:       wire.ExpiresAt,
		hasExpiry:       wire.HasExpiry,
		state:           wire.State,
		serializable:    true,
	}, nil
}

func decodeLegacyObjectKey(payload []byte) (*Key, error) {
	text := string(payload)
	resourceMarker := "resource\";s:"
	_, after, ok := strings.Cut(text, resourceMarker)
	if !ok {
		return nil, fmt.Errorf("decode legacy key: resource is not a string")
	}
	rest := after
	colon := strings.IndexByte(rest, ':')
	if colon < 1 {
		return nil, fmt.Errorf("decode legacy key: malformed resource length")
	}
	length, err := strconv.Atoi(rest[:colon])
	if err != nil || length < 0 {
		return nil, fmt.Errorf("decode legacy key: malformed resource length")
	}
	rest = rest[colon+1:]
	if !strings.HasPrefix(rest, "\"") || len(rest) < length+2 {
		return nil, fmt.Errorf("decode legacy key: malformed resource")
	}
	return NewKey(rest[1 : 1+length]), nil
}

func NormalizeKey(key *Key) ([]byte, error) {
	if key == nil {
		return nil, fmt.Errorf("normalize key: nil key")
	}
	return key.MarshalBinary()
}

func DenormalizeKey(payload []byte) (*Key, error) {
	return DecodeKey(payload)
}
