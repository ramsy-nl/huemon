package hue

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/grandcat/zeroconf"
)

type DiscoveredBridge struct {
	IP     string `json:"ip"`
	ID     string `json:"id,omitempty"`
	Source string `json:"source"`
}

func DiscoverMDNS(ctx context.Context, timeout time.Duration) ([]DiscoveredBridge, error) {
	resolver, err := zeroconf.NewResolver(nil)
	if err != nil {
		return nil, err
	}
	entries := make(chan *zeroconf.ServiceEntry, 8)
	lookupCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := resolver.Browse(lookupCtx, "_hue._tcp", "local.", entries); err != nil {
		return nil, err
	}

	var bridges []DiscoveredBridge
	for e := range entries {
		var ip string
		if len(e.AddrIPv4) > 0 {
			ip = e.AddrIPv4[0].String()
		} else if len(e.AddrIPv6) > 0 {
			ip = e.AddrIPv6[0].String()
		}
		if ip == "" {
			continue
		}
		id := ""
		for _, t := range e.Text {
			if len(t) > 9 && t[:9] == "bridgeid=" {
				id = t[9:]
			}
		}
		bridges = append(bridges, DiscoveredBridge{IP: ip, ID: id, Source: "mdns"})
	}
	return bridges, nil
}

func DiscoverCloud(ctx context.Context) ([]DiscoveredBridge, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://discovery.meethue.com", nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("discovery: %d", resp.StatusCode)
	}
	var raw []struct {
		InternalIPAddress string `json:"internalipaddress"`
		ID                string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}
	var out []DiscoveredBridge
	for _, b := range raw {
		out = append(out, DiscoveredBridge{IP: b.InternalIPAddress, ID: b.ID, Source: "cloud"})
	}
	return out, nil
}

// Discover returns bridges found via mDNS first, falling back to cloud.
func Discover(ctx context.Context) ([]DiscoveredBridge, error) {
	if b, err := DiscoverMDNS(ctx, 4*time.Second); err == nil && len(b) > 0 {
		return b, nil
	}
	return DiscoverCloud(ctx)
}

// DiscoverAll returns the union of mDNS + cloud results, deduped by IP.
// Used when we want the widest possible candidate set (e.g. pair).
func DiscoverAll(ctx context.Context) ([]DiscoveredBridge, error) {
	seen := map[string]bool{}
	var out []DiscoveredBridge
	if m, err := DiscoverMDNS(ctx, 4*time.Second); err == nil {
		for _, b := range m {
			if !seen[b.IP] {
				seen[b.IP] = true
				out = append(out, b)
			}
		}
	}
	if c, err := DiscoverCloud(ctx); err == nil {
		for _, b := range c {
			if !seen[b.IP] {
				seen[b.IP] = true
				out = append(out, b)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no bridges found via mDNS or cloud")
	}
	return out, nil
}
