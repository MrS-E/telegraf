//go:generate ../../../tools/readme_config_includer/generator
package modbus

import (
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"

	mb "github.com/grid-x/modbus"

	"github.com/influxdata/telegraf"
	"github.com/influxdata/telegraf/config"
	common "github.com/influxdata/telegraf/plugins/common/modbus"
	"github.com/influxdata/telegraf/plugins/outputs"
)

//go:embed sample.conf
var sampleConfig string

type coilDefinition struct {
	Name     string   `toml:"name"`
	DataType string   `toml:"data_type"`
	Address  []uint16 `toml:"address"`
}

type registerDefinition struct {
	Name      string   `toml:"name"`
	ByteOrder string   `toml:"byte_order"`
	DataType  string   `toml:"data_type"`
	Address   []uint16 `toml:"address"`
}

type coilTarget struct {
	name    string
	address uint16
}

type registerTarget struct {
	name     string
	address  uint16
	quantity uint16
	encode   fieldEncoderFunc
}

type Modbus struct {
	Name             string               `toml:"name"`
	SlaveID          byte                 `toml:"slave_id"`
	Coils            []coilDefinition     `toml:"coils"`
	HoldingRegisters []registerDefinition `toml:"holding_registers"`
	Log              telegraf.Logger      `toml:"-"`

	common.ConnectionConfig

	handler     mb.ClientHandler
	client      mb.Client
	isConnected bool
	coilTargets []coilTarget
	regTargets  []registerTarget
}

func (*Modbus) SampleConfig() string {
	return sampleConfig
}

func (m *Modbus) Init() error {
	if m.Timeout < 0 {
		return errors.New("timeout cannot be negative")
	}
	if m.Retries < 0 {
		return errors.New("busy_retries cannot be negative")
	}
	if m.RetriesWaitTime < 0 {
		return errors.New("busy_retries_wait cannot be negative")
	}
	if len(m.Coils) == 0 && len(m.HoldingRegisters) == 0 {
		return errors.New("neither coils nor holding_registers configured")
	}

	seenCoils := make(map[string]struct{}, len(m.Coils))
	m.coilTargets = make([]coilTarget, 0, len(m.Coils))
	for _, c := range m.Coils {
		if c.Name == "" {
			return errors.New("empty field name in coils")
		}
		if _, exists := seenCoils[c.Name]; exists {
			return fmt.Errorf("duplicate coil field %q", c.Name)
		}
		seenCoils[c.Name] = struct{}{}

		if c.DataType != "" && c.DataType != "BOOL" {
			return fmt.Errorf("coil %q: unsupported data_type %q", c.Name, c.DataType)
		}
		if len(c.Address) != 1 {
			return fmt.Errorf("coil %q requires 1 address, got %d", c.Name, len(c.Address))
		}
		m.coilTargets = append(m.coilTargets, coilTarget{
			name:    c.Name,
			address: c.Address[0],
		})
	}

	seenRegs := make(map[string]struct{}, len(m.HoldingRegisters))
	m.regTargets = make([]registerTarget, 0, len(m.HoldingRegisters))
	for _, r := range m.HoldingRegisters {
		if r.Name == "" {
			return errors.New("empty field name in holding_registers")
		}
		if _, exists := seenRegs[r.Name]; exists {
			return fmt.Errorf("duplicate holding_register field %q", r.Name)
		}
		seenRegs[r.Name] = struct{}{}

		if err := validateAddresses(r.Address); err != nil {
			return fmt.Errorf("holding_register %q: %w", r.Name, err)
		}
		enc, err := newRegisterEncoder(r.DataType, r.ByteOrder, len(r.Address))
		if err != nil {
			return fmt.Errorf("holding_register %q: %w", r.Name, err)
		}
		m.regTargets = append(m.regTargets, registerTarget{
			name:     r.Name,
			address:  r.Address[0],
			quantity: uint16(len(r.Address)),
			encode:   enc,
		})
	}

	handler, err := m.ConnectionConfig.NewHandler(m.Name, m.Log, false)
	if err != nil {
		return fmt.Errorf("initializing client failed for controller %q: %w", m.Controller, err)
	}
	handler.SetSlave(m.SlaveID)
	m.handler = handler
	m.client = mb.NewClient(m.handler)
	m.isConnected = false
	return nil
}

