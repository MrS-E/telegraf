package modbus

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEncodeCoil(t *testing.T) {
	tests := []struct {
		name     string
		val      any
		expected uint16
		wantErr  bool
	}{
		{name: "bool true", val: true, expected: 0xFF00},
		{name: "bool false", val: false, expected: 0x0000},
		{name: "int64 positive", val: int64(1), expected: 0xFF00},
		{name: "int64 zero", val: int64(0), expected: 0x0000},
		{name: "int64 negative", val: int64(-1), expected: 0x0000},
		{name: "uint64 positive", val: uint64(42), expected: 0xFF00},
		{name: "uint64 zero", val: uint64(0), expected: 0x0000},
		{name: "float64 positive", val: float64(0.5), expected: 0xFF00},
		{name: "float64 zero", val: float64(0.0), expected: 0x0000},
		{name: "float64 negative", val: float64(-0.5), expected: 0x0000},
		{name: "float64 +Inf", val: math.Inf(1), expected: 0xFF00},
		{name: "float64 -Inf", val: math.Inf(-1), expected: 0x0000},
		{name: "string true", val: "true", expected: 0xFF00},
		{name: "string 1", val: "1", expected: 0xFF00},
		{name: "string false", val: "false", expected: 0x0000},
		{name: "string 0", val: "0", expected: 0x0000},
		{name: "bytes true", val: []byte("TRUE"), expected: 0xFF00},
		{name: "float64 NaN", val: math.NaN(), wantErr: true},
		{name: "float32 NaN", val: float32(math.NaN()), wantErr: true},
		{name: "string NaN", val: "NaN", wantErr: true},
		{name: "invalid string", val: "not_a_bool", wantErr: true},
		{name: "empty string", val: "", wantErr: true},
		{name: "unsupported type", val: struct{}{}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual, err := encodeCoil(tt.val)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, actual)
		})
	}
}

