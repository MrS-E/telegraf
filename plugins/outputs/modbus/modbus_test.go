package modbus

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tbrandon/mbserver"

	"github.com/influxdata/telegraf"
	"github.com/influxdata/telegraf/config"
	"github.com/influxdata/telegraf/metric"
	common "github.com/influxdata/telegraf/plugins/common/modbus"
	_ "github.com/influxdata/telegraf/plugins/inputs/modbus"
	"github.com/influxdata/telegraf/plugins/outputs"
	"github.com/influxdata/telegraf/testutil"
)

func TestPluginRegistered(t *testing.T) {
	t.Parallel()

	creator, ok := outputs.Outputs["modbus"]
	require.True(t, ok)

	out, ok := creator().(*Modbus)
	require.True(t, ok)
	require.Equal(t, config.Duration(time.Second), out.Timeout)
	require.NoError(t, out.Close())
	require.NotEmpty(t, out.SampleConfig())
}

func TestSampleConfig(t *testing.T) {
	t.Parallel()

	plugin := &Modbus{}
	sample := plugin.SampleConfig()
	require.NotEmpty(t, sample)

	t.Run("default sample config", func(t *testing.T) {
		t.Parallel()

		cfg := config.NewConfig()
		require.NoError(t, cfg.LoadConfigData([]byte(sample), config.EmptySourcePath))
		require.Len(t, cfg.Outputs, 1)
		require.NoError(t, cfg.Outputs[0].Init())

		parsed, ok := cfg.Outputs[0].Output.(*Modbus)
		require.True(t, ok)
		require.Equal(t, "Device", parsed.Name)
		require.Equal(t, byte(1), parsed.SlaveID)
		require.Equal(t, config.Duration(time.Second), parsed.Timeout)
		require.Zero(t, parsed.RetriesWaitTime)
		require.Equal(t, "tcp://localhost:502", parsed.Controller)
		require.Len(t, parsed.Coils, 1)
		require.Len(t, parsed.HoldingRegisters, 3)
	})

	t.Run("commented serial and rs485 options", func(t *testing.T) {
		t.Parallel()

		serialCfg := sample
		for _, pair := range [][2]string{
			{`  controller = "tcp://localhost:502"`, `  # controller = "tcp://localhost:502"`},
			{`  # controller = "file:///dev/ttyUSB0"`, `  controller = "file:///dev/ttyUSB0"`},
			{`  # busy_retries = 0`, `  busy_retries = 2`},
			{`  # busy_retries_wait = "0s"`, `  busy_retries_wait = "100ms"`},
			{`  # baud_rate = 9600`, `  baud_rate = 9600`},
			{`  # data_bits = 8`, `  data_bits = 8`},
			{`  # parity = "N"`, `  parity = "N"`},
			{`  # stop_bits = 1`, `  stop_bits = 1`},
			{`  # transmission_mode = "auto"`, `  transmission_mode = "auto"`},
			{`  # log_level = "trace"`, `  log_level = "trace"`},
			{`  # [outputs.modbus.rs485]`, `  [outputs.modbus.rs485]`},
			{`    # delay_rts_before_send = "0ms"`, `    delay_rts_before_send = "1ms"`},
			{`    # delay_rts_after_send = "0ms"`, `    delay_rts_after_send = "2ms"`},
			{`    # rts_high_during_send = false`, `    rts_high_during_send = true`},
			{`    # rts_high_after_send = false`, `    rts_high_after_send = false`},
			{`    # rx_during_tx = false`, `    rx_during_tx = false`},
		} {
			require.Truef(t, strings.Contains(serialCfg, pair[0]), "sample.conf missing %q", pair[0])
			serialCfg = strings.Replace(serialCfg, pair[0], pair[1], 1)
		}

		cfg := config.NewConfig()
		require.NoError(t, cfg.LoadConfigData([]byte(serialCfg), config.EmptySourcePath))
		require.Len(t, cfg.Outputs, 1)
		require.NoError(t, cfg.Outputs[0].Init())

		parsed, ok := cfg.Outputs[0].Output.(*Modbus)
		require.True(t, ok)
		require.Equal(t, "file:///dev/ttyUSB0", parsed.Controller)
		require.Equal(t, 2, parsed.Retries)
		require.Equal(t, config.Duration(100*time.Millisecond), parsed.RetriesWaitTime)
		require.NotNil(t, parsed.RS485)
		require.True(t, parsed.RS485.RtsHighDuringSend)
		require.Equal(t, config.Duration(time.Millisecond), parsed.RS485.DelayRtsBeforeSend)
		require.Equal(t, config.Duration(2*time.Millisecond), parsed.RS485.DelayRtsAfterSend)
	})
}