func (m *Modbus) Connect() error {
	return m.connectWithContext(context.Background())
}

func (m *Modbus) Close() error {
	if m.handler == nil {
		return nil
	}
	err := m.handler.Close()
	m.isConnected = false
	return err
}

func (m *Modbus) Write(metrics []telegraf.Metric) error {
	if len(metrics) == 0 {
		return nil
	}

	ctx := context.Background()
	if !m.isConnected {
		if err := m.connectWithContext(ctx); err != nil {
			return fmt.Errorf("connecting to %q failed: %w", m.Controller, err)
		}
	}
	m.handler.SetSlave(m.SlaveID)

	for _, metric := range metrics {
		for _, target := range m.coilTargets {
			raw, ok := metric.GetField(target.name)
			if !ok {
				continue
			}
			val, err := encodeCoil(raw)
			if err != nil {
				m.logErrorf("Skipping coil %q: %v", target.name, err)
				continue
			}
			if err := m.executeWrite(func() error {
				_, werr := m.client.WriteSingleCoil(ctx, target.address, val)
				return werr
			}); err != nil {
				return m.handleWriteError(ctx, target.name, err)
			}
		}

		for _, target := range m.regTargets {
			raw, ok := metric.GetField(target.name)
			if !ok {
				continue
			}
			payload, err := target.encode(raw)
			if err != nil {
				m.logErrorf("Skipping holding_register %q: %v", target.name, err)
				continue
			}
			if err := m.executeWrite(func() error {
				if target.quantity == 1 {
					_, werr := m.client.WriteSingleRegister(ctx, target.address, binary.BigEndian.Uint16(payload))
					return werr
				}
				_, werr := m.client.WriteMultipleRegisters(ctx, target.address, target.quantity, payload)
				return werr
			}); err != nil {
				return m.handleWriteError(ctx, target.name, err)
			}
		}
	}

	return nil
}

func (m *Modbus) connectWithContext(ctx context.Context) error {
	err := m.handler.Connect(ctx)
	m.isConnected = err == nil
	return err
}

func (m *Modbus) executeWrite(fn func() error) error {
	return common.ExecuteWithRetry(m.Retries, time.Duration(m.RetriesWaitTime), m.Controller, m.Log, fn)
}

func (m *Modbus) handleWriteError(ctx context.Context, field string, err error) error {
	if !common.IsDeviceBusyError(err) {
		if m.Log != nil {
			m.Log.Debugf("Reconnecting to %s...", m.Controller)
		}
		_ = m.Close()
		if cerr := m.connectWithContext(ctx); cerr != nil && m.Log != nil {
			m.Log.Debugf("Reconnecting to %s failed: %v", m.Controller, cerr)
		}
	}
	return fmt.Errorf("writing %q to %q failed: %w", field, m.Controller, err)
}

func (m *Modbus) logErrorf(format string, args ...any) {
	if m.Log != nil {
		m.Log.Errorf(format, args...)
	}
}

func validateAddresses(addrs []uint16) error {
	if len(addrs) == 0 {
		return errors.New("address list cannot be empty")
	}
	base := uint32(addrs[0])
	for i, addr := range addrs[1:] {
		want := base + uint32(i+1)
		if want > math.MaxUint16 {
			return errors.New("address range overflows uint16")
		}
		if uint32(addr) != want {
			return errors.New("addresses must be consecutive")
		}
	}
	return nil
}

func init() {
	outputs.Add("modbus", func() telegraf.Output {
		return &Modbus{
			ConnectionConfig: common.ConnectionConfig{
				Timeout: config.Duration(time.Second),
			},
		}
	})
}