func TestRegisterEncodersDataTypesAndByteOrders(t *testing.T) {
	tests := []struct {
		name      string
		dataType  string
		byteOrder string
		registers int
		val       any
		expected  []byte
	}{
		// 16-bit types (parity with inputs.modbus)
		{
			name:      "INT16 default byte order",
			dataType:  "INT16",
			registers: 1,
			val:       int16(-21555),
			expected:  []byte{0xAB, 0xCD},
		},
		{
			name:      "INT16 AB",
			dataType:  "INT16",
			byteOrder: "AB",
			registers: 1,
			val:       int64(-21555),
			expected:  []byte{0xAB, 0xCD},
		},
		{
			name:      "INT16 BA",
			dataType:  "INT16",
			byteOrder: "BA",
			registers: 1,
			val:       int64(-12885),
			expected:  []byte{0xAB, 0xCD},
		},
		{
			name:      "UINT16 default byte order",
			dataType:  "UINT16",
			registers: 1,
			val:       uint64(0x1234),
			expected:  []byte{0x12, 0x34},
		},
		{
			name:      "UINT16 AB",
			dataType:  "UINT16",
			byteOrder: "AB",
			registers: 1,
			val:       uint16(0x1234),
			expected:  []byte{0x12, 0x34},
		},
		{
			name:      "UINT16 BA",
			dataType:  "UINT16",
			byteOrder: "BA",
			registers: 1,
			val:       uint16(0x1234),
			expected:  []byte{0x34, 0x12},
		},
		{
			name:      "FLOAT16 default byte order",
			dataType:  "FLOAT16",
			registers: 1,
			val:       float64(-0.509765625),
			expected:  []byte{0xB8, 0x14},
		},
		{
			name:      "FLOAT16-IEEE AB",
			dataType:  "FLOAT16-IEEE",
			byteOrder: "AB",
			registers: 1,
			val:       float64(-0.509765625),
			expected:  []byte{0xB8, 0x14},
		},
		{
			name:      "FLOAT16-IEEE BA",
			dataType:  "FLOAT16-IEEE",
			byteOrder: "BA",
			registers: 1,
			val:       float64(-0.509765625),
			expected:  []byte{0x14, 0xB8},
		},

		// 32-bit types (parity with inputs.modbus)
		{
			name:      "INT32 default byte order",
			dataType:  "INT32",
			registers: 2,
			val:       int32(-1430532899),
			expected:  []byte{0xAA, 0xBB, 0xCC, 0xDD},
		},
		{
			name:      "INT32 ABCD",
			dataType:  "INT32",
			byteOrder: "ABCD",
			registers: 2,
			val:       int64(-1430532899),
			expected:  []byte{0xAA, 0xBB, 0xCC, 0xDD},
		},
		{
			name:      "INT32 DCBA",
			dataType:  "INT32",
			byteOrder: "DCBA",
			registers: 2,
			val:       int64(-573785174),
			expected:  []byte{0xAA, 0xBB, 0xCC, 0xDD},
		},
		{
			name:      "INT32 BADC",
			dataType:  "INT32",
			byteOrder: "BADC",
			registers: 2,
			val:       int64(-1146430004),
			expected:  []byte{0xAA, 0xBB, 0xCC, 0xDD},
		},
		{
			name:      "INT32 CDAB",
			dataType:  "INT32",
			byteOrder: "CDAB",
			registers: 2,
			val:       int64(-857888069),
			expected:  []byte{0xAA, 0xBB, 0xCC, 0xDD},
		},
		{
			name:      "UINT32 default byte order",
			dataType:  "UINT32",
			registers: 2,
			val:       uint32(2864434397),
			expected:  []byte{0xAA, 0xBB, 0xCC, 0xDD},
		},
		{
			name:      "UINT32 ABCD",
			dataType:  "UINT32",
			byteOrder: "ABCD",
			registers: 2,
			val:       uint64(2864434397),
			expected:  []byte{0xAA, 0xBB, 0xCC, 0xDD},
		},
		{
			name:      "UINT32 DCBA",
			dataType:  "UINT32",
			byteOrder: "DCBA",
			registers: 2,
			val:       uint64(3721182122),
			expected:  []byte{0xAA, 0xBB, 0xCC, 0xDD},
		},
		{
			name:      "UINT32 BADC",
			dataType:  "UINT32",
			byteOrder: "BADC",
			registers: 2,
			val:       uint64(3148537292),
			expected:  []byte{0xAA, 0xBB, 0xCC, 0xDD},
		},
		{
			name:      "UINT32 CDAB",
			dataType:  "UINT32",
			byteOrder: "CDAB",
			registers: 2,
			val:       uint64(3437079227),
			expected:  []byte{0xAA, 0xBB, 0xCC, 0xDD},
		},
		{
			name:      "FLOAT32 default byte order",
			dataType:  "FLOAT32",
			registers: 2,
			val:       float64(math.Float32frombits(0xAABBCCDD)),
			expected:  []byte{0xAA, 0xBB, 0xCC, 0xDD},
		},
		{
			name:      "FLOAT32-IEEE ABCD",
			dataType:  "FLOAT32-IEEE",
			byteOrder: "ABCD",
			registers: 2,
			val:       float32(1.5), // 0x3FC00000
			expected:  []byte{0x3F, 0xC0, 0x00, 0x00},
		},
		{
			name:      "FLOAT32-IEEE BADC",
			dataType:  "FLOAT32-IEEE",
			byteOrder: "BADC",
			registers: 2,
			val:       float32(1.5),
			expected:  []byte{0xC0, 0x3F, 0x00, 0x00},
		},
		{
			name:      "FLOAT32-IEEE CDAB",
			dataType:  "FLOAT32-IEEE",
			byteOrder: "CDAB",
			registers: 2,
			val:       float32(1.5),
			expected:  []byte{0x00, 0x00, 0x3F, 0xC0},
		},
		{
			name:      "FLOAT32-IEEE DCBA",
			dataType:  "FLOAT32-IEEE",
			byteOrder: "DCBA",
			registers: 2,
			val:       float32(1.5),
			expected:  []byte{0x00, 0x00, 0xC0, 0x3F},
		},

		// 64-bit types (parity with inputs.modbus)
		{
			name:      "INT64 default byte order",
			dataType:  "INT64",
			registers: 4,
			val:       int64(1099511671757),
			expected:  []byte{0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0xAB, 0xCD},
		},
		{
			name:      "INT64 ABCDEFGH",
			dataType:  "INT64",
			byteOrder: "ABCDEFGH",
			registers: 4,
			val:       int64(1099511671757),
			expected:  []byte{0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0xAB, 0xCD},
		},
		{
			name:      "INT64 HGFEDCBA",
			dataType:  "INT64",
			byteOrder: "HGFEDCBA",
			registers: 4,
			val:       int64(-1387387292028),
			expected:  []byte{0x84, 0xF6, 0x45, 0xF9, 0xBC, 0xFE, 0xFF, 0xFF},
		},
		{
			name:      "INT64 BADCFEHG",
			dataType:  "INT64",
			byteOrder: "BADCFEHG",
			registers: 4,
			val:       int64(-1387387292028),
			expected:  []byte{0xFF, 0xFF, 0xBC, 0xFE, 0x45, 0xF9, 0x84, 0xF6},
		},
		{
			name:      "INT64 GHEFCDAB",
			dataType:  "INT64",
			byteOrder: "GHEFCDAB",
			registers: 4,
			val:       int64(-1387387292028),
			expected:  []byte{0xF6, 0x84, 0xF9, 0x45, 0xFE, 0xBC, 0xFF, 0xFF},
		},
		{
			name:      "UINT64 default byte order",
			dataType:  "UINT64",
			registers: 4,
			val:       uint64(1099511671757),
			expected:  []byte{0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0xAB, 0xCD},
		},
		{
			name:      "UINT64 ABCDEFGH",
			dataType:  "UINT64",
			byteOrder: "ABCDEFGH",
			registers: 4,
			val:       uint64(1099511671757),
			expected:  []byte{0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0xAB, 0xCD},
		},
		{
			name:      "UINT64 HGFEDCBA",
			dataType:  "UINT64",
			byteOrder: "HGFEDCBA",
			registers: 4,
			val:       uint64(18446742686322259588),
			expected:  []byte{0x84, 0xF6, 0x45, 0xF9, 0xBC, 0xFE, 0xFF, 0xFF},
		},
		{
			name:      "UINT64 BADCFEHG",
			dataType:  "UINT64",
			byteOrder: "BADCFEHG",
			registers: 4,
			val:       uint64(18446742686322259588),
			expected:  []byte{0xFF, 0xFF, 0xBC, 0xFE, 0x45, 0xF9, 0x84, 0xF6},
		},
		{
			name:      "UINT64 GHEFCDAB",
			dataType:  "UINT64",
			byteOrder: "GHEFCDAB",
			registers: 4,
			val:       uint64(18446742686322259588),
			expected:  []byte{0xF6, 0x84, 0xF9, 0x45, 0xFE, 0xBC, 0xFF, 0xFF},
		},
		{
			name:      "FLOAT64 default byte order",
			dataType:  "FLOAT64",
			registers: 4,
			val:       float64(-0.02774907295123737),
			expected:  []byte{0xBF, 0x9C, 0x6A, 0x40, 0xC3, 0x47, 0x8F, 0x55},
		},
		{
			name:      "FLOAT64-IEEE ABCDEFGH",
			dataType:  "FLOAT64-IEEE",
			byteOrder: "ABCDEFGH",
			registers: 4,
			val:       float64(-0.02774907295123737),
			expected:  []byte{0xBF, 0x9C, 0x6A, 0x40, 0xC3, 0x47, 0x8F, 0x55},
		},
		{
			name:      "FLOAT64-IEEE HGFEDCBA",
			dataType:  "FLOAT64-IEEE",
			byteOrder: "HGFEDCBA",
			registers: 4,
			val:       float64(-0.02774907295123737),
			expected:  []byte{0x55, 0x8F, 0x47, 0xC3, 0x40, 0x6A, 0x9C, 0xBF},
		},
		{
			name:      "FLOAT64-IEEE BADCFEHG",
			dataType:  "FLOAT64-IEEE",
			byteOrder: "BADCFEHG",
			registers: 4,
			val:       float64(-0.02774907295123737),
			expected:  []byte{0x9C, 0xBF, 0x40, 0x6A, 0x47, 0xC3, 0x55, 0x8F},
		},
		{
			name:      "FLOAT64-IEEE GHEFCDAB",
			dataType:  "FLOAT64-IEEE",
			byteOrder: "GHEFCDAB",
			registers: 4,
			val:       float64(-0.02774907295123737),
			expected:  []byte{0x8F, 0x55, 0xC3, 0x47, 0x6A, 0x40, 0xBF, 0x9C},
		},

		// STRING (parity with inputs.modbus)
		{
			name:      "STRING AB 7 registers",
			dataType:  "STRING",
			byteOrder: "AB",
			registers: 7,
			val:       "Modbus String",
			expected:  []byte{0x4d, 0x6f, 0x64, 0x62, 0x75, 0x73, 0x20, 0x53, 0x74, 0x72, 0x69, 0x6e, 0x67, 0x00},
		},
		{
			name:      "STRING BA 7 registers",
			dataType:  "STRING",
			byteOrder: "BA",
			registers: 7,
			val:       "Modbus String",
			expected:  []byte{0x6f, 0x4d, 0x62, 0x64, 0x73, 0x75, 0x53, 0x20, 0x72, 0x74, 0x6e, 0x69, 0x00, 0x67},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			enc, err := newRegisterEncoder(tt.dataType, tt.byteOrder, tt.registers)
			require.NoError(t, err)

			actual, err := enc(tt.val)
			require.NoError(t, err)
			require.Equal(t, tt.expected, actual)
		})
	}
}

