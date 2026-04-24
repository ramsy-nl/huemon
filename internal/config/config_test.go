package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSaveRoundtrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	in := &Config{
		PollIntervalSeconds: 120,
		Bridges: []Bridge{
			{Name: "A", IP: "10.0.0.1", AppKey: "k1"},
			{Name: "B", IP: "10.0.0.2", AppKey: "k2"},
		},
	}
	if err := Save(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if out.PollIntervalSeconds != 120 {
		t.Errorf("interval = %d, want 120", out.PollIntervalSeconds)
	}
	if len(out.Bridges) != 2 {
		t.Fatalf("want 2 bridges, got %d", len(out.Bridges))
	}
	if out.Bridges[0].Name != "A" || out.Bridges[1].AppKey != "k2" {
		t.Errorf("unexpected bridges: %+v", out.Bridges)
	}
}

func TestLoadDefaultInterval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"bridges":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.PollIntervalSeconds != 30 {
		t.Errorf("default interval = %d, want 30", c.PollIntervalSeconds)
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "does-not-exist.json"))
	if !os.IsNotExist(err) {
		t.Errorf("want IsNotExist, got %v", err)
	}
}
