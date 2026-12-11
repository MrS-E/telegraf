package modbus

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"time"

	mb "github.com/grid-x/modbus"

	"github.com/influxdata/telegraf"
	"github.com/influxdata/telegraf/config"
)

// RS485Config holds RS485 serial line settings according to github.com/grid-x/serial.
type RS485Config struct {
	DelayRtsBeforeSend config.Duration `toml:"delay_rts_before_send"`
	DelayRtsAfterSend  config.Duration `toml:"delay_rts_after_send"`
	RtsHighDuringSend  bool            `toml:"rts_high_during_send"`
	RtsHighAfterSend   bool            `toml:"rts_high_after_send"`
	RxDuringTx         bool            `toml:"rx_during_tx"`
}

// ConnectionConfig holds shared Modbus transport and retry settings.
type ConnectionConfig struct {
	Controller       string          `toml:"controller"`
	TransmissionMode string          `toml:"transmission_mode"`
	BaudRate         int             `toml:"baud_rate"`
	DataBits         int             `toml:"data_bits"`
	Parity           string          `toml:"parity"`
	StopBits         int             `toml:"stop_bits"`
	RS485            *RS485Config    `toml:"rs485"`
	Timeout          config.Duration `toml:"timeout"`
	Retries          int             `toml:"busy_retries"`
	RetriesWaitTime  config.Duration `toml:"busy_retries_wait"`
}

type traceLogger struct {
	log telegraf.Logger
}

func (l traceLogger) Printf(format string, v ...any) {
	l.log.Tracef(format, v...)
}

// NewHandler creates a Modbus client handler configured for TCP or serial transport.
func (c *ConnectionConfig) NewHandler(deviceName string, log telegraf.Logger, forceTrace bool) (mb.ClientHandler, error) {
	u, err := url.Parse(c.Controller)
	if err != nil {
		return nil, err
	}

	var tracelog mb.Logger
	if log != nil && (log.Level().Includes(telegraf.Trace) || forceTrace) {
		tracelog = traceLogger{log: log}
	}

	switch u.Scheme {
	case "tcp":
		host, port, err := net.SplitHostPort(u.Host)
		if err != nil {
			return nil, err
		}
		addr := net.JoinHostPort(host, port)
		switch c.TransmissionMode {
		case "", "auto", "TCP":
			handler := mb.NewTCPClientHandler(addr)
			handler.Timeout = time.Duration(c.Timeout)
			handler.Dial = (&net.Dialer{Timeout: handler.Timeout}).DialContext
			handler.Logger = tracelog
			return handler, nil
		case "RTUoverTCP":
			handler := mb.NewRTUOverTCPClientHandler(addr)
			handler.Timeout = time.Duration(c.Timeout)
			handler.Dial = (&net.Dialer{Timeout: handler.Timeout}).DialContext
			handler.Logger = tracelog
			return handler, nil
		case "ASCIIoverTCP":
			handler := mb.NewASCIIOverTCPClientHandler(addr)
			handler.Timeout = time.Duration(c.Timeout)
			handler.Dial = (&net.Dialer{Timeout: handler.Timeout}).DialContext
			handler.Logger = tracelog
			return handler, nil
		default:
			return nil, fmt.Errorf("invalid transmission mode %q for %q on device %q", c.TransmissionMode, u.Scheme, deviceName)
		}
	case "", "file":
		path := filepath.Join(u.Host, u.Path)
		if path == "" {
			return nil, fmt.Errorf("invalid path for controller %q", c.Controller)
		}
		switch c.TransmissionMode {
		case "", "auto", "RTU":
			handler := mb.NewRTUClientHandler(path)
			handler.Timeout = time.Duration(c.Timeout)
			handler.BaudRate = c.BaudRate
			handler.DataBits = c.DataBits
			handler.Parity = c.Parity
			handler.StopBits = c.StopBits
			handler.Logger = tracelog
			if c.RS485 != nil {
				handler.RS485.Enabled = true
				handler.RS485.DelayRtsBeforeSend = time.Duration(c.RS485.DelayRtsBeforeSend)
				handler.RS485.DelayRtsAfterSend = time.Duration(c.RS485.DelayRtsAfterSend)
				handler.RS485.RtsHighDuringSend = c.RS485.RtsHighDuringSend
				handler.RS485.RtsHighAfterSend = c.RS485.RtsHighAfterSend
				handler.RS485.RxDuringTx = c.RS485.RxDuringTx
			}
			return handler, nil
		case "ASCII":
			handler := mb.NewASCIIClientHandler(path)
			handler.Timeout = time.Duration(c.Timeout)
			handler.BaudRate = c.BaudRate
			handler.DataBits = c.DataBits
			handler.Parity = c.Parity
			handler.StopBits = c.StopBits
			handler.Logger = tracelog
			if c.RS485 != nil {
				handler.RS485.Enabled = true
				handler.RS485.DelayRtsBeforeSend = time.Duration(c.RS485.DelayRtsBeforeSend)
				handler.RS485.DelayRtsAfterSend = time.Duration(c.RS485.DelayRtsAfterSend)
				handler.RS485.RtsHighDuringSend = c.RS485.RtsHighDuringSend
				handler.RS485.RtsHighAfterSend = c.RS485.RtsHighAfterSend
				handler.RS485.RxDuringTx = c.RS485.RxDuringTx
			}
			return handler, nil
		default:
			return nil, fmt.Errorf("invalid transmission mode %q for %q on device %q", c.TransmissionMode, u.Scheme, deviceName)
		}
	default:
		return nil, fmt.Errorf("invalid controller %q", c.Controller)
	}
}

// ExecuteWithRetry runs fn and retries up to retries times when the slave reports ExceptionCodeServerDeviceBusy.
func ExecuteWithRetry(retries int, wait time.Duration, controller string, log telegraf.Logger, fn func() error) error {
	for retry := range retries {
		err := fn()
		if err == nil {
			return nil
		}
		if !IsDeviceBusyError(err) {
			return err
		}
		if log != nil {
			log.Infof("Device busy! Retrying %d more time(s) on controller %q...", retries-retry, controller)
		}
		time.Sleep(wait)
	}
	return fn()
}

// IsDeviceBusyError reports whether err is a Modbus Server Device Busy (0x06) exception.
func IsDeviceBusyError(err error) bool {
	mbErr, ok := errors.AsType[*mb.Error](err)
	return ok && mbErr != nil && mbErr.ExceptionCode == mb.ExceptionCodeServerDeviceBusy
}
