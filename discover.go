package check

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

const modern = "2026-07-28"

var clientInfo = map[string]string{"name": "mcp-check", "version": "0.1.0"}

type mcpClient struct {
	client                     *http.Client
	endpoint, version, session string
}
type probeError struct{ status, detail string }

func (e probeError) Error() string { return e.detail }

// Parse just the JSON-RPC response we requested. SSE streams can stay open
// after the response and may contain unrelated progress notifications.
func responseData(r io.Reader, ct string, id int) (json.RawMessage, error) {
	var reply struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      *int            `json:"id"`
		Result  json.RawMessage `json:"result"`
		Error   *struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	const maxBody = 1 << 20
	body := io.LimitReader(r, maxBody+1)
	media, _, _ := mime.ParseMediaType(ct)
	if media == "text/event-stream" {
		scanner := bufio.NewScanner(body)
		scanner.Buffer(make([]byte, 4096), maxBody)
		var event []byte
		for scanner.Scan() {
			line := scanner.Bytes()
			if bytes.HasPrefix(line, []byte("data:")) {
				event = append(event, bytes.TrimPrefix(line[5:], []byte(" "))...)
				event = append(event, '\n')
			}
			if len(line) != 0 || len(event) == 0 {
				continue
			}
			var key struct {
				ID *int `json:"id"`
			}
			if json.Unmarshal(event, &key) == nil && key.ID != nil && *key.ID == id {
				if err := json.Unmarshal(event, &reply); err != nil {
					return nil, err
				}
				break
			}
			event = nil
		}
	} else if media == "application/json" {
		raw, err := io.ReadAll(body)
		if err != nil || len(raw) > maxBody || json.Unmarshal(raw, &reply) != nil {
			return nil, errors.New("invalid or oversized JSON response")
		}
	} else {
		return nil, errors.New("expected JSON or SSE")
	}
	if reply.JSONRPC != "2.0" || reply.ID == nil || *reply.ID != id {
		return nil, errors.New("missing matching JSON-RPC response")
	}
	if reply.Error != nil {
		return nil, fmt.Errorf("JSON-RPC error %d", reply.Error.Code)
	}
	if len(reply.Result) == 0 || reply.Result[0] != '{' {
		return nil, errors.New("missing JSON-RPC result")
	}
	return reply.Result, nil
}

func (c *mcpClient) call(ctx context.Context, id int, method string, params map[string]any, out any) error {
	if c.version == modern {
		params["_meta"] = map[string]any{"io.modelcontextprotocol/protocolVersion": modern, "io.modelcontextprotocol/clientInfo": clientInfo, "io.modelcontextprotocol/clientCapabilities": map[string]any{}}
	}
	rpc := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	if id != 0 {
		rpc["id"] = id
	}
	body, err := json.Marshal(rpc)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "MCP-Check/0.1")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Content-Type", "application/json")
	if c.version != "" {
		req.Header.Set("MCP-Protocol-Version", c.version)
	}
	if c.version == modern {
		req.Header.Set("Mcp-Method", method)
	}
	if c.session != "" {
		req.Header.Set("Mcp-Session-Id", c.session)
	}
	res, err := c.client.Do(req)
	if err != nil {
		return probeError{"unreachable", "No HTTP response within the network policy and time budget."}
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		status := "http_error"
		switch res.StatusCode {
		case 401, 403:
			status = "auth_required"
		case 404:
			status = "not_found"
		case 429:
			status = "rate_limited"
		}
		return probeError{status, fmt.Sprintf("%s returned HTTP %d.", method, res.StatusCode)}
	}
	if id == 0 {
		return nil
	}
	raw, err := responseData(res.Body, res.Header.Get("Content-Type"), id)
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	if err = json.Unmarshal(raw, out); err != nil {
		return errors.New("unexpected MCP response shape")
	}
	if method == "initialize" {
		c.session = res.Header.Get("Mcp-Session-Id")
	}
	return nil
}

func (c *mcpClient) discover(ctx context.Context) error {
	c.version = modern
	var disc struct {
		Supported    []string       `json:"supportedVersions"`
		Capabilities map[string]any `json:"capabilities"`
	}
	err := c.call(ctx, 1, "server/discover", map[string]any{}, &disc)
	if err == nil && slices.Contains(disc.Supported, modern) && disc.Capabilities != nil {
		return nil
	}
	var pe probeError
	if errors.As(err, &pe) && pe.status != "http_error" {
		return err
	}
	c.version = ""
	var init struct {
		Version string `json:"protocolVersion"`
		Server  struct {
			Name string `json:"name"`
		} `json:"serverInfo"`
	}
	if err := c.call(ctx, 1, "initialize", map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{}, "clientInfo": clientInfo}, &init); err != nil {
		return err
	}
	if !slices.Contains([]string{"2025-11-25", "2025-06-18", "2025-03-26"}, init.Version) || init.Server.Name == "" {
		return errors.New("unsupported protocol or missing server identity")
	}
	c.version = init.Version
	return c.call(ctx, 0, "notifications/initialized", map[string]any{}, nil)
}

func (c *mcpClient) tools(ctx context.Context) ([]Tool, error) {
	tools := []Tool{}
	seen := map[string]bool{}
	params := map[string]any{}
	for page := 0; page < 10; page++ {
		var result struct {
			Tools []Tool `json:"tools"`
			Next  string `json:"nextCursor"`
		}
		if err := c.call(ctx, 2+page, "tools/list", params, &result); err != nil {
			return nil, err
		}
		if result.Tools == nil {
			return nil, errors.New("missing tools array")
		}
		for _, tool := range result.Tools {
			if strings.TrimSpace(tool.Name) == "" || seen[tool.Name] || tool.Schema["type"] != "object" {
				return nil, errors.New("invalid or duplicate tool definition")
			}
			seen[tool.Name] = true
			tools = append(tools, tool)
		}
		if result.Next == "" {
			return tools, nil
		}
		params["cursor"] = result.Next
	}
	return nil, errors.New("tool list exceeds page limit; incomplete result")
}

// Load reads a complete local snapshot or discovers tools from a user-chosen
// HTTP server. It is a CLI helper, never use it for untrusted server-side URLs.
func Load(ctx context.Context, source string) (Catalog, error) {
	var c Catalog
	if strings.Contains(source, "://") {
		u, err := url.Parse(source)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && !(u.Scheme == "http" && Loopback(u))) {
			return c, errors.New("use HTTPS or local HTTP without credentials, query or fragment")
		}
		client := mcpClient{client: &http.Client{Timeout: 20 * time.Second, CheckRedirect: NoRedirect}, endpoint: source}
		if err := client.discover(ctx); err != nil {
			return c, err
		}
		c.Tools, err = client.tools(ctx)
		if err != nil {
			return c, err
		}
	} else {
		f, err := os.Open(source)
		if err != nil {
			return c, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, (10<<20)+1))
		var page struct {
			Next string `json:"nextCursor"`
		}
		if err != nil || len(data) > 10<<20 || json.Unmarshal(data, &page) != nil || page.Next != "" || json.Unmarshal(data, &c) != nil {
			return c, errors.New("expected a complete snapshot under 10 MiB")
		}
	}
	return c, c.Validate()
}
func Loopback(u *url.URL) bool {
	return slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, u.Hostname())
}
func NoRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
