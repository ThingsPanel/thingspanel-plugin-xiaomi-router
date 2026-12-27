package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	initPath = "/cgi-bin/luci/api/xqsystem/init_info"
	facPath  = "/cgi-bin/luci/api/xqsystem/fac_info"
	maxBody  = 64 << 10
)

type RouterInfo struct {
	ID          string
	WiFi24      string
	WiFi5       string
	WiFi24Known bool
	WiFi5Known  bool
}

func Schema() map[string]any {
	return map[string]any{
		"type": "object", "required": []string{"source_id", "host"},
		"properties": map[string]any{
			"source_id":  map[string]any{"type": "string", "title": "接入点唯一编号", "minLength": 1},
			"host":       map[string]any{"type": "string", "title": "路由器局域网地址", "description": "仅填写你有权管理的路由器地址或主机名；插件只访问此主机。", "minLength": 1},
			"port":       map[string]any{"type": "integer", "title": "HTTP 端口", "default": 80, "minimum": 1, "maximum": 65535},
			"timeout_ms": map[string]any{"type": "integer", "title": "请求超时（毫秒）", "default": 1500, "minimum": 100, "maximum": 10000},
			"router_id":  map[string]any{"type": "string", "title": "预期路由器 ID（可选，用于防止接错设备）"},
		},
	}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	info, err := readRouter(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return []Device{{ID: info.ID, Name: "小米路由器 " + info.ID, Description: "本地只读信息：2.4GHz/5GHz Wi-Fi 名称与启用状态"}}, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	info, err := readRouter(ctx, cfg)
	if err != nil {
		return nil, err
	}
	metrics := map[string]any{}
	if info.WiFi24Known {
		metrics["wifi_24_ssid"] = info.WiFi24
		metrics["wifi_24_enabled"] = boolNumber(info.WiFi24 != "")
	}
	if info.WiFi5Known {
		metrics["wifi_5_ssid"] = info.WiFi5
		metrics["wifi_5_enabled"] = boolNumber(info.WiFi5 != "")
	}
	if len(metrics) == 0 {
		return nil, errors.New("fac_info contains no supported SSID fields")
	}
	return map[string]map[string]any{info.ID: metrics}, nil
}

func boolNumber(b bool) int {
	if b {
		return 1
	}
	return 0
}

func readRouter(ctx context.Context, cfg map[string]any) (RouterInfo, error) {
	host := strings.TrimSpace(value(cfg, "host"))
	if host == "" {
		return RouterInfo{}, errors.New("host is required")
	}
	if strings.ContainsAny(host, "/?#@") {
		return RouterInfo{}, errors.New("host must be a hostname or IP address")
	}
	port := intConfig(cfg, "port", 80)
	if port < 1 || port > 65535 {
		return RouterInfo{}, errors.New("port must be between 1 and 65535")
	}
	timeout := intConfig(cfg, "timeout_ms", 1500)
	if timeout < 100 || timeout > 10000 {
		return RouterInfo{}, errors.New("timeout_ms must be between 100 and 10000")
	}
	if d, ok := ctx.Deadline(); ok && time.Until(d) < time.Duration(timeout)*time.Millisecond {
		timeout = max(1, int(time.Until(d).Milliseconds()))
	}
	client := &http.Client{Timeout: time.Duration(timeout) * time.Millisecond, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	base := "http://" + net.JoinHostPort(host, fmt.Sprint(port))
	init, err := getJSON(ctx, client, base+initPath)
	if err != nil {
		return RouterInfo{}, fmt.Errorf("read router init_info: %w", err)
	}
	id := stringField(init, "routerId")
	if id == "" {
		return RouterInfo{}, errors.New("init_info is missing routerId")
	}
	if expected := strings.TrimSpace(value(cfg, "router_id")); expected != "" && !strings.EqualFold(id, expected) {
		return RouterInfo{}, errors.New("router ID does not match configured router_id")
	}
	fac, err := getJSON(ctx, client, base+facPath)
	if err != nil {
		return RouterInfo{}, fmt.Errorf("read router fac_info: %w", err)
	}
	wifi24, known24 := optionalStringField(fac, "wl1_ssid")
	wifi5, known5 := optionalStringField(fac, "wl0_ssid")
	return RouterInfo{ID: id, WiFi24: wifi24, WiFi5: wifi5, WiFi24Known: known24, WiFi5Known: known5}, nil
}

func getJSON(ctx context.Context, client *http.Client, endpoint string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("router returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(body) == 0 || len(body) > maxBody {
		return nil, errors.New("router response is empty or exceeds 64 KiB")
	}
	var data map[string]any
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, errors.New("router response is not a JSON object")
	}
	if data == nil {
		return nil, errors.New("router response is not a JSON object")
	}
	return data, nil
}

func stringField(m map[string]any, key string) string {
	s, _ := optionalStringField(m, key)
	return s
}

func optionalStringField(m map[string]any, key string) (string, bool) {
	s, ok := m[key].(string)
	if !ok {
		return "", false
	}
	return strings.TrimSpace(s), true
}
func intConfig(cfg map[string]any, key string, fallback int) int {
	switch n := cfg[key].(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case json.Number:
		v, _ := n.Int64()
		return int(v)
	case string:
		if v, err := strconv.Atoi(strings.TrimSpace(n)); err == nil {
			return v
		}
	}
	return fallback
}
