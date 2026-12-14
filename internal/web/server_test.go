package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"zzz_helper/internal/lab"
	"zzz_helper/res"
)

type remoteTransport struct{ token string }

func testProfiles(t *testing.T, s *lab.Service) *lab.Profiles {
	t.Helper()
	p, err := lab.OpenProfiles(s)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func (t remoteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Host = "lab.example"
	r.Header.Set("Authorization", "Bearer "+t.token)
	return http.DefaultTransport.RoundTrip(r)
}

func TestWebOperationContract(t *testing.T) {
	store, err := lab.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	catalog, err := lab.LoadCatalog("")
	if err != nil {
		t.Fatal(err)
	}
	handler := New(testProfiles(t, lab.NewService(store, catalog)), os.DirFS(t.TempDir()), Access{})
	version := strings.TrimSpace(res.WebAPIVersion)
	for _, test := range []struct {
		method, operation, version string
		status                     int
	}{
		{"POST", "workspace", version, http.StatusOK},
		{"POST", "workspace", "", http.StatusOK},
		{"POST", "workspace", "different", http.StatusPreconditionFailed},
		{"POST", "unknown_operation", version, http.StatusNotFound},
		{"POST", "optimize", version, http.StatusUnprocessableEntity},
		{"GET", "training_preview", version, http.StatusMethodNotAllowed},
	} {
		t.Run(test.method+"_"+test.operation+"_"+test.version, func(t *testing.T) {
			req := httptest.NewRequest(test.method, "http://localhost/api/op/"+test.operation, strings.NewReader("{}"))
			req.RemoteAddr = "127.0.0.1:12345"
			req.Header.Set("X-ZZZ-Web-API", test.version)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != test.status || w.Header().Get("X-ZZZ-Web-API") != version {
				t.Fatalf("status %d, API version %q", w.Code, w.Header().Get("X-ZZZ-Web-API"))
			}
			if !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") || !json.Valid(w.Body.Bytes()) {
				t.Fatal("expected an operation response in JSON")
			}
			if test.status >= 400 {
				var body struct{ Error string }
				if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Error == "" {
					t.Fatal("missing error message")
				}
			}
			if test.status == http.StatusMethodNotAllowed && w.Header().Get("Allow") != http.MethodPost {
				t.Fatal("missing allowed method")
			}
		})
	}
	t.Run("search_progress", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://localhost/api/op/optimize", strings.NewReader(`{"agent":"not imported"}`))
		req.RemoteAddr = "127.0.0.1:12345"
		req.Header.Set("Accept", searchStreamType)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if !w.Flushed || !strings.HasPrefix(w.Header().Get("Content-Type"), searchStreamType) {
			t.Fatal("search did not flush a progress stream")
		}
		var first struct{ Progress lab.SearchProgress }
		var last struct{ Error string }
		stream := json.NewDecoder(w.Body)
		if err := stream.Decode(&first); err != nil || first.Progress.Stage != "preparing" {
			t.Fatal("missing initial progress", err, first)
		}
		if err := stream.Decode(&last); err != nil || last.Error == "" {
			t.Fatal("missing terminal error", err, last)
		}
	})
}

func TestAuthenticatedMCPBehindProxy(t *testing.T) {
	store, err := lab.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	c, err := lab.LoadCatalog("")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(testProfiles(t, lab.NewService(store, c)), os.DirFS(t.TempDir()), Access{Token: "test-token"}))
	defer srv.Close()
	for _, token := range []string{"wrong-token", "test-token"} {
		client := mcp.NewClient(&mcp.Implementation{Name: "remote", Version: "1"}, nil)
		ctx := context.Background()
		s, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: remoteTransport{token}}}, nil)
		if token != "test-token" {
			if err == nil {
				s.Close()
				t.Fatal("authenticated with invalid token")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if _, err = s.ListTools(ctx, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMCPAndWebShareState(t *testing.T) {
	store, err := lab.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	c, err := lab.LoadCatalog("")
	if err != nil {
		t.Fatal(err)
	}
	svc := lab.NewService(store, c)
	profiles := testProfiles(t, svc)
	handler := New(profiles, os.DirFS(t.TempDir()), Access{})
	srv := httptest.NewServer(handler)
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/api/op/agent_save", "application/json", bytes.NewBufferString(`{"name":"星见雅","rank":2}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal(resp.Status)
	}
	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "smoke", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	list, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tools) < 18 {
		t.Fatal("tool discovery")
	}
	r, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "weights_save", Arguments: map[string]any{"agent": "星见雅", "scenario": "默认", "shares": map[string]float64{"basic": .6, "other": .4}, "reason": "测试循环"}})
	if err != nil || r.IsError {
		t.Fatalf("MCP save weights: %v %+v", err, r)
	}
	resp, err = http.Post(srv.URL+"/api/op/workspace", "application/json", bytes.NewBufferString("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var ws lab.Workspace
	if err := json.NewDecoder(resp.Body).Decode(&ws); err != nil {
		t.Fatal(err)
	}
	if len(ws.Weights) == 0 {
		t.Fatal("missing weights in web workspace")
	}
	if saved := ws.Weights[0]; saved.Agent != "星见雅" || saved.Scenario != "默认" || saved.Source != "agent" || saved.Shares["basic"] != .6 {
		t.Fatalf("web workspace did not return the saved rotation: %+v", saved)
	}
	for _, test := range []struct {
		host, localIP, peer, trusted, origin, token string
		code                                        int
	}{
		{host: "localhost", code: 200},
		{host: "192.0.2.12:34119", localIP: "192.0.2.12", peer: "192.0.2.15", trusted: "192.0.2.15", origin: "http://192.0.2.12:34119", code: 200},
		{host: "192.0.2.12", localIP: "192.0.2.12", peer: "192.0.2.12", code: 200},
		{host: "[2001:db8::a]:34119", localIP: "2001:db8::a", peer: "2001:db8::b", trusted: "2001:db8::b", code: 200},
		{host: "192.0.2.12", localIP: "192.0.2.12", peer: "192.0.2.16", trusted: "192.0.2.15", code: 403},
		{host: "192.0.2.12", localIP: "192.0.2.12", peer: "192.0.2.15", code: 403},
		{host: "192.0.2.12", localIP: "127.0.0.1", code: 403},
		{host: "example.invalid", localIP: "192.0.2.12", code: 403},
		{host: "192.0.2.12", localIP: "192.0.2.12", origin: "https://example.invalid", code: 403},
		{host: "localhost", origin: "https://example.invalid", code: 403},
		{host: "localhost", token: "test-token", code: 401},
		{host: "192.0.2.12", localIP: "192.0.2.12", token: "test-token", code: 401},
	} {
		req := httptest.NewRequest("GET", "http://"+test.host+"/api/health", nil)
		req.RemoteAddr = "127.0.0.1:23001"
		if test.peer != "" {
			req.RemoteAddr = net.JoinHostPort(test.peer, "23001")
		}
		if test.localIP != "" {
			req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(test.localIP)}))
		}
		req.Header.Set("Origin", test.origin)
		access := Access{Token: test.token}
		if test.trusted != "" {
			access.Clients = []netip.Addr{netip.MustParseAddr(test.trusted)}
			req.Header.Set("X-Forwarded-For", test.trusted)
		}
		w := httptest.NewRecorder()
		New(profiles, os.DirFS(t.TempDir()), access).ServeHTTP(w, req)
		if w.Code != test.code {
			t.Errorf("host %s at %s for peer %s, origin %q: got %d, want %d", test.host, test.localIP, test.peer, test.origin, w.Code, test.code)
		}
	}
}