func TestTruncationAndInputConversions(t *testing.T) {
	tests := []struct {
		name      string
		dataType  string
		registers int
		val       any
		expected  []byte
	}{
		{name: "positive float truncated toward zero", dataType: "INT16", registers: 1, val: 23.9, expected: []byte{0x00, 0x17}},
		{name: "negative float truncated toward zero", dataType: "INT16", registers: 1, val: -23.9, expected: []byte{0xFF, 0xE9}},
		{name: "float32 positive truncated", dataType: "INT16", registers: 1, val: float32(23.9), expected: []byte{0x00, 0x17}},
		{name: "float32 negative truncated", dataType: "INT16", registers: 1, val: float32(-23.9), expected: []byte{0xFF, 0xE9}},
		{name: "sub-unit negative float to signed zero", dataType: "INT16", registers: 1, val: -0.9, expected: []byte{0x00, 0x00}},
		{name: "positive float to UINT16 truncated", dataType: "UINT16", registers: 1, val: 23.9, expected: []byte{0x00, 0x17}},
		{name: "fractional string positive to INT16", dataType: "INT16", registers: 1, val: "23.9", expected: []byte{0x00, 0x17}},
		{name: "fractional string negative to INT16", dataType: "INT16", registers: 1, val: "-23.9", expected: []byte{0xFF, 0xE9}},
		{name: "fractional string negative to UINT16 clamped", dataType: "UINT16", registers: 1, val: "-23.9", expected: []byte{0x00, 0x00}},
		{name: "scientific string to INT16", dataType: "INT16", registers: 1, val: "1.5e2", expected: []byte{0x00, 0x96}},
		{name: "scientific fractional string truncated", dataType: "INT16", registers: 1, val: "2.99e1", expected: []byte{0x00, 0x1D}},
		{name: "negative scientific fractional string truncated", dataType: "INT16", registers: 1, val: "-2.99e1", expected: []byte{0xFF, 0xE3}},
		{name: "tiny scientific string underflow to zero", dataType: "INT16", registers: 1, val: "1e-500", expected: []byte{0x00, 0x00}},
		{name: "plus-prefixed integer string to UINT16", dataType: "UINT16", registers: 1, val: "+42", expected: []byte{0x00, 0x2A}},
		{name: "hex string to INT16", dataType: "INT16", registers: 1, val: "0x10", expected: []byte{0x00, 0x10}},
		{name: "hex string to UINT16", dataType: "UINT16", registers: 1, val: "0x10", expected: []byte{0x00, 0x10}},
		{name: "hex string to FLOAT32", dataType: "FLOAT32", registers: 2, val: "0x10", expected: []byte{0x41, 0x80, 0x00, 0x00}},
		{name: "bool true to INT16", dataType: "INT16", registers: 1, val: true, expected: []byte{0x00, 0x01}},
		{name: "bool false to UINT16", dataType: "UINT16", registers: 1, val: false, expected: []byte{0x00, 0x00}},
		{name: "bool true to FLOAT32", dataType: "FLOAT32", registers: 2, val: true, expected: []byte{0x3F, 0x80, 0x00, 0x00}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			enc, err := newRegisterEncoder(tt.dataType, "", tt.registers)
			require.NoError(t, err)

			actual, err := enc(tt.val)
			require.NoError(t, err)
			require.Equal(t, tt.expected, actual)
		})
	}
}

