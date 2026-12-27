package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestChanges(t *testing.T) {
	var c Catalog
	if err := json.Unmarshal([]byte(`{"tools":[{"name":"a","inputSchema":{"type":"object","properties":{"q":{"type":"string"},"limit":{"type":"integer"}}}},{"name":"b","inputSchema":{"type":"object"}}]}`), &c); err != nil {
		t.Fatal(err)
	}
	var d Catalog
	if err := json.Unmarshal([]byte(`{"tools":[{"name":"a","inputSchema":{"type":"object","properties":{"q":{"type":"number"}},"required":["q"]},"annotations":{"readOnlyHint":false}}]}`), &d); err != nil {
		t.Fatal(err)
	}
	want := []Change{{"a", "annotations_changed", "", false}, {"a", "parameter_removed", "limit", true}, {"a", "required_added", "q", true}, {"a", "type_changed", "q", true}, {"b", "tool_removed", "", true}}
	if got := Diff(c, d); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	reordered := Catalog{[]Tool{c.Tools[1], c.Tools[0]}}
	if c.ID() != reordered.ID() || len(Diff(c, reordered)) > 0 {
		t.Fatal("tool order changed contract")
	}
	if (Catalog{[]Tool{c.Tools[0], c.Tools[0]}}).Validate() == nil {
		t.Fatal("accepted duplicate")
	}
}

func TestDiscovery(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Method string
			ID     int
			Params map[string]any
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch q.Method {
		case "server/discover":
			w.WriteHeader(400)
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "test")
			fmt.Fprint(w, `{"id":1,"jsonrpc":"2.0","result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"fixture"}}}`)
		case "notifications/initialized":
			w.WriteHeader(202)
		case "tools/list":
			if r.Header.Get("Mcp-Session-Id") != "test" {
				t.Error("missing session")
			}
			if q.Params["cursor"] == "next" {
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, "data: "+`{"id":3,"jsonrpc":"2.0","result":{"tools":[{"name":"second","inputSchema":{"type":"object"}}]}}`+"\n\n")
			} else {
				fmt.Fprint(w, `{"id":2,"jsonrpc":"2.0","result":{"tools":[{"name":"first","inputSchema":{"type":"object"}}],"nextCursor":"next"}}`)
			}
		default:
			t.Errorf("unexpected method %s", q.Method)
		}
	}))
	defer srv.Close()
	catalog, err := Load(context.Background(), srv.URL)
	if err != nil || len(catalog.Tools) != 2 {
		t.Fatalf("%+v %v", catalog, err)
	}
}
