# huemon

Minimal CLI for monitoring temperature and light level from Philips Hue motion sensors, over the local CLIP v2 API.

## Features

- Bridge discovery via mDNS (with cloud fallback to `discovery.meethue.com`)
- Press-the-button pairing — no need to know the bridge IP up front
- Live query of current readings (`query`)
- Background polling with JSONL output for history (`monitor`)
- Multiple bridges supported

## Requirements

- Go 1.23+
- Your host must have IP reachability to the Hue bridges (HTTPS/443). If bridges are on a separate VLAN, add a firewall allow rule for the bridge IPs on 443.

## Build

```bash
go build -o huemon ./cmd/huemon
```

## Quickstart

```bash
./huemon discover          # list bridges found on the network
./huemon pair              # press link button on a bridge → app key saved
./huemon list --verify     # show configured bridges and confirm they respond
./huemon query             # current readings from all bridges
./huemon monitor           # poll on schedule, append to data/
```

Repeat `pair` for each bridge you want to add.

## Commands

### `discover`
Lists bridges via mDNS (`_hue._tcp.local`). Falls back to Philips' cloud discovery endpoint if mDNS returns nothing.

### `pair`
Discovers candidates, then waits up to 60s for a link button press on any bridge. The first bridge that accepts the request gets its application key written to `config.json`, auto-labeled with the bridge's own name. Use `--ip` to restrict to a specific bridge.

### `list`
Prints configured bridges. `--verify` additionally probes each bridge with the saved key.

### `query`
Fetches current temperature and light_level readings directly from the bridges (no file reads).

```
--bridge NAME             limit to one bridge
--kind temperature|light_level
--device SUBSTRING        case-insensitive match on device name
--format table|json|csv   default: table
```

### `monitor`
Polls all configured bridges at `poll_interval_seconds` from `config.json`, prints to stdout, appends to `data/YYYY-MM-DD.jsonl`.

## Config

File: `config.json` (created/updated by `pair`)

```json
{
  "poll_interval_seconds": 300,
  "bridges": [
    { "name": "Woonkamer", "ip": "10.0.20.159", "app_key": "..." }
  ]
}
```

## Data format

One JSON object per line:

```json
{
  "ts": "2026-04-23T17:51:42Z",
  "bridge": "Woonkamer",
  "kind": "temperature",
  "device": "Bewegingssensor buiten",
  "device_id": "3ed82bea-...",
  "value": 18.83,
  "valid": true
}
```

- `temperature` in °C
- `light_level` in lux (converted from Hue's log-scale raw value at ingest)

## Polling cadence

The Hue Motion Sensor only pushes updates to the bridge when internal thresholds cross — typically every few minutes. Polling faster than ~60s returns duplicate values. 300s (5 min) is a sensible default for outdoor weather-style monitoring.

## Notes

- The CLI disables TLS verification for bridge connections (bridges use a self-signed cert on the LAN).
- If a motion sensor's `temperature` / `light_level` resources are disabled on the bridge, enable them with `PUT /clip/v2/resource/<type>/<id>` and body `{"enabled": true}`.

## Tests

```bash
go test ./...
```