func TestClampingAnd64BitBoundaries(t *testing.T) {
	u16Bytes := func(v uint16) []byte {
		b := make([]byte, 2)
		binary.BigEndian.PutUint16(b, v)
		return b
	}
	u32Bytes := func(v uint32) []byte {
		b := make([]byte, 4)
		binary.BigEndian.PutUint32(b, v)
		return b
	}
	u64Bytes := func(v uint64) []byte {
		b := make([]byte, 8)
		binary.BigEndian.PutUint64(b, v)
		return b
	}

	tests := []struct {
		name      string
		dataType  string
		registers int
		val       any
		expected  []byte
	}{
		// INT16 & UINT16 clamping
		{name: "INT16 overflow int", dataType: "INT16", registers: 1, val: int64(40000), expected: u16Bytes(0x7FFF)},
		{name: "INT16 underflow int", dataType: "INT16", registers: 1, val: int64(-40000), expected: u16Bytes(0x8000)},
		{name: "INT16 overflow uint64 max", dataType: "INT16", registers: 1, val: uint64(math.MaxUint64), expected: u16Bytes(0x7FFF)},
		{name: "INT16 overflow +Inf", dataType: "INT16", registers: 1, val: math.Inf(1), expected: u16Bytes(0x7FFF)},
		{name: "INT16 underflow -Inf", dataType: "INT16", registers: 1, val: math.Inf(-1), expected: u16Bytes(0x8000)},
		{name: "UINT16 overflow int", dataType: "UINT16", registers: 1, val: int64(70000), expected: u16Bytes(0xFFFF)},
		{name: "UINT16 negative int clamped to 0", dataType: "UINT16", registers: 1, val: int64(-5), expected: u16Bytes(0x0000)},
		{name: "UINT16 negative float clamped to 0", dataType: "UINT16", registers: 1, val: -0.5, expected: u16Bytes(0x0000)},
		{name: "UINT16 overflow +Inf", dataType: "UINT16", registers: 1, val: math.Inf(1), expected: u16Bytes(0xFFFF)},
		{name: "UINT16 underflow -Inf", dataType: "UINT16", registers: 1, val: math.Inf(-1), expected: u16Bytes(0x0000)},

		// INT32 & UINT32 clamping
		{name: "INT32 overflow", dataType: "INT32", registers: 2, val: int64(math.MaxInt32) + 100, expected: u32Bytes(0x7FFFFFFF)},
		{name: "INT32 underflow", dataType: "INT32", registers: 2, val: int64(math.MinInt32) - 100, expected: u32Bytes(0x80000000)},
		{name: "UINT32 overflow", dataType: "UINT32", registers: 2, val: uint64(math.MaxUint32) + 100, expected: u32Bytes(0xFFFFFFFF)},
		{name: "UINT32 negative", dataType: "UINT32", registers: 2, val: int64(-1), expected: u32Bytes(0x00000000)},

		// INT64 exact precision & boundary clamping
		{name: "INT64 MaxInt64 exact", dataType: "INT64", registers: 4, val: int64(math.MaxInt64), expected: u64Bytes(0x7FFFFFFFFFFFFFFF)},
		{name: "INT64 MaxInt64-1 exact", dataType: "INT64", registers: 4, val: int64(math.MaxInt64 - 1), expected: u64Bytes(0x7FFFFFFFFFFFFFFE)},
		{name: "INT64 MaxInt64-1 string exact", dataType: "INT64", registers: 4, val: "9223372036854775806", expected: u64Bytes(0x7FFFFFFFFFFFFFFE)},
		{name: "INT64 MinInt64 exact", dataType: "INT64", registers: 4, val: int64(math.MinInt64), expected: u64Bytes(0x8000000000000000)},
		{name: "INT64 MinInt64+1 exact", dataType: "INT64", registers: 4, val: int64(math.MinInt64 + 1), expected: u64Bytes(0x8000000000000001)},
		{name: "INT64 uint64 MaxInt64", dataType: "INT64", registers: 4, val: uint64(math.MaxInt64), expected: u64Bytes(0x7FFFFFFFFFFFFFFF)},
		{name: "INT64 uint64 MaxInt64+1 clamped", dataType: "INT64", registers: 4, val: uint64(math.MaxInt64) + 1, expected: u64Bytes(0x7FFFFFFFFFFFFFFF)},
		{name: "INT64 uint64 MaxUint64 clamped", dataType: "INT64", registers: 4, val: uint64(math.MaxUint64), expected: u64Bytes(0x7FFFFFFFFFFFFFFF)},
		{name: "INT64 float64 2^63 clamped", dataType: "INT64", registers: 4, val: float64(math.MaxInt64), expected: u64Bytes(0x7FFFFFFFFFFFFFFF)},
		{name: "INT64 float64 -2^63 exact", dataType: "INT64", registers: 4, val: float64(math.MinInt64), expected: u64Bytes(0x8000000000000000)},
		{name: "INT64 string overflow clamped", dataType: "INT64", registers: 4, val: "9223372036854775808", expected: u64Bytes(0x7FFFFFFFFFFFFFFF)},
		{name: "INT64 string underflow clamped", dataType: "INT64", registers: 4, val: "-9223372036854775809", expected: u64Bytes(0x8000000000000000)},
		{name: "INT64 hex overflow clamped", dataType: "INT64", registers: 4, val: "0x10000000000000000", expected: u64Bytes(0x7FFFFFFFFFFFFFFF)},
		{name: "INT64 scientific overflow clamped", dataType: "INT64", registers: 4, val: "1e500", expected: u64Bytes(0x7FFFFFFFFFFFFFFF)},
		{name: "INT64 scientific underflow clamped", dataType: "INT64", registers: 4, val: "-1e500", expected: u64Bytes(0x8000000000000000)},

		// UINT64 exact precision & boundary clamping
		{name: "UINT64 MaxUint64 exact", dataType: "UINT64", registers: 4, val: uint64(math.MaxUint64), expected: u64Bytes(0xFFFFFFFFFFFFFFFF)},
		{name: "UINT64 MaxUint64-1 exact", dataType: "UINT64", registers: 4, val: uint64(math.MaxUint64 - 1), expected: u64Bytes(0xFFFFFFFFFFFFFFFE)},
		{name: "UINT64 MaxUint64-1 string exact", dataType: "UINT64", registers: 4, val: "18446744073709551614", expected: u64Bytes(0xFFFFFFFFFFFFFFFE)},
		{name: "UINT64 MinInt64 clamped to 0", dataType: "UINT64", registers: 4, val: int64(math.MinInt64), expected: u64Bytes(0)},
		{name: "UINT64 float64 2^64 clamped", dataType: "UINT64", registers: 4, val: float64(math.MaxUint64), expected: u64Bytes(0xFFFFFFFFFFFFFFFF)},
		{name: "UINT64 string overflow clamped", dataType: "UINT64", registers: 4, val: "18446744073709551616", expected: u64Bytes(0xFFFFFFFFFFFFFFFF)},
		{name: "UINT64 negative string underflow clamped", dataType: "UINT64", registers: 4, val: "-9223372036854775809", expected: u64Bytes(0)},
		{name: "UINT64 scientific overflow string clamped", dataType: "UINT64", registers: 4, val: "1e500", expected: u64Bytes(0xFFFFFFFFFFFFFFFF)},
		{name: "UINT64 scientific underflow string clamped", dataType: "UINT64", registers: 4, val: "-1e500", expected: u64Bytes(0)},

		// Floating-point finite-range clamping
		{name: "FLOAT16 positive overflow 70000", dataType: "FLOAT16", registers: 1, val: 70000.0, expected: u16Bytes(0x7BFF)},
		{name: "FLOAT16 positive near-inf 65520", dataType: "FLOAT16", registers: 1, val: 65520.0, expected: u16Bytes(0x7BFF)},
		{name: "FLOAT16 positive 1e300", dataType: "FLOAT16-IEEE", registers: 1, val: 1e300, expected: u16Bytes(0x7BFF)},
		{name: "FLOAT16 negative 1e300", dataType: "FLOAT16-IEEE", registers: 1, val: -1e300, expected: u16Bytes(0xFBFF)},
		{name: "FLOAT16 +Inf clamped", dataType: "FLOAT16", registers: 1, val: math.Inf(1), expected: u16Bytes(0x7BFF)},
		{name: "FLOAT16 -Inf clamped", dataType: "FLOAT16", registers: 1, val: math.Inf(-1), expected: u16Bytes(0xFBFF)},
		{name: "FLOAT32 positive 1e300", dataType: "FLOAT32-IEEE", registers: 2, val: 1e300, expected: u32Bytes(math.Float32bits(math.MaxFloat32))},
		{name: "FLOAT32 negative 1e300", dataType: "FLOAT32-IEEE", registers: 2, val: -1e300, expected: u32Bytes(math.Float32bits(-math.MaxFloat32))},
		{name: "FLOAT32 +Inf clamped", dataType: "FLOAT32", registers: 2, val: math.Inf(1), expected: u32Bytes(math.Float32bits(math.MaxFloat32))},
		{name: "FLOAT32 -Inf clamped", dataType: "FLOAT32", registers: 2, val: math.Inf(-1), expected: u32Bytes(math.Float32bits(-math.MaxFloat32))},
		{name: "FLOAT32 string 1e500 clamped", dataType: "FLOAT32", registers: 2, val: "1e500", expected: u32Bytes(math.Float32bits(math.MaxFloat32))},
		{name: "FLOAT64 +Inf clamped", dataType: "FLOAT64-IEEE", registers: 4, val: math.Inf(1), expected: u64Bytes(math.Float64bits(math.MaxFloat64))},
		{name: "FLOAT64 -Inf clamped", dataType: "FLOAT64-IEEE", registers: 4, val: math.Inf(-1), expected: u64Bytes(math.Float64bits(-math.MaxFloat64))},
		{name: "FLOAT64 string 1e500 clamped", dataType: "FLOAT64", registers: 4, val: "1e500", expected: u64Bytes(math.Float64bits(math.MaxFloat64))},
		{name: "FLOAT64 string -1e500 clamped", dataType: "FLOAT64", registers: 4, val: "-1e500", expected: u64Bytes(math.Float64bits(-math.MaxFloat64))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			enc, err := newRegisterEncoder(tt.dataType, "", tt.registers)
			require.NoError(t, err)

			actual, err := enc(tt.val)
			require.NoError(t, err)
			require.Equal(t, tt.expected, actual)
		})
	}
}