func TestInitValidation(t *testing.T) {
	t.Parallel()

	validCoil := []coilDefinition{{Name: "c0", Address: []uint16{0}}}
	validReg := []registerDefinition{{Name: "r0", ByteOrder: "AB", DataType: "INT16", Address: []uint16{0}}}

	tests := []struct {
		name    string
		plugin  Modbus
		wantErr string
	}{
		{
			name: "empty coils and holding_registers",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
			},
			wantErr: "neither coils nor holding_registers configured",
		},
		{
			name: "negative timeout",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{
					Controller: "tcp://localhost:502",
					Timeout:    config.Duration(-time.Second),
				},
				Coils: validCoil,
			},
			wantErr: "timeout cannot be negative",
		},
		{
			name: "negative busy_retries",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{
					Controller: "tcp://localhost:502",
					Retries:    -1,
				},
				Coils: validCoil,
			},
			wantErr: "busy_retries cannot be negative",
		},
		{
			name: "negative busy_retries_wait",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{
					Controller:      "tcp://localhost:502",
					RetriesWaitTime: config.Duration(-time.Millisecond),
				},
				Coils: validCoil,
			},
			wantErr: "busy_retries_wait cannot be negative",
		},
		{
			name: "empty coil name",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				Coils:            []coilDefinition{{Name: "", Address: []uint16{0}}},
			},
			wantErr: "empty field name in coils",
		},
		{
			name: "duplicate coil name",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				Coils: []coilDefinition{
					{Name: "dup", Address: []uint16{0}},
					{Name: "dup", Address: []uint16{1}},
				},
			},
			wantErr: `duplicate coil field "dup"`,
		},
		{
			name: "coil empty address",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				Coils:            []coilDefinition{{Name: "c0", Address: nil}},
			},
			wantErr: `coil "c0" requires 1 address, got 0`,
		},
		{
			name: "coil multiple addresses",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				Coils:            []coilDefinition{{Name: "c0", Address: []uint16{0, 1}}},
			},
			wantErr: `coil "c0" requires 1 address, got 2`,
		},
		{
			name: "coil unsupported data_type",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				Coils:            []coilDefinition{{Name: "c0", DataType: "UINT16", Address: []uint16{0}}},
			},
			wantErr: `coil "c0": unsupported data_type "UINT16"`,
		},
		{
			name: "coil explicit BOOL data_type allowed",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				Coils:            []coilDefinition{{Name: "c0", DataType: "BOOL", Address: []uint16{0}}},
			},
		},
		{
			name: "empty holding_register name",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{{Name: "", DataType: "INT16", Address: []uint16{0}}},
			},
			wantErr: "empty field name in holding_registers",
		},
		{
			name: "duplicate holding_register name",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{
					{Name: "dup", DataType: "INT16", Address: []uint16{0}},
					{Name: "dup", DataType: "INT16", Address: []uint16{1}},
				},
			},
			wantErr: `duplicate holding_register field "dup"`,
		},
		{
			name: "same name across coil and holding_register allowed",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				Coils:            []coilDefinition{{Name: "shared", Address: []uint16{0}}},
				HoldingRegisters: []registerDefinition{{Name: "shared", DataType: "INT16", Address: []uint16{0}}},
			},
		},
		{
			name: "holding_register empty address",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{{Name: "r0", DataType: "INT16", Address: nil}},
			},
			wantErr: "address list cannot be empty",
		},
		{
			name: "non-consecutive addresses",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{{Name: "r0", DataType: "INT32", ByteOrder: "ABCD", Address: []uint16{0, 2}}},
			},
			wantErr: "addresses must be consecutive",
		},
		{
			name: "descending addresses",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{{Name: "r0", DataType: "INT32", ByteOrder: "ABCD", Address: []uint16{2, 1}}},
			},
			wantErr: "addresses must be consecutive",
		},
		{
			name: "duplicate addresses",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{{Name: "r0", DataType: "INT32", ByteOrder: "ABCD", Address: []uint16{5, 5}}},
			},
			wantErr: "addresses must be consecutive",
		},
		{
			name: "address uint16 wraparound overflow",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{{Name: "r0", DataType: "INT32", ByteOrder: "ABCD", Address: []uint16{65535, 0}}},
			},
			wantErr: "address range overflows uint16",
		},
		{
			name: "valid max uint16 boundary addresses",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{{Name: "r0", DataType: "INT32", ByteOrder: "ABCD", Address: []uint16{65534, 65535}}},
			},
		},
		{
			name: "unsupported sub-register type INT8L",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{{Name: "r0", DataType: "INT8L", ByteOrder: "AB", Address: []uint16{0}}},
			},
			wantErr: `unsupported data_type "INT8L"`,
		},
		{
			name: "unsupported sub-register type BIT",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{{Name: "r0", DataType: "BIT", ByteOrder: "AB", Address: []uint16{0}}},
			},
			wantErr: `unsupported data_type "BIT"`,
		},
		{
			name: "wrong register count for INT32",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{{Name: "r0", DataType: "INT32", ByteOrder: "ABCD", Address: []uint16{0}}},
			},
			wantErr: `data_type "INT32" requires 2 registers, got 1`,
		},
		{
			name: "wrong byte_order for INT16",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{{Name: "r0", DataType: "INT16", ByteOrder: "ABCD", Address: []uint16{0}}},
			},
			wantErr: `invalid byte_order "ABCD" for data_type "INT16"`,
		},
		{
			name: "default empty byte_order allowed",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{{Name: "r0", DataType: "INT32", Address: []uint16{0, 1}}},
			},
		},
		{
			name: "STRING max 123 registers allowed",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{{Name: "s", DataType: "STRING", ByteOrder: "AB", Address: makeRange(0, 123)}},
			},
		},
		{
			name: "STRING exceeding 123 registers rejected",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost:502"},
				HoldingRegisters: []registerDefinition{{Name: "s", DataType: "STRING", ByteOrder: "AB", Address: makeRange(0, 124)}},
			},
			wantErr: "data_type 'STRING' requires 1..123 registers, got 124",
		},
		{
			name: "invalid controller missing port",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{Controller: "tcp://localhost"},
				HoldingRegisters: validReg,
			},
			wantErr: "missing port in address",
		},
		{
			name: "invalid transmission_mode for TCP",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{
					Controller:       "tcp://localhost:502",
					TransmissionMode: "RTU",
				},
				HoldingRegisters: validReg,
			},
			wantErr: "invalid transmission mode",
		},
		{
			name: "serial RTU with RS485 config valid",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{
					Controller:       "file:///dev/ttyUSB0",
					TransmissionMode: "RTU",
					BaudRate:         9600,
					DataBits:         8,
					Parity:           "N",
					StopBits:         1,
					RS485:            &common.RS485Config{RtsHighDuringSend: true},
				},
				HoldingRegisters: validReg,
			},
		},
		{
			name: "TCP RTUoverTCP and ASCIIoverTCP valid",
			plugin: Modbus{
				ConnectionConfig: common.ConnectionConfig{
					Controller:       "tcp://localhost:502",
					TransmissionMode: "RTUoverTCP",
				},
				HoldingRegisters: validReg,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := tt.plugin
			p.Log = testutil.Logger{Quiet: true}
			err := p.Init()
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestFunctionCodesAndUnbatchedDispatch(t *testing.T) {
	t.Parallel()

	serv, addr := startTestServer(t)

	type recordedFrame struct {
		slaveID  uint8
		funcCode uint8
		data     []byte
	}
	var mu sync.Mutex
	var frames []recordedFrame

	record := func(
		fn func(*mbserver.Server, mbserver.Framer) ([]byte, *mbserver.Exception),
	) func(*mbserver.Server, mbserver.Framer) ([]byte, *mbserver.Exception) {
		return func(s *mbserver.Server, f mbserver.Framer) ([]byte, *mbserver.Exception) {
			var slave uint8
			if tf, ok := f.(*mbserver.TCPFrame); ok {
				slave = tf.Device
			}
			dataCopy := append([]byte(nil), f.GetData()...)
			mu.Lock()
			frames = append(frames, recordedFrame{
				slaveID:  slave,
				funcCode: f.GetFunction(),
				data:     dataCopy,
			})
			mu.Unlock()
			return fn(s, f)
		}
	}

	serv.RegisterFunctionHandler(5, record(mbserver.WriteSingleCoil))
	serv.RegisterFunctionHandler(6, record(mbserver.WriteHoldingRegister))
	serv.RegisterFunctionHandler(15, record(mbserver.WriteMultipleCoils))
	serv.RegisterFunctionHandler(16, record(mbserver.WriteHoldingRegisters))

	plugin := &Modbus{
		Name:    "DispatchTest",
		SlaveID: 7,
		Log:     testutil.Logger{Quiet: true},
		ConnectionConfig: common.ConnectionConfig{
			Controller: "tcp://" + addr,
			Timeout:    config.Duration(2 * time.Second),
		},
		Coils: []coilDefinition{
			{Name: "c_on", Address: []uint16{0}},
			{Name: "c_off", Address: []uint16{1}},
		},
		HoldingRegisters: []registerDefinition{
			{Name: "hr_i16", ByteOrder: "BA", DataType: "INT16", Address: []uint16{0}},
			{Name: "hr_f16", ByteOrder: "AB", DataType: "FLOAT16-IEEE", Address: []uint16{1}},
			{Name: "hr_s1", ByteOrder: "AB", DataType: "STRING", Address: []uint16{2}},
			{Name: "hr_i32", ByteOrder: "ABCD", DataType: "INT32", Address: []uint16{3, 4}},
			{Name: "hr_f64", ByteOrder: "ABCDEFGH", DataType: "FLOAT64-IEEE", Address: []uint16{5, 6, 7, 8}},
			{Name: "hr_s3", ByteOrder: "AB", DataType: "STRING", Address: []uint16{9, 10, 11}},
		},
	}

	require.NoError(t, plugin.Init())
	require.NoError(t, plugin.Connect())
	t.Cleanup(func() { _ = plugin.Close() })

	// Set coil 1 to 1 beforehand so writing false proves 0x0000 clears it.
	serv.Coils[1] = 1

	m := metric.New("ctrl", nil, map[string]any{
		"c_on":   true,
		"c_off":  false,
		"hr_i16": int64(0x1234),
		"hr_f16": float64(1.5),
		"hr_s1":  "OK",
		"hr_i32": int64(0x01020304),
		"hr_f64": float64(-42.5),
		"hr_s3":  "HELLO",
	}, time.Unix(0, 0))

	require.NoError(t, plugin.Write([]telegraf.Metric{m}))

	mu.Lock()
	got := append([]recordedFrame(nil), frames...)
	mu.Unlock()

	// Exactly 8 unbatched writes in configuration order:
	// 2x FC 0x05 (coils), 3x FC 0x06 (1-register holding), 3x FC 0x10 (multi-register holding).
	require.Len(t, got, 8)

	wantFuncs := []uint8{5, 5, 6, 6, 6, 16, 16, 16}
	for i, wf := range wantFuncs {
		require.Equalf(t, uint8(7), got[i].slaveID, "frame %d slave_id", i)
		require.Equalf(t, wf, got[i].funcCode, "frame %d function code", i)
	}

	// Verify FC 0x05 PDU payloads: [addrHi, addrLo, valHi, valLo] -> 0xFF00 and 0x0000.
	require.Equal(t, []byte{0x00, 0x00, 0xFF, 0x00}, got[0].data[:4])
	require.Equal(t, []byte{0x00, 0x01, 0x00, 0x00}, got[1].data[:4])
	require.Equal(t, byte(1), serv.Coils[0])
	require.Equal(t, byte(0), serv.Coils[1])

	// Verify FC 0x06 wire byte order preservation: 0x1234 in BA -> wire [0x34, 0x12] -> register uint16(0x3412).
	require.Equal(t, []byte{0x00, 0x00, 0x34, 0x12}, got[2].data[:4])
	require.Equal(t, uint16(0x3412), serv.HoldingRegisters[0])
	require.Equal(t, uint16(0x4F4B), serv.HoldingRegisters[2]) // "OK"
}

func TestMissingFieldKeysIgnored(t *testing.T) {
	t.Parallel()

	serv, addr := startTestServer(t)

	var writeCalls atomic.Int32
	wrapCount := func(
		fn func(*mbserver.Server, mbserver.Framer) ([]byte, *mbserver.Exception),
	) func(*mbserver.Server, mbserver.Framer) ([]byte, *mbserver.Exception) {
		return func(s *mbserver.Server, f mbserver.Framer) ([]byte, *mbserver.Exception) {
			writeCalls.Add(1)
			return fn(s, f)
		}
	}
	serv.RegisterFunctionHandler(5, wrapCount(mbserver.WriteSingleCoil))
	serv.RegisterFunctionHandler(6, wrapCount(mbserver.WriteHoldingRegister))
	serv.RegisterFunctionHandler(16, wrapCount(mbserver.WriteHoldingRegisters))

	// Pre-populate sentinel values on server.
	serv.Coils[0] = 1
	serv.Coils[1] = 1
	serv.HoldingRegisters[0] = 0xBEEF
	serv.HoldingRegisters[1] = 0xCAFE
	serv.HoldingRegisters[2] = 0xDEAD

	plugin := &Modbus{
		SlaveID: 1,
		Log:     testutil.Logger{Quiet: true},
		ConnectionConfig: common.ConnectionConfig{
			Controller: "tcp://" + addr,
			Timeout:    config.Duration(2 * time.Second),
		},
		Coils: []coilDefinition{
			{Name: "c_untouched", Address: []uint16{0}},
			{Name: "c_present", Address: []uint16{1}},
		},
		HoldingRegisters: []registerDefinition{
			{Name: "r_untouched", ByteOrder: "AB", DataType: "UINT16", Address: []uint16{0}},
			{Name: "r_present", ByteOrder: "ABCD", DataType: "UINT32", Address: []uint16{1, 2}},
		},
	}

	require.NoError(t, plugin.Init())
	t.Cleanup(func() { _ = plugin.Close() })

	// Empty slice should do nothing and not even connect.
	require.NoError(t, plugin.Write(nil))
	require.Equal(t, int32(0), writeCalls.Load())

	// Metric with only unrelated fields triggers 0 Modbus writes; lazy connect works.
	mUnrelated := metric.New("m", nil, map[string]any{"other_field": 99}, time.Unix(0, 0))
	require.NoError(t, plugin.Write([]telegraf.Metric{mUnrelated}))
	require.Equal(t, int32(0), writeCalls.Load())

	// Metric with only c_present and r_present updates only those targets.
	mPartial := metric.New("m", nil, map[string]any{
		"c_present": false,
		"r_present": uint64(0x11223344),
	}, time.Unix(0, 0))
	require.NoError(t, plugin.Write([]telegraf.Metric{mPartial}))
	require.Equal(t, int32(2), writeCalls.Load())

	// Sentinel targets remain untouched; present targets updated.
	require.Equal(t, byte(1), serv.Coils[0])
	require.Equal(t, byte(0), serv.Coils[1])
	require.Equal(t, uint16(0xBEEF), serv.HoldingRegisters[0])
	require.Equal(t, uint16(0x1122), serv.HoldingRegisters[1])
	require.Equal(t, uint16(0x3344), serv.HoldingRegisters[2])
}

func TestInvalidFieldValuesLoggedAndSkipped(t *testing.T) {
	t.Parallel()

	serv, addr := startTestServer(t)
	serv.Coils[0] = 1
	serv.HoldingRegisters[0] = 0xAAAA
	serv.HoldingRegisters[1] = 0xBBBB
	serv.HoldingRegisters[2] = 0xCCCC

	logger := &testutil.CaptureLogger{Name: "outputs.modbus"}
	plugin := &Modbus{
		SlaveID: 1,
		Log:     logger,
		ConnectionConfig: common.ConnectionConfig{
			Controller: "tcp://" + addr,
			Timeout:    config.Duration(2 * time.Second),
		},
		Coils: []coilDefinition{
			{Name: "bad_coil", Address: []uint16{0}},
			{Name: "good_coil", Address: []uint16{1}},
		},
		HoldingRegisters: []registerDefinition{
			{Name: "bad_int", ByteOrder: "AB", DataType: "INT16", Address: []uint16{0}},
			{Name: "nan_float", ByteOrder: "ABCD", DataType: "FLOAT32-IEEE", Address: []uint16{1, 2}},
			{Name: "good_int", ByteOrder: "AB", DataType: "INT16", Address: []uint16{3}},
		},
	}

	require.NoError(t, plugin.Init())
	require.NoError(t, plugin.Connect())
	t.Cleanup(func() { _ = plugin.Close() })

	m1 := metric.New("m", nil, map[string]any{
		"bad_coil":  "not_a_bool",
		"bad_int":   "not_a_number",
		"nan_float": math.NaN(),
		"good_int":  int64(123),
	}, time.Unix(0, 0))
	m2 := metric.New("m", nil, map[string]any{
		"bad_coil":  math.NaN(),
		"good_coil": true,
	}, time.Unix(1, 0))

	require.NoError(t, plugin.Write([]telegraf.Metric{m1, m2}))

	// 4 unconvertible values logged (bad_coil x2, bad_int, nan_float).
	errs := logger.Errors()
	require.Len(t, errs, 4)

	// Bad fields left sentinel registers untouched; good fields were written.
	require.Equal(t, byte(1), serv.Coils[0])
	require.Equal(t, byte(1), serv.Coils[1])
	require.Equal(t, uint16(0xAAAA), serv.HoldingRegisters[0])
	require.Equal(t, uint16(0xBBBB), serv.HoldingRegisters[1])
	require.Equal(t, uint16(0xCCCC), serv.HoldingRegisters[2])
	require.Equal(t, uint16(123), serv.HoldingRegisters[3])
}

func TestClampingTruncationAnd64BitPrecisionOnServer(t *testing.T) {
	t.Parallel()

	serv, addr := startTestServer(t)

	plugin := &Modbus{
		SlaveID: 1,
		Log:     testutil.Logger{Quiet: true},
		ConnectionConfig: common.ConnectionConfig{
			Controller: "tcp://" + addr,
			Timeout:    config.Duration(2 * time.Second),
		},
		HoldingRegisters: []registerDefinition{
			{Name: "trunc_pos", ByteOrder: "AB", DataType: "INT16", Address: []uint16{0}},
			{Name: "trunc_neg", ByteOrder: "AB", DataType: "INT16", Address: []uint16{1}},
			{Name: "clamp_u16_hi", ByteOrder: "AB", DataType: "UINT16", Address: []uint16{2}},
			{Name: "clamp_u16_lo", ByteOrder: "AB", DataType: "UINT16", Address: []uint16{3}},
			{Name: "clamp_i16_hi", ByteOrder: "AB", DataType: "INT16", Address: []uint16{4}},
			{Name: "clamp_i16_lo", ByteOrder: "AB", DataType: "INT16", Address: []uint16{5}},
			{Name: "clamp_f16_hi", ByteOrder: "AB", DataType: "FLOAT16-IEEE", Address: []uint16{6}},
			{Name: "clamp_f32_lo", ByteOrder: "ABCD", DataType: "FLOAT32-IEEE", Address: []uint16{7, 8}},
			{Name: "exact_i64", ByteOrder: "ABCDEFGH", DataType: "INT64", Address: []uint16{10, 11, 12, 13}},
			{Name: "exact_u64", ByteOrder: "GHEFCDAB", DataType: "UINT64", Address: []uint16{14, 15, 16, 17}},
			{Name: "clamp_i64_from_u64", ByteOrder: "ABCDEFGH", DataType: "INT64", Address: []uint16{18, 19, 20, 21}},
			{Name: "str_pad_ba", ByteOrder: "BA", DataType: "STRING", Address: []uint16{22, 23, 24}},
			{Name: "str_trunc_ab", ByteOrder: "AB", DataType: "STRING", Address: []uint16{25, 26}},
		},
	}

	require.NoError(t, plugin.Init())
	require.NoError(t, plugin.Connect())
	t.Cleanup(func() { _ = plugin.Close() })

	const (
		exactI64 = int64(math.MaxInt64 - 1)   // 0x7FFFFFFFFFFFFFFE
		exactU64 = uint64(math.MaxUint64 - 1) // 0xFFFFFFFFFFFFFFFE
	)

	m := metric.New("m", nil, map[string]any{
		"trunc_pos":          float64(23.9),
		"trunc_neg":          float64(-23.9),
		"clamp_u16_hi":       int64(70000),
		"clamp_u16_lo":       int64(-5),
		"clamp_i16_hi":       int64(40000),
		"clamp_i16_lo":       int64(-40000),
		"clamp_f16_hi":       float64(1e300),
		"clamp_f32_lo":       float64(-1e300),
		"exact_i64":          exactI64,
		"exact_u64":          exactU64,
		"clamp_i64_from_u64": uint64(math.MaxUint64),
		"str_pad_ba":         "ABC",
		"str_trunc_ab":       "ABCDEFGH",
	}, time.Unix(0, 0))

	require.NoError(t, plugin.Write([]telegraf.Metric{m}))

	require.Equal(t, uint16(23), serv.HoldingRegisters[0])
	require.Equal(t, uint16(0xFFE9), serv.HoldingRegisters[1]) // int16(-23)
	require.Equal(t, uint16(65535), serv.HoldingRegisters[2])
	require.Equal(t, uint16(0), serv.HoldingRegisters[3])
	require.Equal(t, uint16(32767), serv.HoldingRegisters[4])
	require.Equal(t, uint16(0x8000), serv.HoldingRegisters[5]) // int16(-32768)
	require.Equal(t, uint16(0x7BFF), serv.HoldingRegisters[6]) // +65504 in IEEE-754 binary16

	f32Bits := math.Float32bits(-math.MaxFloat32)
	require.Equal(t, uint16(f32Bits>>16), serv.HoldingRegisters[7])
	require.Equal(t, uint16(f32Bits), serv.HoldingRegisters[8])

	// MaxInt64 - 1 = 0x7FFF_FFFF_FFFF_FFFE in ABCDEFGH
	require.Equal(t, []uint16{0x7FFF, 0xFFFF, 0xFFFF, 0xFFFE}, serv.HoldingRegisters[10:14])
	// MaxUint64 - 1 = 0xFFFF_FFFF_FFFF_FFFE in GHEFCDAB -> word-reversed [0xFFFE, 0xFFFF, 0xFFFF, 0xFFFF]
	require.Equal(t, []uint16{0xFFFE, 0xFFFF, 0xFFFF, 0xFFFF}, serv.HoldingRegisters[14:18])
	// MaxUint64 clamped to MaxInt64 = 0x7FFF_FFFF_FFFF_FFFF
	require.Equal(t, []uint16{0x7FFF, 0xFFFF, 0xFFFF, 0xFFFF}, serv.HoldingRegisters[18:22])

	// "ABC" padded to 6 bytes ["A","B","C",0,0,0] in BA -> ['B','A', 0,'C', 0,0]
	require.Equal(t, []uint16{0x4241, 0x0043, 0x0000}, serv.HoldingRegisters[22:25])
	// "ABCDEFGH" truncated to 4 bytes "ABCD" in AB -> ['A','B', 'C','D']
	require.Equal(t, []uint16{0x4142, 0x4344}, serv.HoldingRegisters[25:27])
}

func TestBusyRetries(t *testing.T) {
	t.Parallel()

	t.Run("recovers within busy_retries", func(t *testing.T) {
		t.Parallel()
		serv, addr := startTestServer(t)

		var attempts atomic.Int32
		serv.RegisterFunctionHandler(6, func(s *mbserver.Server, f mbserver.Framer) ([]byte, *mbserver.Exception) {
			if attempts.Add(1) <= 2 {
				return nil, &mbserver.SlaveDeviceBusy
			}
			return mbserver.WriteHoldingRegister(s, f)
		})

		plugin := &Modbus{
			SlaveID: 1,
			Log:     testutil.Logger{Quiet: true},
			ConnectionConfig: common.ConnectionConfig{
				Controller:      "tcp://" + addr,
				Timeout:         config.Duration(2 * time.Second),
				Retries:         2,
				RetriesWaitTime: config.Duration(time.Millisecond),
			},
			HoldingRegisters: []registerDefinition{
				{Name: "sp", ByteOrder: "AB", DataType: "UINT16", Address: []uint16{0}},
			},
		}
		require.NoError(t, plugin.Init())
		require.NoError(t, plugin.Connect())
		t.Cleanup(func() { _ = plugin.Close() })

		m := metric.New("m", nil, map[string]any{"sp": int64(555)}, time.Unix(0, 0))
		require.NoError(t, plugin.Write([]telegraf.Metric{m}))
		require.Equal(t, int32(3), attempts.Load())
		require.Equal(t, uint16(555), serv.HoldingRegisters[0])
	})

	t.Run("returns error when busy_retries exhausted without dropping connection", func(t *testing.T) {
		t.Parallel()
		serv, addr := startTestServer(t)

		var attempts atomic.Int32
		var busy atomic.Bool
		busy.Store(true)
		serv.RegisterFunctionHandler(6, func(s *mbserver.Server, f mbserver.Framer) ([]byte, *mbserver.Exception) {
			attempts.Add(1)
			if busy.Load() {
				return nil, &mbserver.SlaveDeviceBusy
			}
			return mbserver.WriteHoldingRegister(s, f)
		})

		plugin := &Modbus{
			SlaveID: 1,
			Log:     testutil.Logger{Quiet: true},
			ConnectionConfig: common.ConnectionConfig{
				Controller:      "tcp://" + addr,
				Timeout:         config.Duration(2 * time.Second),
				Retries:         2,
				RetriesWaitTime: config.Duration(time.Millisecond),
			},
			HoldingRegisters: []registerDefinition{
				{Name: "sp", ByteOrder: "AB", DataType: "UINT16", Address: []uint16{0}},
			},
		}
		require.NoError(t, plugin.Init())
		require.NoError(t, plugin.Connect())
		t.Cleanup(func() { _ = plugin.Close() })

		m := metric.New("m", nil, map[string]any{"sp": int64(777)}, time.Unix(0, 0))
		err := plugin.Write([]telegraf.Metric{m})
		require.ErrorContains(t, err, "server device busy")
		require.Equal(t, int32(3), attempts.Load())
		require.True(t, plugin.isConnected)

		// Once device clears busy state, Telegraf's batch retry succeeds.
		busy.Store(false)
		require.NoError(t, plugin.Write([]telegraf.Metric{m}))
		require.Equal(t, uint16(777), serv.HoldingRegisters[0])
	})

	t.Run("non-busy modbus exception does not busy-retry", func(t *testing.T) {
		t.Parallel()
		serv, addr := startTestServer(t)

		var attempts atomic.Int32
		serv.RegisterFunctionHandler(6, func(*mbserver.Server, mbserver.Framer) ([]byte, *mbserver.Exception) {
			attempts.Add(1)
			return nil, &mbserver.IllegalDataAddress
		})

		plugin := &Modbus{
			SlaveID: 1,
			Log:     testutil.Logger{Quiet: true},
			ConnectionConfig: common.ConnectionConfig{
				Controller:      "tcp://" + addr,
				Timeout:         config.Duration(2 * time.Second),
				Retries:         3,
				RetriesWaitTime: config.Duration(time.Millisecond),
			},
			HoldingRegisters: []registerDefinition{
				{Name: "sp", ByteOrder: "AB", DataType: "UINT16", Address: []uint16{0}},
			},
		}
		require.NoError(t, plugin.Init())
		require.NoError(t, plugin.Connect())
		t.Cleanup(func() { _ = plugin.Close() })

		m := metric.New("m", nil, map[string]any{"sp": int64(1)}, time.Unix(0, 0))
		err := plugin.Write([]telegraf.Metric{m})
		require.ErrorContains(t, err, "illegal data address")
		require.Equal(t, int32(1), attempts.Load())
	})
}

func TestTransportFailureAndReconnect(t *testing.T) {
	t.Parallel()

	serv, backendAddr := startTestServer(t)
	proxy := newTCPProxy(t, backendAddr)

	plugin := &Modbus{
		SlaveID: 1,
		Log:     testutil.Logger{Quiet: true},
		ConnectionConfig: common.ConnectionConfig{
			Controller: "tcp://" + proxy.addr(),
			Timeout:    config.Duration(time.Second),
		},
		HoldingRegisters: []registerDefinition{
			{Name: "val", ByteOrder: "AB", DataType: "UINT16", Address: []uint16{0}},
		},
	}

	require.NoError(t, plugin.Init())
	require.NoError(t, plugin.Connect())
	t.Cleanup(func() { _ = plugin.Close() })

	// 1. Initial write succeeds.
	m1 := metric.New("m", nil, map[string]any{"val": int64(11)}, time.Unix(0, 0))
	require.NoError(t, plugin.Write([]telegraf.Metric{m1}))
	require.Equal(t, uint16(11), serv.HoldingRegisters[0])

	// 2. Drop active TCP connection while listener stays up:
	// Write fails on broken socket, reconnects immediately, and returns error for retry.
	proxy.dropActiveConns()
	m2 := metric.New("m", nil, map[string]any{"val": int64(22)}, time.Unix(1, 0))
	require.Error(t, plugin.Write([]telegraf.Metric{m2}))
	require.True(t, plugin.isConnected)

	// Retry of m2 succeeds on the reconnected socket.
	require.NoError(t, plugin.Write([]telegraf.Metric{m2}))
	require.Equal(t, uint16(22), serv.HoldingRegisters[0])

	// 3. Full server outage (listener closed + active sockets dropped):
	// Write fails and reconnect also fails, leaving plugin disconnected.
	proxy.stop()
	m3 := metric.New("m", nil, map[string]any{"val": int64(33)}, time.Unix(2, 0))
	require.Error(t, plugin.Write([]telegraf.Metric{m3}))
	require.False(t, plugin.isConnected)

	// While still down, subsequent Write fails on lazy connect.
	require.ErrorContains(t, plugin.Write([]telegraf.Metric{m3}), "connecting to")
	require.False(t, plugin.isConnected)

	// 4. Bring server back on the same address: next Write lazily reconnects and succeeds.
	proxy.restart(t)
	require.NoError(t, plugin.Write([]telegraf.Metric{m3}))
	require.True(t, plugin.isConnected)
	require.Equal(t, uint16(33), serv.HoldingRegisters[0])
}

func TestRoundTripWithInputPlugin(t *testing.T) {
	t.Parallel()

	serv, addr := startTestServer(t)
	_ = serv

	tomlCfg := fmt.Sprintf(`
[[outputs.modbus]]
  name = "RoundTrip"
  slave_id = 1
  timeout = "2s"
  controller = "tcp://%s"

  coils = [
    { name = "coil_true",  data_type = "BOOL", address = [0] },
    { name = "coil_false", address = [1] },
  ]

  holding_registers = [
    { name = "i16_ab", byte_order = "AB", data_type = "INT16",  address = [0] },
    { name = "i16_ba", byte_order = "BA", data_type = "INT16",  address = [1] },
    { name = "u16_ab", byte_order = "AB", data_type = "UINT16", address = [2] },
    { name = "u16_ba", byte_order = "BA", data_type = "UINT16", address = [3] },

    { name = "i32_abcd", byte_order = "ABCD", data_type = "INT32", address = [4, 5] },
    { name = "i32_dcba", byte_order = "DCBA", data_type = "INT32", address = [6, 7] },
    { name = "i32_badc", byte_order = "BADC", data_type = "INT32", address = [8, 9] },
    { name = "i32_cdab", byte_order = "CDAB", data_type = "INT32", address = [10, 11] },

    { name = "u32_abcd", byte_order = "ABCD", data_type = "UINT32", address = [12, 13] },
    { name = "u32_dcba", byte_order = "DCBA", data_type = "UINT32", address = [14, 15] },
    { name = "u32_badc", byte_order = "BADC", data_type = "UINT32", address = [16, 17] },
    { name = "u32_cdab", byte_order = "CDAB", data_type = "UINT32", address = [18, 19] },

    { name = "i64_abcdefgh", byte_order = "ABCDEFGH", data_type = "INT64", address = [20, 21, 22, 23] },
    { name = "i64_hgfedcba", byte_order = "HGFEDCBA", data_type = "INT64", address = [24, 25, 26, 27] },
    { name = "i64_badcfehg", byte_order = "BADCFEHG", data_type = "INT64", address = [28, 29, 30, 31] },
    { name = "i64_ghefcdab", byte_order = "GHEFCDAB", data_type = "INT64", address = [32, 33, 34, 35] },

    { name = "u64_abcdefgh", byte_order = "ABCDEFGH", data_type = "UINT64", address = [36, 37, 38, 39] },
    { name = "u64_hgfedcba", byte_order = "HGFEDCBA", data_type = "UINT64", address = [40, 41, 42, 43] },
    { name = "u64_badcfehg", byte_order = "BADCFEHG", data_type = "UINT64", address = [44, 45, 46, 47] },
    { name = "u64_ghefcdab", byte_order = "GHEFCDAB", data_type = "UINT64", address = [48, 49, 50, 51] },

    { name = "f16_ab", byte_order = "AB", data_type = "FLOAT16-IEEE", address = [52] },
    { name = "f16_ba", byte_order = "BA", data_type = "FLOAT16-IEEE", address = [53] },

    { name = "f32_abcd", byte_order = "ABCD", data_type = "FLOAT32-IEEE", address = [54, 55] },
    { name = "f32_dcba", byte_order = "DCBA", data_type = "FLOAT32-IEEE", address = [56, 57] },
    { name = "f32_badc", byte_order = "BADC", data_type = "FLOAT32-IEEE", address = [58, 59] },
    { name = "f32_cdab", byte_order = "CDAB", data_type = "FLOAT32-IEEE", address = [60, 61] },

    { name = "f64_abcdefgh", byte_order = "ABCDEFGH", data_type = "FLOAT64-IEEE", address = [62, 63, 64, 65] },
    { name = "f64_hgfedcba", byte_order = "HGFEDCBA", data_type = "FLOAT64-IEEE", address = [66, 67, 68, 69] },
    { name = "f64_badcfehg", byte_order = "BADCFEHG", data_type = "FLOAT64-IEEE", address = [70, 71, 72, 73] },
    { name = "f64_ghefcdab", byte_order = "GHEFCDAB", data_type = "FLOAT64-IEEE", address = [74, 75, 76, 77] },

    { name = "str_ab", byte_order = "AB", data_type = "STRING", address = [78, 79, 80, 81, 82, 83, 84] },
    { name = "str_ba", byte_order = "BA", data_type = "STRING", address = [85, 86, 87, 88, 89, 90, 91] },
  ]

[[inputs.modbus]]
  name = "RoundTrip"
  slave_id = 1
  timeout = "2s"
  controller = "tcp://%s"
  configuration_type = "register"

  coils = [
    { name = "coil_true",  data_type = "BOOL", address = [0] },
    { name = "coil_false", data_type = "BOOL", address = [1] },
  ]

  holding_registers = [
    { name = "i16_ab", byte_order = "AB", data_type = "INT16",  scale = 1.0, address = [0] },
    { name = "i16_ba", byte_order = "BA", data_type = "INT16",  scale = 1.0, address = [1] },
    { name = "u16_ab", byte_order = "AB", data_type = "UINT16", scale = 1.0, address = [2] },
    { name = "u16_ba", byte_order = "BA", data_type = "UINT16", scale = 1.0, address = [3] },

    { name = "i32_abcd", byte_order = "ABCD", data_type = "INT32", scale = 1.0, address = [4, 5] },
    { name = "i32_dcba", byte_order = "DCBA", data_type = "INT32", scale = 1.0, address = [6, 7] },
    { name = "i32_badc", byte_order = "BADC", data_type = "INT32", scale = 1.0, address = [8, 9] },
    { name = "i32_cdab", byte_order = "CDAB", data_type = "INT32", scale = 1.0, address = [10, 11] },

    { name = "u32_abcd", byte_order = "ABCD", data_type = "UINT32", scale = 1.0, address = [12, 13] },
    { name = "u32_dcba", byte_order = "DCBA", data_type = "UINT32", scale = 1.0, address = [14, 15] },
    { name = "u32_badc", byte_order = "BADC", data_type = "UINT32", scale = 1.0, address = [16, 17] },
    { name = "u32_cdab", byte_order = "CDAB", data_type = "UINT32", scale = 1.0, address = [18, 19] },

    { name = "i64_abcdefgh", byte_order = "ABCDEFGH", data_type = "INT64", scale = 1.0, address = [20, 21, 22, 23] },
    { name = "i64_hgfedcba", byte_order = "HGFEDCBA", data_type = "INT64", scale = 1.0, address = [24, 25, 26, 27] },
    { name = "i64_badcfehg", byte_order = "BADCFEHG", data_type = "INT64", scale = 1.0, address = [28, 29, 30, 31] },
    { name = "i64_ghefcdab", byte_order = "GHEFCDAB", data_type = "INT64", scale = 1.0, address = [32, 33, 34, 35] },

    { name = "u64_abcdefgh", byte_order = "ABCDEFGH", data_type = "UINT64", scale = 1.0, address = [36, 37, 38, 39] },
    { name = "u64_hgfedcba", byte_order = "HGFEDCBA", data_type = "UINT64", scale = 1.0, address = [40, 41, 42, 43] },
    { name = "u64_badcfehg", byte_order = "BADCFEHG", data_type = "UINT64", scale = 1.0, address = [44, 45, 46, 47] },
    { name = "u64_ghefcdab", byte_order = "GHEFCDAB", data_type = "UINT64", scale = 1.0, address = [48, 49, 50, 51] },

    { name = "f16_ab", byte_order = "AB", data_type = "FLOAT16-IEEE", scale = 1.0, address = [52] },
    { name = "f16_ba", byte_order = "BA", data_type = "FLOAT16-IEEE", scale = 1.0, address = [53] },

    { name = "f32_abcd", byte_order = "ABCD", data_type = "FLOAT32-IEEE", scale = 1.0, address = [54, 55] },
    { name = "f32_dcba", byte_order = "DCBA", data_type = "FLOAT32-IEEE", scale = 1.0, address = [56, 57] },
    { name = "f32_badc", byte_order = "BADC", data_type = "FLOAT32-IEEE", scale = 1.0, address = [58, 59] },
    { name = "f32_cdab", byte_order = "CDAB", data_type = "FLOAT32-IEEE", scale = 1.0, address = [60, 61] },

    { name = "f64_abcdefgh", byte_order = "ABCDEFGH", data_type = "FLOAT64-IEEE", scale = 1.0, address = [62, 63, 64, 65] },
    { name = "f64_hgfedcba", byte_order = "HGFEDCBA", data_type = "FLOAT64-IEEE", scale = 1.0, address = [66, 67, 68, 69] },
    { name = "f64_badcfehg", byte_order = "BADCFEHG", data_type = "FLOAT64-IEEE", scale = 1.0, address = [70, 71, 72, 73] },
    { name = "f64_ghefcdab", byte_order = "GHEFCDAB", data_type = "FLOAT64-IEEE", scale = 1.0, address = [74, 75, 76, 77] },

    { name = "str_ab", byte_order = "AB", data_type = "STRING", address = [78, 79, 80, 81, 82, 83, 84] },
    { name = "str_ba", byte_order = "BA", data_type = "STRING", address = [85, 86, 87, 88, 89, 90, 91] },
  ]
`, addr, addr)

	// Pre-set coil 1 to 1 so writing false proves coil clearing in round-trip.
	serv.Coils[1] = 1

	cfg := config.NewConfig()
	require.NoError(t, cfg.LoadConfigData([]byte(tomlCfg), config.EmptySourcePath))
	require.Len(t, cfg.Outputs, 1)
	require.Len(t, cfg.Inputs, 1)

	outRun := cfg.Outputs[0]
	inRun := cfg.Inputs[0]
	require.NoError(t, outRun.Init())
	require.NoError(t, inRun.Init())
	require.NoError(t, outRun.Output.Connect())
	t.Cleanup(func() { _ = outRun.Output.Close() })

	holdingFields := map[string]any{
		"i16_ab": int64(-21555),
		"i16_ba": int64(-12885),
		"u16_ab": uint64(43981),
		"u16_ba": uint64(52651),

		"i32_abcd": int64(-1430532899),
		"i32_dcba": int64(-573785174),
		"i32_badc": int64(-1146430004),
		"i32_cdab": int64(-857888069),

		"u32_abcd": uint64(2864434397),
		"u32_dcba": uint64(3721182122),
		"u32_badc": uint64(3148537292),
		"u32_cdab": uint64(3437079227),

		"i64_abcdefgh": int64(1099511671757),
		"i64_hgfedcba": int64(-1387387292028),
		"i64_badcfehg": int64(-1387387292028),
		"i64_ghefcdab": int64(-1387387292028),

		"u64_abcdefgh": uint64(1099511671757),
		"u64_hgfedcba": uint64(2251799813685245),
		"u64_badcfehg": uint64(2251799813685245),
		"u64_ghefcdab": uint64(2251799813685245),

		"f16_ab": float64(-0.509765625),
		"f16_ba": float64(-0.509765625),

		"f32_abcd": float64(float32(123.375)),
		"f32_dcba": float64(float32(-45.25)),
		"f32_badc": float64(float32(0.0625)),
		"f32_cdab": float64(float32(-1024.5)),

		"f64_abcdefgh": float64(-0.02774907295123737),
		"f64_hgfedcba": float64(-0.02774907295123737),
		"f64_badcfehg": float64(-0.02774907295123737),
		"f64_ghefcdab": float64(-0.02774907295123737),

		"str_ab": "Modbus String",
		"str_ba": "Modbus String",
	}

	writeFields := make(map[string]any, len(holdingFields)+2)
	for k, v := range holdingFields {
		writeFields[k] = v
	}
	writeFields["coil_true"] = true
	writeFields["coil_false"] = false

	m := metric.New("setpoints", nil, writeFields, time.Unix(0, 0))
	require.NoError(t, outRun.Output.Write([]telegraf.Metric{m}))

	var acc testutil.Accumulator
	require.NoError(t, inRun.Input.Gather(&acc))
	require.Empty(t, acc.Errors)

	expected := []telegraf.Metric{
		metric.New(
			"modbus",
			map[string]string{"name": "RoundTrip", "slave_id": "1", "type": "coil"},
			map[string]any{"coil_true": true, "coil_false": false},
			time.Unix(0, 0),
		),
		metric.New(
			"modbus",
			map[string]string{"name": "RoundTrip", "slave_id": "1", "type": "holding_register"},
			holdingFields,
			time.Unix(0, 0),
		),
	}
	testutil.RequireMetricsEqual(t, expected, acc.GetTelegrafMetrics(), testutil.IgnoreTime(), testutil.SortMetrics())

	// Also verify big-endian wire encoding helper consistency on register 0 (-21555 == 0xABCD).
	var wantReg0 [2]byte
	i16 := int16(-21555)
	binary.BigEndian.PutUint16(wantReg0[:], uint16(i16))
	require.Equal(t, binary.BigEndian.Uint16(wantReg0[:]), serv.HoldingRegisters[0])
}

func makeRange(start uint16, count int) []uint16 {
	out := make([]uint16, count)
	for i := range count {
		out[i] = start + uint16(i)
	}
	return out
}

func startTestServer(t *testing.T) (*mbserver.Server, string) {
	t.Helper()
	for range 10 {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		addr := ln.Addr().String()
		require.NoError(t, ln.Close())

		serv := mbserver.NewServer()
		if err := serv.ListenTCP(addr); err == nil {
			t.Cleanup(serv.Close)
			return serv, addr
		}
		serv.Close()
	}
	t.Fatal("failed to allocate free TCP port for mbserver")
	return nil, ""
}

type tcpProxy struct {
	target    string
	listenAdr string

	mu    sync.Mutex
	ln    net.Listener
	conns map[net.Conn]struct{}
	wg    sync.WaitGroup
}

func newTCPProxy(t *testing.T, target string) *tcpProxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	p := &tcpProxy{
		target:    target,
		listenAdr: ln.Addr().String(),
		ln:        ln,
		conns:     make(map[net.Conn]struct{}),
	}
	p.startAccept(ln)
	t.Cleanup(p.stop)
	return p
}

func (p *tcpProxy) addr() string {
	return p.listenAdr
}

func (p *tcpProxy) startAccept(ln net.Listener) {
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		for {
			cConn, err := ln.Accept()
			if err != nil {
				return
			}
			sConn, err := net.Dial("tcp", p.target)
			if err != nil {
				_ = cConn.Close()
				continue
			}

			p.mu.Lock()
			p.conns[cConn] = struct{}{}
			p.conns[sConn] = struct{}{}
			p.mu.Unlock()

			p.wg.Add(2)
			go p.pipe(cConn, sConn)
			go p.pipe(sConn, cConn)
		}
	}()
}

func (p *tcpProxy) pipe(dst, src net.Conn) {
	defer p.wg.Done()
	_, _ = io.Copy(dst, src)
	_ = dst.Close()
	_ = src.Close()
	p.mu.Lock()
	delete(p.conns, dst)
	delete(p.conns, src)
	p.mu.Unlock()
}

func (p *tcpProxy) dropActiveConns() {
	p.mu.Lock()
	for c := range p.conns {
		_ = c.Close()
	}
	p.mu.Unlock()
}

func (p *tcpProxy) stop() {
	p.mu.Lock()
	ln := p.ln
	p.ln = nil
	if ln != nil {
		_ = ln.Close()
	}
	for c := range p.conns {
		_ = c.Close()
	}
	p.mu.Unlock()
	p.wg.Wait()
}

func (p *tcpProxy) restart(t *testing.T) {
	t.Helper()
	ln, err := net.Listen("tcp", p.listenAdr)
	require.NoError(t, err)
	p.mu.Lock()
	p.ln = ln
	p.mu.Unlock()
	p.startAccept(ln)
}
