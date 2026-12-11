package modbus

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/x448/float16"

	"github.com/influxdata/telegraf/internal"
)

const (
	coilOff           uint16  = 0x0000
	coilOn            uint16  = 0xFF00
	maxFloat16        float64 = 65504.0
	maxWriteRegisters int     = 123
)

type fieldEncoderFunc func(val any) ([]byte, error)

func encodeCoil(val any) (uint16, error) {
	if f, ok := asFloat64(val); ok && math.IsNaN(f) {
		return 0, errors.New("cannot convert NaN to bool")
	}

	b, err := internal.ToBool(val)
	if err != nil {
		return 0, err
	}
	if b {
		return coilOn, nil
	}
	return coilOff, nil
}

func newRegisterEncoder(dataType, byteOrder string, registers int) (fieldEncoderFunc, error) {
	switch dataType {
	case "INT16":
		return wrapSigned(byteOrder, dataType, registers, 1, math.MinInt16, math.MaxInt16)
	case "UINT16":
		return wrapUnsigned(byteOrder, dataType, registers, 1, math.MaxUint16)
	case "FLOAT16", "FLOAT16-IEEE":
		return wrapNumeric(byteOrder, dataType, registers, 1, func(val any) (uint64, error) {
			v, err := toClampedFloat64(val, maxFloat16)
			return uint64(float16.Fromfloat32(float32(v)).Bits()), err
		})
	case "INT32":
		return wrapSigned(byteOrder, dataType, registers, 2, math.MinInt32, math.MaxInt32)
	case "UINT32":
		return wrapUnsigned(byteOrder, dataType, registers, 2, math.MaxUint32)
	case "FLOAT32", "FLOAT32-IEEE":
		return wrapNumeric(byteOrder, dataType, registers, 2, func(val any) (uint64, error) {
			v, err := toClampedFloat64(val, math.MaxFloat32)
			return uint64(math.Float32bits(float32(v))), err
		})
	case "INT64":
		return wrapSigned(byteOrder, dataType, registers, 4, math.MinInt64, math.MaxInt64)
	case "UINT64":
		return wrapUnsigned(byteOrder, dataType, registers, 4, math.MaxUint64)
	case "FLOAT64", "FLOAT64-IEEE":
		return wrapNumeric(byteOrder, dataType, registers, 4, func(val any) (uint64, error) {
			v, err := toClampedFloat64(val, math.MaxFloat64)
			return math.Float64bits(v), err
		})
	case "STRING":
		return newStringEncoder(byteOrder, registers)
	default:
		return nil, fmt.Errorf("unsupported data_type %q", dataType)
	}
}

func wrapSigned(byteOrder, dataType string, registers, wantRegs int, minVal, maxVal int64) (fieldEncoderFunc, error) {
	return wrapNumeric(byteOrder, dataType, registers, wantRegs, func(val any) (uint64, error) {
		v, err := toClampedInt64(val, minVal, maxVal)
		return uint64(v), err
	})
}

func wrapUnsigned(byteOrder, dataType string, registers, wantRegs int, maxVal uint64) (fieldEncoderFunc, error) {
	return wrapNumeric(byteOrder, dataType, registers, wantRegs, func(val any) (uint64, error) {
		return toClampedUint64(val, maxVal)
	})
}

func wrapNumeric(byteOrder, dataType string, registers, wantRegs int, rawFn func(any) (uint64, error)) (fieldEncoderFunc, error) {
	order, swap, err := resolveByteOrder(byteOrder, dataType, registers, wantRegs)
	if err != nil {
		return nil, err
	}
	return func(val any) ([]byte, error) {
		raw, err := rawFn(val)
		if err != nil {
			return nil, err
		}
		buf := make([]byte, 2*wantRegs)
		switch wantRegs {
		case 1:
			order.PutUint16(buf, uint16(raw))
		case 2:
			order.PutUint32(buf, uint32(raw))
		case 4:
			order.PutUint64(buf, raw)
		}
		if swap {
			swapBytePairs(buf)
		}
		return buf, nil
	}, nil
}

