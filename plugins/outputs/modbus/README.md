# Modbus Output Plugin

This plugin writes metric fields to [Modbus][modbus] coils and holding registers
over Modbus TCP, RTU over TCP, ASCII over TCP, or serial interfaces (RTU, ASCII,
and RS485).

⭐ Telegraf v1.41.0
🏷️ iot
💻 all

[modbus]: https://www.modbus.org/

## Global configuration options <!-- @/docs/includes/plugin_config.md -->

Plugins support additional global and plugin configuration settings for tasks
such as modifying metrics, tags, and fields, creating aliases, and configuring
plugin ordering. See [CONFIGURATION.md][CONFIGURATION.md] for more details.

[CONFIGURATION.md]: ../../../docs/CONFIGURATION.md#plugins

## Configuration

```toml @sample.conf
# Write metrics to MODBUS slave devices
[[outputs.modbus]]
  ## Connection Configuration
  ##
  ## The plugin supports connections to PLCs via MODBUS/TCP, RTU over TCP,
  ## ASCII over TCP, or serial line communication in binary (RTU) or readable
  ## (ASCII) encoding.
  ##
  ## Device name.
  name = "Device"

  ## Slave ID - addresses a MODBUS device on the bus.
  ## Range: 0 - 255 [0 = broadcast; 248 - 255 = reserved]
  slave_id = 1

  ## Timeout for each request and dial attempt.
  timeout = "1s"

  ## Maximum number of retries and the time to wait between retries
  ## when a slave-device responds with Server Device Busy (0x06).
  # busy_retries = 0
  # busy_retries_wait = "0s"

  ## TCP - connect via Modbus/TCP.
  controller = "tcp://localhost:502"

  ## Serial (RS485; RS232)
  ## For RS485 specific settings check the end of the configuration.
  ## For unix-like operating systems use:
  # controller = "file:///dev/ttyUSB0"
  ## For Windows operating systems use:
  # controller = "COM1"
  # baud_rate = 9600
  # data_bits = 8
  # parity = "N"
  # stop_bits = 1

  ## Transmission mode for Modbus packets depending on the controller type.
  ## For Modbus over TCP you can choose between "TCP", "RTUoverTCP", and
  ## "ASCIIoverTCP".
  ## For Serial controllers you can choose between "RTU" and "ASCII".
  ## By default this is set to "auto", selecting "TCP" for Modbus TCP
  ## connections and "RTU" for serial connections.
  # transmission_mode = "auto"

  ## Trace the connection to the modbus device.
  # log_level = "trace"

  ## Coils (Function Code 0x05 - Write Single Coil)
  ## name      - metric field key to write
  ## data_type - (optional) target type, must be "BOOL" if set
  ## address   - single coil address (e.g. [0])
  coils = [
    { name = "motor1_run", address = [0] },
  ]

  ## Holding Registers (Function Code 0x06 for 1 register, 0x10 for multiple)
  ## name       - metric field key to write
  ## byte_order - ordering of bytes across the register(s):
  ##  |---AB, ABCD, ABCDEFGH - Big Endian (default when omitted)
  ##  |---BA, DCBA, HGFEDCBA - Little Endian
  ##  |---BADC, BADCFEHG     - Mid-Big Endian
  ##  |---CDAB, GHEFCDAB     - Mid-Little Endian
  ## data_type  - INT16, UINT16, INT32, UINT32, INT64, UINT64,
  ##              FLOAT16-IEEE (or FLOAT16), FLOAT32-IEEE (or FLOAT32),
  ##              FLOAT64-IEEE (or FLOAT64),
  ##              STRING (1..123 registers, zero-padded / byte-truncated)
  ## address    - consecutive ascending register addresses
  holding_registers = [
    { name = "target_temp", byte_order = "AB",   data_type = "INT16",        address = [0] },
    { name = "pump_speed",  byte_order = "ABCD", data_type = "FLOAT32-IEEE", address = [1, 2] },
    { name = "recipe_name", byte_order = "AB",   data_type = "STRING",       address = [3, 4, 5, 6] },
  ]

  ## RS485 specific settings. Only take effect for serial controllers.
  ## Note: This has to be at the end of the modbus configuration due to
  ## TOML constraints.
  # [outputs.modbus.rs485]
    ## Delay RTS prior to sending.
    # delay_rts_before_send = "0ms"
    ## Delay RTS after sending.
    # delay_rts_after_send = "0ms"
    ## Pull RTS line to high during sending.
    # rts_high_during_send = false
    ## Pull RTS line to high after sending.
    # rts_high_after_send = false
    ## Enable receiving (Rx) during transmission (Tx).
    # rx_during_tx = false
```