func TestStringEncoding(t *testing.T) {
	tests := []struct {
		name      string
		byteOrder string
		registers int
		val       any
		expected  []byte
	}{
		{
			name:      "empty string NUL-padded",
			byteOrder: "AB",
			registers: 2,
			val:       "",
			expected:  []byte{0x00, 0x00, 0x00, 0x00},
		},
		{
			name:      "short odd string AB NUL-padded",
			byteOrder: "AB",
			registers: 2,
			val:       "Hi!",
			expected:  []byte{'H', 'i', '!', 0x00},
		},
		{
			name:      "short odd string BA NUL-padded and swapped",
			byteOrder: "BA",
			registers: 2,
			val:       "Hi!",
			expected:  []byte{'i', 'H', 0x00, '!'},
		},
		{
			name:      "exact capacity string AB",
			byteOrder: "AB",
			registers: 2,
			val:       "ABCD",
			expected:  []byte{'A', 'B', 'C', 'D'},
		},
		{
			name:      "exact capacity string BA",
			byteOrder: "BA",
			registers: 2,
			val:       "ABCD",
			expected:  []byte{'B', 'A', 'D', 'C'},
		},
		{
			name:      "overlong string truncated to capacity AB",
			byteOrder: "AB",
			registers: 2,
			val:       "ABCDEFGH",
			expected:  []byte{'A', 'B', 'C', 'D'},
		},
		{
			name:      "overlong string truncated to capacity BA",
			byteOrder: "BA",
			registers: 2,
			val:       "ABCDEFGH",
			expected:  []byte{'B', 'A', 'D', 'C'},
		},
		{
			name:      "single register string default byte order",
			registers: 1,
			val:       "X",
			expected:  []byte{'X', 0x00},
		},
		{
			name:      "integer converted via ToString",
			byteOrder: "AB",
			registers: 2,
			val:       int64(42),
			expected:  []byte{'4', '2', 0x00, 0x00},
		},
		{
			name:      "bool converted via ToString",
			byteOrder: "AB",
			registers: 2,
			val:       true,
			expected:  []byte{'t', 'r', 'u', 'e'},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			enc, err := newRegisterEncoder("STRING", tt.byteOrder, tt.registers)
			require.NoError(t, err)

			actual, err := enc(tt.val)
			require.NoError(t, err)
			require.Equal(t, tt.expected, actual)
		})
	}

	t.Run("max 123 registers", func(t *testing.T) {
		enc, err := newRegisterEncoder("STRING", "AB", 123)
		require.NoError(t, err)
		actual, err := enc("ok")
		require.NoError(t, err)
		require.Len(t, actual, 246)
		require.Equal(t, byte('o'), actual[0])
		require.Equal(t, byte('k'), actual[1])
		require.Equal(t, byte(0), actual[245])
	})
}