func resolveByteOrder(byteOrder, dataType string, registers, wantRegs int) (binary.ByteOrder, bool, error) {
	if registers != wantRegs {
		if wantRegs == 1 {
			return nil, false, fmt.Errorf("data_type %q requires 1 register, got %d", dataType, registers)
		}
		return nil, false, fmt.Errorf("data_type %q requires %d registers, got %d", dataType, wantRegs, registers)
	}
	if byteOrder != "" && len(byteOrder) != 2*wantRegs {
		return nil, false, fmt.Errorf("invalid byte_order %q for data_type %q", byteOrder, dataType)
	}
	switch byteOrder {
	case "", "AB", "ABCD", "ABCDEFGH":
		return binary.BigEndian, false, nil
	case "BADC", "BADCFEHG":
		return binary.BigEndian, true, nil
	case "CDAB", "GHEFCDAB":
		return binary.LittleEndian, true, nil
	case "BA", "DCBA", "HGFEDCBA":
		return binary.LittleEndian, false, nil
	default:
		return nil, false, fmt.Errorf("invalid byte_order %q for data_type %q", byteOrder, dataType)
	}
}

func newStringEncoder(byteOrder string, registers int) (fieldEncoderFunc, error) {
	if registers < 1 || registers > maxWriteRegisters {
		return nil, fmt.Errorf("data_type 'STRING' requires 1..%d registers, got %d", maxWriteRegisters, registers)
	}
	var swap bool
	switch byteOrder {
	case "", "AB":
	case "BA":
		swap = true
	default:
		return nil, fmt.Errorf("invalid byte_order %q for data_type 'STRING'", byteOrder)
	}
	byteLen := 2 * registers
	return func(val any) ([]byte, error) {
		s, err := internal.ToString(val)
		if err != nil {
			return nil, err
		}
		buf := make([]byte, byteLen)
		copy(buf, s)
		if swap {
			swapBytePairs(buf)
		}
		return buf, nil
	}, nil
}

func swapBytePairs(b []byte) {
	for i := 0; i+1 < len(b); i += 2 {
		b[i], b[i+1] = b[i+1], b[i]
	}
}

func toClampedInt64(val any, minVal, maxVal int64) (int64, error) {
	if f, ok := asFloat64(val); ok {
		return clampFloatToInt64(f, minVal, maxVal)
	}

	v, err := internal.ToInt64(val)
	if err == nil {
		return min(max(v, minVal), maxVal), nil
	}
	if _, uerr := internal.ToUint64(val); uerr == nil {
		return maxVal, nil
	}
	if errors.Is(err, strconv.ErrRange) {
		return min(max(v, minVal), maxVal), nil
	}

	f, ferr := toFloat64AllowingOverflow(val)
	if ferr != nil {
		return 0, err
	}
	return clampFloatToInt64(f, minVal, maxVal)
}

func toClampedUint64(val any, maxVal uint64) (uint64, error) {
	if f, ok := asFloat64(val); ok {
		return clampFloatToUint64(f, maxVal)
	}

	u, err := internal.ToUint64(val)
	if err == nil {
		return min(u, maxVal), nil
	}
	i, ierr := internal.ToInt64(val)
	if ierr == nil {
		if i <= 0 {
			return 0, nil
		}
		return min(uint64(i), maxVal), nil
	}
	if errors.Is(ierr, strconv.ErrRange) && i < 0 {
		return 0, nil
	}
	if errors.Is(err, strconv.ErrRange) {
		return maxVal, nil
	}

	f, ferr := toFloat64AllowingOverflow(val)
	if ferr != nil {
		return 0, err
	}
	return clampFloatToUint64(f, maxVal)
}

func asFloat64(val any) (float64, bool) {
	switch v := val.(type) {
	case float32:
		return float64(v), true
	case float64:
		return v, true
	default:
		return 0, false
	}
}

func toClampedFloat64(val any, maxAbs float64) (float64, error) {
	f, err := toFloat64AllowingOverflow(val)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(f) {
		return 0, errors.New("cannot convert NaN to float")
	}
	return min(max(f, -maxAbs), maxAbs), nil
}

func toFloat64AllowingOverflow(val any) (float64, error) {
	f, err := internal.ToFloat64(val)
	if err == nil || errors.Is(err, strconv.ErrRange) {
		return f, nil
	}
	if u, uerr := internal.ToUint64(val); uerr == nil {
		return float64(u), nil
	}
	return 0, err
}

func clampFloatToInt64(f float64, minVal, maxVal int64) (int64, error) {
	if math.IsNaN(f) {
		return 0, errors.New("cannot convert NaN to integer")
	}
	if f <= -0x1p63 {
		return minVal, nil
	}
	if f >= 0x1p63 {
		return maxVal, nil
	}
	return min(max(int64(f), minVal), maxVal), nil
}

func clampFloatToUint64(f float64, maxVal uint64) (uint64, error) {
	if math.IsNaN(f) {
		return 0, errors.New("cannot convert NaN to unsigned integer")
	}
	if f <= 0 {
		return 0, nil
	}
	if f >= 0x1p64 {
		return maxVal, nil
	}
	return min(uint64(f), maxVal), nil
}