### Field Mapping and Function Codes

For each metric in a batch, the plugin inspects configured `coils` followed by
`holding_registers` in configuration order using `metric.GetField(name)`:

- If a metric does not contain a configured field key, no Modbus write is sent
  for that coil or register.
- Measurement names and tags are not inspected by the plugin; use standard
  Telegraf metric filtering (`namepass`, `tagpass`, `fieldpass`) to route
  specific metrics.
- Field names must be unique within `coils` and within `holding_registers`.
- Holding register `address` slices must list consecutive ascending `uint16`
  addresses without wraparound.

Each present field dispatches an individual Modbus write request:

- **Coils** (`len(address) == 1`): `WriteSingleCoil` (Function Code `0x05`),
  writing `0xFF00` for `true` and `0x0000` for `false`.
- **Single-register Holding Registers** (`len(address) == 1`):
  `WriteSingleRegister` (Function Code `0x06`).
- **Multi-register Holding Registers** (`len(address) > 1`):
  `WriteMultipleRegisters` (Function Code `0x10`).

### Supported Data Types and Byte Orders

| `data_type` | Target | Registers | Target Range / Capacity | Supported `byte_order` |
| --- | --- | --- | --- | --- |
| `BOOL` (or omitted) | `coils` | 1 | `false` (`0x0000`), `true` (`0xFF00`) | N/A |
| `INT16` | `holding_registers` | 1 | `-32768` to `32767` | `AB` (default), `BA` |
| `UINT16` | `holding_registers` | 1 | `0` to `65535` | `AB` (default), `BA` |
| `FLOAT16`, `FLOAT16-IEEE` | `holding_registers` | 1 | IEEE 754 binary16 (`-65504` to `65504`) | `AB` (default), `BA` |
| `INT32` | `holding_registers` | 2 | `-2147483648` to `2147483647` | `ABCD` (default), `DCBA`, `BADC`, `CDAB` |
| `UINT32` | `holding_registers` | 2 | `0` to `4294967295` | `ABCD` (default), `DCBA`, `BADC`, `CDAB` |
| `FLOAT32`, `FLOAT32-IEEE` | `holding_registers` | 2 | IEEE 754 binary32 (`±3.4028235e+38`) | `ABCD` (default), `DCBA`, `BADC`, `CDAB` |
| `INT64` | `holding_registers` | 4 | `-9223372036854775808` to `9223372036854775807` | `ABCDEFGH` (default), `HGFEDCBA`, `BADCFEHG`, `GHEFCDAB` |
| `UINT64` | `holding_registers` | 4 | `0` to `18446744073709551615` | `ABCDEFGH` (default), `HGFEDCBA`, `BADCFEHG`, `GHEFCDAB` |
| `FLOAT64`, `FLOAT64-IEEE` | `holding_registers` | 4 | IEEE 754 binary64 (`±1.7976931348623157e+308`) | `ABCDEFGH` (default), `HGFEDCBA`, `BADCFEHG`, `GHEFCDAB` |
| `STRING` | `holding_registers` | 1..123 | `2 * len(address)` bytes (2 to 246 bytes) | `AB` (default), `BA` |

Byte and word order meanings:

- `AB`, `ABCD`, `ABCDEFGH`: Big-Endian (most significant word and byte first;
  used when `byte_order` is omitted).
- `BA`, `DCBA`, `HGFEDCBA`: Little-Endian (least significant word and byte
  first).
- `BADC`, `BADCFEHG`: Mid-Big-Endian (big-endian word order with swapped bytes
  within each 16-bit register).
- `CDAB`, `GHEFCDAB`: Mid-Little-Endian (little-endian word order with swapped
  bytes within each 16-bit register).
- For `STRING` registers, `AB` places two consecutive bytes into each register
  in order, while `BA` swaps the two bytes within each 16-bit register.

### Type Conversion, Truncation, and Clamping

Incoming Telegraf field values (`int64`, `uint64`, `float64`, `bool`, `string`)
are converted automatically to the configured register type:

- **Coils (`BOOL`)**: Booleans, positive numbers (`true`), and strings accepted
  by Go's `strconv.ParseBool` encode to `0xFF00`; zero and negative numbers
  encode to `0x0000`.
- **Signed and Unsigned Integers**: Numeric, boolean, and numeric-string values
  are converted to integers. Floating-point fractional parts are truncated
  toward zero (for example, `23.9` -> `23` and `-23.9` -> `-23`). Exact 64-bit
  precision is preserved for `INT64` and `UINT64` values without intermediate
  `float64` rounding. Values outside the target type's `[min, max]` bounds
  (including `±Inf` or negative values for unsigned types) clamp to the minimum
  or maximum bound instead of wrapping around.
