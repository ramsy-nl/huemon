package hue

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func hostPort(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	return strings.TrimPrefix(srv.URL, "https://")
}

func TestBridgeName(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/config" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"name":"Test Bridge","bridgeid":"abc"}`))
	}))
	defer srv.Close()

	c := NewClient(hostPort(t, srv), "")
	name, err := c.BridgeName()
	if err != nil {
		t.Fatal(err)
	}
	if name != "Test Bridge" {
		t.Errorf("got %q, want Test Bridge", name)
	}
}

func TestCreateAppKeySuccess(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		w.Write([]byte(`[{"success":{"username":"abc123","clientkey":"xyz"}}]`))
	}))
	defer srv.Close()

	c := NewClient(hostPort(t, srv), "")
	key, err := c.CreateAppKey("huemon#test")
	if err != nil {
		t.Fatal(err)
	}
	if key != "abc123" {
		t.Errorf("got %q, want abc123", key)
	}
}

func TestCreateAppKeyLinkButton(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"error":{"type":101,"address":"/","description":"link button not pressed"}}]`))
	}))
	defer srv.Close()

	c := NewClient(hostPort(t, srv), "")
	_, err := c.CreateAppKey("huemon#test")
	if !errors.Is(err, ErrLinkButton) {
		t.Errorf("want ErrLinkButton, got %v", err)
	}
}

func TestCreateAppKeyOtherError(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"error":{"type":1,"description":"internal error"}}]`))
	}))
	defer srv.Close()

	c := NewClient(hostPort(t, srv), "")
	_, err := c.CreateAppKey("huemon#test")
	if err == nil || errors.Is(err, ErrLinkButton) {
		t.Errorf("want generic error, got %v", err)
	}
}

func TestResources(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("hue-application-key") != "testkey" {
			t.Errorf("missing app key header")
		}
		switch r.URL.Path {
		case "/clip/v2/resource/device":
			w.Write([]byte(`{"data":[{"id":"dev1","metadata":{"name":"Sensor"}}]}`))
		case "/clip/v2/resource/temperature":
			w.Write([]byte(`{"data":[{"id":"t1","owner":{"rid":"dev1","rtype":"device"},"temperature":{"temperature":21.5,"temperature_valid":true}}]}`))
		case "/clip/v2/resource/light_level":
			w.Write([]byte(`{"data":[{"id":"l1","owner":{"rid":"dev1","rtype":"device"},"light":{"light_level":20001,"light_level_valid":true}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient(hostPort(t, srv), "testkey")

	ds, err := c.Devices()
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 1 || ds[0].Metadata.Name != "Sensor" {
		t.Errorf("devices: %+v", ds)
	}

	ts, err := c.Temperatures()
	if err != nil {
		t.Fatal(err)
	}
	if len(ts) != 1 || ts[0].Temp.Temperature != 21.5 || !ts[0].Temp.TemperatureValid {
		t.Errorf("temperatures: %+v", ts)
	}
	if ts[0].Owner.RID != "dev1" {
		t.Errorf("owner rid = %q, want dev1", ts[0].Owner.RID)
	}

	ls, err := c.LightLevels()
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 1 || ls[0].Light.LightLevel != 20001 {
		t.Errorf("light_levels: %+v", ls)
	}
}

func TestServerErrorSurfaced(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte(`boom`))
	}))
	defer srv.Close()

	c := NewClient(hostPort(t, srv), "k")
	if _, err := c.Devices(); err == nil {
		t.Fatal("expected error")
	}
}