func TestUnconvertibleValues(t *testing.T) {
	numericTypes := []struct {
		dataType  string
		registers int
	}{
		{dataType: "INT16", registers: 1},
		{dataType: "UINT16", registers: 1},
		{dataType: "FLOAT16", registers: 1},
		{dataType: "FLOAT16-IEEE", registers: 1},
		{dataType: "INT32", registers: 2},
		{dataType: "UINT32", registers: 2},
		{dataType: "FLOAT32", registers: 2},
		{dataType: "FLOAT32-IEEE", registers: 2},
		{dataType: "INT64", registers: 4},
		{dataType: "UINT64", registers: 4},
		{dataType: "FLOAT64", registers: 4},
		{dataType: "FLOAT64-IEEE", registers: 4},
	}

	badValues := []struct {
		name string
		val  any
	}{
		{name: "float64 NaN", val: math.NaN()},
		{name: "float32 NaN", val: float32(math.NaN())},
		{name: "string NaN", val: "NaN"},
		{name: "non-numeric string", val: "not_a_number"},
		{name: "empty string", val: ""},
		{name: "unsupported struct", val: struct{}{}},
	}

	for _, nt := range numericTypes {
		enc, err := newRegisterEncoder(nt.dataType, "", nt.registers)
		require.NoError(t, err)
		for _, bv := range badValues {
			t.Run(nt.dataType+"_"+bv.name, func(t *testing.T) {
				_, err := enc(bv.val)
				require.Error(t, err)
			})
		}
	}

	t.Run("STRING unsupported struct", func(t *testing.T) {
		enc, err := newRegisterEncoder("STRING", "AB", 2)
		require.NoError(t, err)
		_, err = enc(struct{}{})
		require.Error(t, err)
	})
}