- **Floating-Point Registers**: Numeric, boolean, and numeric-string values are
  IEEE 754 encoded. Values exceeding the target format's finite range (including
  `±Inf`) clamp to `±65504` (`FLOAT16`), `±3.4028235e+38` (`FLOAT32`), or
  `±1.7976931348623157e+308` (`FLOAT64`).
- **Strings (`STRING`)**: Values are converted to strings and copied into a
  `2 * len(address)` byte buffer. Strings longer than `2 * len(address)` bytes
  are truncated at the byte boundary; shorter strings are zero-padded (`0x00`)
  before applying per-register byte ordering (`AB` or `BA`).

### Scaling Values

This plugin does not define a per-register `scale` setting. When writing
engineering units to fixed-point integer registers (for example, writing
`23.5 °C` as `235` to an `INT16` register with `0.1` resolution), configure the
[`processors.scale`][scale] processor upstream of `outputs.modbus`:

```toml
[[processors.scale]]
  [[processors.scale.scaling]]
    factor = 10.0
    fields = ["target_temp"]

[[outputs.modbus]]
  name = "Device"
  slave_id = 1
  controller = "tcp://localhost:502"
  holding_registers = [
    { name = "target_temp", byte_order = "AB", data_type = "INT16", address = [0] },
  ]
```

[scale]: ../../processors/scale/README.md

### Error Handling, Retries, and Batch Replay

- **Unconvertible Field Values**: Field values that cannot be converted to the
  configured target type (for example, `"abc"` for `INT16`, `"invalid"` for a
  coil, or `NaN` for any numeric or coil field) are logged as errors and skipped
  without failing the batch. Valid fields in the same metric and batch are still
  written.
- **Device Busy Retries**: When a slave returns the Modbus `Server Device Busy`
  exception (`0x06`), the plugin keeps the connection open and retries that
  write up to `busy_retries` times, waiting `busy_retries_wait` between
  attempts. If the device remains busy after all retries, `Write` returns an
  error so Telegraf retains and retries the batch on a later flush.
- **Non-Busy Exceptions and Transport Failures**: Other Modbus exceptions (such
  as `Illegal Data Address` `0x02`, `Illegal Data Value` `0x03`, or
  `Slave Device Failure` `0x04`) and network or serial I/O errors do not use
  `busy_retries`. Instead, the plugin closes and attempts to reconnect the
  transport (lazily reconnecting on a subsequent `Write` if the controller is
  still unreachable) and returns an error to Telegraf. Because Telegraf's output
  buffer retains failed batches for retry on subsequent flush intervals, a
  persistent non-busy exception (such as an invalid or read-only register
  address) will cause the batch to keep failing and retrying until the register
  mapping or device state is corrected.
- **Partial-Batch Replay**: Writes within a metric and across a batch execute
  sequentially without cross-register transactions. If an I/O error or Modbus
  exception occurs partway through `Write`, coils and registers written earlier
  in that call have already been committed on the slave device and will be
  written again when Telegraf replays the buffered batch (at-least-once
  delivery). Avoid mapping non-idempotent command triggers alongside fields that
  may fail independently.

### Limitations

- **No Request Batching / Coalescing**: Each present field triggers an
  individual `WriteSingleCoil` (`0x05`), `WriteSingleRegister` (`0x06`), or
  `WriteMultipleRegisters` (`0x10`) call; `WriteMultipleCoils` (`0x0F`) and
  cross-field coalescing are not performed.
- **Full-Register Types Only**: Sub-register mappings (`BIT`, `INT8L`, `INT8H`,
  `UINT8L`, `UINT8H`), fixed-point / BCD / decade-exponent encodings (`FIXED`,
  `UFIXED`, `BCD*`, `FLOAT_DEC_8E24M`), and read-modify-write /
  `MaskWriteRegister` (`0x16`) operations are not supported.
- **Writable Registers Only**: Only `coils` and `holding_registers` are
  supported; read-only `discrete_inputs` and `input_registers` are not
  applicable.
- **Single Configuration Schema**: Only the `coils` and `holding_registers` list
  schema for a single `slave_id` per plugin instance is supported; the `request`
  and `metric` schemas and device `workarounds` from
  [`inputs.modbus`][in-modbus] are not supported.
- **String Length Limit**: `STRING` holding registers are limited to `1..123`
  registers (`2..246` bytes) per the Modbus `WriteMultipleRegisters` (`0x10`)
  PDU limit.

[in-modbus]: ../../inputs/modbus/README.md
