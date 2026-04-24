package hue

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ErrLinkButton is returned by CreateAppKey when the bridge's link button
// has not been pressed recently.
var ErrLinkButton = errors.New("link button not pressed")

// Client talks to a single Hue bridge over HTTPS. Bridges use a self-signed
// cert on the LAN, so TLS verification is disabled.
type Client struct {
	ip     string
	appKey string
	http   *http.Client
}

func NewClient(ip, appKey string) *Client {
	return &Client{
		ip:     ip,
		appKey: appKey,
		http: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		},
	}
}

func (c *Client) do(method, path string, body any, out any) error {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, fmt.Sprintf("https://%s%s", c.ip, path), reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.appKey != "" {
		req.Header.Set("hue-application-key", c.appKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("bridge %s: %d %s", c.ip, resp.StatusCode, string(data))
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decode response: %w (body=%s)", err, string(data))
		}
	}
	return nil
}

// BridgeName returns the bridge's configured name via the unauthenticated
// /api/config endpoint.
func (c *Client) BridgeName() (string, error) {
	var out struct {
		Name string `json:"name"`
	}
	if err := c.do("GET", "/api/config", nil, &out); err != nil {
		return "", err
	}
	return out.Name, nil
}

// CreateAppKey requests a new application key. The bridge's link button must
// be pressed within ~30s before calling this.
func (c *Client) CreateAppKey(deviceType string) (string, error) {
	var result []struct {
		Success *struct {
			Username  string `json:"username"`
			ClientKey string `json:"clientkey"`
		} `json:"success,omitempty"`
		Error *struct {
			Description string `json:"description"`
		} `json:"error,omitempty"`
	}
	body := map[string]any{"devicetype": deviceType, "generateclientkey": true}
	if err := c.do("POST", "/api", body, &result); err != nil {
		return "", err
	}
	if len(result) == 0 {
		return "", fmt.Errorf("empty response from bridge")
	}
	if result[0].Error != nil {
		if strings.Contains(strings.ToLower(result[0].Error.Description), "link button") {
			return "", ErrLinkButton
		}
		return "", fmt.Errorf("pairing: %s", result[0].Error.Description)
	}
	if result[0].Success == nil {
		return "", fmt.Errorf("no success in response")
	}
	return result[0].Success.Username, nil
}

type resourceList[T any] struct {
	Data []T `json:"data"`
}

func getResources[T any](c *Client, path string) ([]T, error) {
	var out resourceList[T]
	if err := c.do("GET", path, nil, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}
