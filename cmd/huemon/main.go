package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ramsy/huemon/internal/config"
	"github.com/ramsy/huemon/internal/hue"
)

// Hue reports light level on a log scale: raw = 10000 * log10(lux) + 1.
// Raw 0 is the special "no light detected" sentinel, not "1 lux".
func rawToLux(raw int) float64 {
	if raw <= 0 {
		return 0
	}
	return math.Pow(10, float64(raw-1)/10000)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "discover":
		run(discover(args))
	case "pair":
		run(pair(args))
	case "list":
		run(list(args))
	case "monitor":
		run(monitor(args))
	case "query":
		run(query(args))
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: huemon <discover|pair|list|monitor|query> [flags]")
}

func run(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func discover(args []string) error {
	fs := flag.NewFlagSet("discover", flag.ExitOnError)
	_ = fs.Parse(args)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bridges, err := hue.Discover(ctx)
	if err != nil {
		return err
	}
	if len(bridges) == 0 {
		fmt.Println("No bridges found.")
		return nil
	}
	return json.NewEncoder(os.Stdout).Encode(bridges)
}

func pair(args []string) error {
	fs := flag.NewFlagSet("pair", flag.ExitOnError)
	ip := fs.String("ip", "", "Restrict pairing to a specific bridge IP (optional)")
	name := fs.String("name", "", "Override the bridge's own name as the config label")
	cfgPath := fs.String("config", config.DefaultPath, "Path to config file")
	timeout := fs.Duration("timeout", 60*time.Second, "How long to wait for a link button press")
	_ = fs.Parse(args)

	ctx, cancel := context.WithTimeout(context.Background(), *timeout+10*time.Second)
	defer cancel()

	var candidates []string
	if *ip != "" {
		candidates = []string{*ip}
	} else {
		fmt.Println("Discovering bridges...")
		bridges, err := hue.DiscoverAll(ctx)
		if err != nil {
			return err
		}
		for _, b := range bridges {
			candidates = append(candidates, b.IP)
		}
		fmt.Printf("Found %d bridge(s): %v\n", len(candidates), candidates)
	}

	fmt.Printf(">>> Press the link button on the bridge you want to pair. Waiting up to %s...\n", *timeout)

	pairedIP, key, err := waitForButtonPress(ctx, candidates, *timeout)
	if err != nil {
		return err
	}

	c := hue.NewClient(pairedIP, key)
	label := *name
	if label == "" {
		if bridgeName, err := c.BridgeName(); err == nil && bridgeName != "" {
			label = bridgeName
		} else {
			label = pairedIP
		}
	}

	cfg, _ := config.Load(*cfgPath)
	if cfg == nil {
		cfg = &config.Config{PollIntervalSeconds: 30}
	}
	for i, b := range cfg.Bridges {
		if b.IP == pairedIP {
			cfg.Bridges[i].AppKey = key
			if *name != "" || b.Name == "" {
				cfg.Bridges[i].Name = label
			}
			if err := config.Save(*cfgPath, cfg); err != nil {
				return err
			}
			fmt.Printf("Paired %s (%s) — updated %s\n", cfg.Bridges[i].Name, pairedIP, *cfgPath)
			return nil
		}
	}
	cfg.Bridges = append(cfg.Bridges, config.Bridge{Name: label, IP: pairedIP, AppKey: key})
	if err := config.Save(*cfgPath, cfg); err != nil {
		return err
	}
	fmt.Printf("Paired %s (%s) — added to %s\n", label, pairedIP, *cfgPath)
	return nil
}

func waitForButtonPress(ctx context.Context, ips []string, timeout time.Duration) (string, string, error) {
	deadline := time.Now().Add(timeout)
	deviceType := "huemon#" + hostname()

	type result struct {
		ip  string
		key string
		err error
	}

	for time.Now().Before(deadline) {
		results := make(chan result, len(ips))
		var wg sync.WaitGroup
		for _, ip := range ips {
			wg.Add(1)
			go func(ip string) {
				defer wg.Done()
				c := hue.NewClient(ip, "")
				key, err := c.CreateAppKey(deviceType)
				results <- result{ip: ip, key: key, err: err}
			}(ip)
		}
		wg.Wait()
		close(results)

		for r := range results {
			if r.err == nil {
				return r.ip, r.key, nil
			}
			if !errors.Is(r.err, hue.ErrLinkButton) {
				fmt.Fprintf(os.Stderr, "  %s: %v\n", r.ip, r.err)
			}
		}

		select {
		case <-ctx.Done():
			return "", "", ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return "", "", fmt.Errorf("timed out waiting for a link button press")
}

func list(args []string) error {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	cfgPath := fs.String("config", config.DefaultPath, "Path to config file")
	verify := fs.Bool("verify", false, "Also probe each bridge to confirm the app key still works")
	_ = fs.Parse(args)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Printf("No config at %s — nothing paired yet.\n", *cfgPath)
			return nil
		}
		return err
	}
	if len(cfg.Bridges) == 0 {
		fmt.Printf("%s has no bridges.\n", *cfgPath)
		return nil
	}

	fmt.Printf("%-16s %-16s %-8s %s\n", "NAME", "IP", "PAIRED", "STATUS")
	for _, b := range cfg.Bridges {
		paired := "no"
		if b.AppKey != "" {
			paired = "yes"
		}
		status := "-"
		if *verify && b.AppKey != "" {
			c := hue.NewClient(b.IP, b.AppKey)
			if _, err := c.Devices(); err != nil {
				status = "ERR: " + err.Error()
			} else {
				status = "ok"
			}
		}
		fmt.Printf("%-16s %-16s %-8s %s\n", b.Name, b.IP, paired, status)
	}
	return nil
}

type reading struct {
	Time     string  `json:"ts"`
	Bridge   string  `json:"bridge"`
	Kind     string  `json:"kind"`
	Device   string  `json:"device"`
	DeviceID string  `json:"device_id"`
	Value    float64 `json:"value"`
	Valid    bool    `json:"valid"`
}

func monitor(args []string) error {
	fs := flag.NewFlagSet("monitor", flag.ExitOnError)
	cfgPath := fs.String("config", config.DefaultPath, "Path to config file")
	dataDir := fs.String("data", "data", "Directory for JSONL output")
	_ = fs.Parse(args)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if len(cfg.Bridges) == 0 {
		return fmt.Errorf("no bridges configured. Run `huemon pair --ip <ip>`")
	}
	if err := os.MkdirAll(*dataDir, 0o755); err != nil {
		return err
	}

	interval := time.Duration(cfg.PollIntervalSeconds) * time.Second
	fmt.Printf("Polling %d bridge(s) every %s. Ctrl-C to stop.\n", len(cfg.Bridges), interval)

	tick := time.NewTicker(interval)
	defer tick.Stop()

	pollAll(cfg.Bridges, *dataDir)
	for range tick.C {
		pollAll(cfg.Bridges, *dataDir)
	}
	return nil
}

func pollAll(bridges []config.Bridge, dataDir string) {
	var wg sync.WaitGroup
	for _, b := range bridges {
		wg.Add(1)
		go func(b config.Bridge) {
			defer wg.Done()
			if err := pollOne(b, dataDir); err != nil {
				fmt.Fprintf(os.Stderr, "[%s] poll failed: %v\n", b.Name, err)
			}
		}(b)
	}
	wg.Wait()
}

func fetchReadings(b config.Bridge) ([]reading, error) {
	if b.AppKey == "" {
		return nil, fmt.Errorf("no app_key; run `huemon pair`")
	}
	c := hue.NewClient(b.IP, b.AppKey)

	devices, err := c.Devices()
	if err != nil {
		return nil, fmt.Errorf("devices: %w", err)
	}
	deviceName := map[string]string{}
	for _, d := range devices {
		deviceName[d.ID] = d.Metadata.Name
	}

	temps, err := c.Temperatures()
	if err != nil {
		return nil, fmt.Errorf("temperatures: %w", err)
	}
	lights, err := c.LightLevels()
	if err != nil {
		return nil, fmt.Errorf("light_levels: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	var readings []reading
	for _, t := range temps {
		name := deviceName[t.Owner.RID]
		if name == "" {
			name = t.ID
		}
		readings = append(readings, reading{
			Time: now, Bridge: b.Name, Kind: "temperature",
			Device: name, DeviceID: t.Owner.RID,
			Value: t.Temp.Temperature, Valid: t.Temp.TemperatureValid,
		})
	}
	for _, l := range lights {
		name := deviceName[l.Owner.RID]
		if name == "" {
			name = l.ID
		}
		readings = append(readings, reading{
			Time: now, Bridge: b.Name, Kind: "light_level",
			Device: name, DeviceID: l.Owner.RID,
			Value: rawToLux(l.Light.LightLevel), Valid: l.Light.LightLevelValid,
		})
	}
	return readings, nil
}

func pollOne(b config.Bridge, dataDir string) error {
	readings, err := fetchReadings(b)
	if err != nil {
		return err
	}

	day := time.Now().UTC().Format("2006-01-02")
	f, err := os.OpenFile(filepath.Join(dataDir, day+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, r := range readings {
		if err := enc.Encode(r); err != nil {
			return err
		}
		printReading(r)
	}
	return nil
}

func printReading(r reading) {
	unit := ""
	switch r.Kind {
	case "temperature":
		unit = " °C"
	case "light_level":
		unit = " lux"
	}
	fmt.Printf("%s  %-12s %-24s %-12s %.2f%s\n", r.Time, r.Bridge, r.Device, r.Kind, r.Value, unit)
}

func query(args []string) error {
	fs := flag.NewFlagSet("query", flag.ExitOnError)
	cfgPath := fs.String("config", config.DefaultPath, "Path to config file")
	kind := fs.String("kind", "", "Filter by kind: temperature or light_level")
	bridge := fs.String("bridge", "", "Filter by bridge name")
	device := fs.String("device", "", "Filter by device name (substring, case-insensitive)")
	format := fs.String("format", "table", "Output format: table, json, csv")
	_ = fs.Parse(args)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if len(cfg.Bridges) == 0 {
		return fmt.Errorf("no bridges configured. Run `huemon pair`")
	}

	type result struct {
		bridge   string
		readings []reading
		err      error
	}
	results := make(chan result, len(cfg.Bridges))
	var wg sync.WaitGroup
	for _, b := range cfg.Bridges {
		if *bridge != "" && b.Name != *bridge {
			continue
		}
		wg.Add(1)
		go func(b config.Bridge) {
			defer wg.Done()
			r, err := fetchReadings(b)
			results <- result{bridge: b.Name, readings: r, err: err}
		}(b)
	}
	wg.Wait()
	close(results)

	var rows []reading
	for r := range results {
		if r.err != nil {
			fmt.Fprintf(os.Stderr, "[%s] %v\n", r.bridge, r.err)
			continue
		}
		for _, x := range r.readings {
			if *kind != "" && x.Kind != *kind {
				continue
			}
			if *device != "" && !containsFold(x.Device, *device) {
				continue
			}
			rows = append(rows, x)
		}
	}

	return writeRows(rows, *format)
}

func writeRows(rows []reading, format string) error {
	switch format {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	case "csv":
		fmt.Println("ts,bridge,device,kind,value,valid")
		for _, r := range rows {
			fmt.Printf("%s,%s,%s,%s,%g,%t\n", r.Time, r.Bridge, r.Device, r.Kind, r.Value, r.Valid)
		}
	case "table", "":
		fmt.Printf("%-25s %-12s %-24s %-12s %10s %s\n", "TIME", "BRIDGE", "DEVICE", "KIND", "VALUE", "VALID")
		for _, r := range rows {
			fmt.Printf("%-25s %-12s %-24s %-12s %10.2f %t\n", r.Time, r.Bridge, r.Device, r.Kind, r.Value, r.Valid)
		}
	default:
		return fmt.Errorf("unknown format %q (table|json|csv)", format)
	}
	return nil
}

func containsFold(hay, needle string) bool {
	h, n := []byte(hay), []byte(needle)
	if len(n) == 0 || len(h) < len(n) {
		return len(n) == 0
	}
	for i := 0; i <= len(h)-len(n); i++ {
		match := true
		for j := 0; j < len(n); j++ {
			a, b := h[i+j], n[j]
			if a >= 'A' && a <= 'Z' {
				a += 32
			}
			if b >= 'A' && b <= 'Z' {
				b += 32
			}
			if a != b {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func hostname() string {
	h, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return h
}