func TestNewRegisterEncoderValidation(t *testing.T) {
	tests := []struct {
		name      string
		dataType  string
		byteOrder string
		registers int
		wantErr   string
	}{
		{name: "empty data type", dataType: "", registers: 1, wantErr: "unsupported data_type"},
		{name: "sub-register BIT", dataType: "BIT", registers: 1, wantErr: "unsupported data_type"},
		{name: "sub-register INT8L", dataType: "INT8L", registers: 1, wantErr: "unsupported data_type"},
		{name: "sub-register UINT8H", dataType: "UINT8H", registers: 1, wantErr: "unsupported data_type"},
		{name: "BOOL in holding registers", dataType: "BOOL", registers: 1, wantErr: "unsupported data_type"},
		{name: "INT16 wrong register count", dataType: "INT16", byteOrder: "AB", registers: 2, wantErr: "requires 1 register"},
		{name: "INT16 wrong byte order", dataType: "INT16", byteOrder: "ABCD", registers: 1, wantErr: "invalid byte_order"},
		{name: "INT32 wrong register count", dataType: "INT32", byteOrder: "ABCD", registers: 1, wantErr: "requires 2 registers"},
		{name: "INT32 wrong byte order", dataType: "INT32", byteOrder: "AB", registers: 2, wantErr: "invalid byte_order"},
		{name: "INT64 wrong register count", dataType: "INT64", byteOrder: "ABCDEFGH", registers: 2, wantErr: "requires 4 registers"},
		{name: "INT64 wrong byte order", dataType: "INT64", byteOrder: "ABCD", registers: 4, wantErr: "invalid byte_order"},
		{name: "STRING zero registers", dataType: "STRING", byteOrder: "AB", registers: 0, wantErr: "requires 1..123 registers"},
		{name: "STRING >123 registers", dataType: "STRING", byteOrder: "AB", registers: 124, wantErr: "requires 1..123 registers"},
		{name: "STRING wrong byte order", dataType: "STRING", byteOrder: "ABCD", registers: 2, wantErr: "invalid byte_order"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newRegisterEncoder(tt.dataType, tt.byteOrder, tt.registers)
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}
