package android

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/limrun-inc/go-sdk/tunnel"
)

// instance refuses every token but the current one with a 403, on signaling, on its tunnels and on
// its HTTP API. Tunnels echo what they receive.
type instance struct {
	*httptest.Server
	mu      sync.Mutex
	token   string
	refused int
	conns   []*websocket.Conn
}

func newInstance(t *testing.T) *instance {
	i := &instance{token: "first"}
	upgrader := websocket.Upgrader{}
	i.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		given := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if given == "" {
			given = r.URL.Query().Get("token")
		}
		i.mu.Lock()
		valid := given == i.token
		if !valid {
			i.refused++
		}
		i.mu.Unlock()
		if !valid {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if !websocket.IsWebSocketUpgrade(r) {
			return
		}
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		i.mu.Lock()
		i.conns = append(i.conns, ws)
		i.mu.Unlock()
		for {
			kind, data, err := ws.ReadMessage()
			if err != nil || ws.WriteMessage(kind, data) != nil {
				return
			}
		}
	}))
	t.Cleanup(func() { i.drop(); i.Close() })
	return i
}

func (i *instance) current(context.Context) (string, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.token, nil
}

func (i *instance) refusals() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.refused
}

func (i *instance) drop() {
	i.mu.Lock()
	defer i.mu.Unlock()
	for _, ws := range i.conns {
		ws.Close()
	}
	i.conns = nil
}

// expireToken ends the current token's lifetime and drops every connection opened with it.
func (i *instance) expireToken() {
	i.mu.Lock()
	i.token = "second"
	i.mu.Unlock()
	i.drop()
}

func echo(t *testing.T, conn net.Conn, text string) {
	t.Helper()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(conn, text); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(text))
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != text {
		t.Fatalf("echo %q: got %q, %v", text, got, err)
	}
}

func waitFor(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

// signal returns a channel that closes when the watched state is first reported.
func signal[S comparable](subscribe func(func(S)) func(), want S) <-chan struct{} {
	done := make(chan struct{})
	var once sync.Once
	subscribe(func(state S) {
		if state == want {
			once.Do(func() { close(done) })
		}
	})
	return done
}

func TestClientAndADBTunnelRecoverAfterTheirTokenExpired(t *testing.T) {
	i := newInstance(t)
	c, err := NewClient(i.URL, "", WithTokenSource(i.current),
		WithADBURL("ws"+strings.TrimPrefix(i.URL, "http")+"/adb"), WithADBPath("true"),
		WithReconnect(6, 10*time.Millisecond, 20*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	adbTunnel, err := c.StartADBTunnel()
	if err != nil {
		t.Fatal(err)
	}
	defer adbTunnel.Close()
	adb, err := net.Dial("tcp", adbTunnel.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer adb.Close()
	echo(t, adb, "before")

	clientBack := signal(c.OnConnectionStateChange, ConnectionState("connected"))
	tunnelBack := signal(adbTunnel.OnConnectionStateChange, tunnel.Connected)
	i.expireToken()
	waitFor(t, "the client", clientBack)
	waitFor(t, "the ADB tunnel", tunnelBack)

	// The local adb connection is the same one, so adb never sees the drop.
	echo(t, adb, "after")
	res, err := c.http.Do(context.Background(), http.MethodGet, i.URL, nil, "", -1)
	if err != nil {
		t.Fatalf("HTTP request after renewal: %v", err)
	}
	res.Body.Close()
	if n := i.refusals(); n != 0 {
		t.Errorf("the instance refused %d requests, want none", n)
	}
}

func TestReconnectRetriesWhenTheTokenSourceFails(t *testing.T) {
	i := newInstance(t)
	var mu sync.Mutex
	failures := 0
	source := func(ctx context.Context) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if failures > 0 {
			failures--
			// The text reads like a refused upgrade, which would be final.
			return "", errors.New("unexpected status 429")
		}
		return i.current(ctx)
	}
	c, err := NewClient(i.URL, "", WithTokenSource(source), WithReconnect(6, 10*time.Millisecond, 20*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	forward, err := tunnel.StartTCP(context.Background(), "ws"+strings.TrimPrefix(i.URL, "http"), "", "", 0,
		tunnel.TCPOptions{Mode: "multiplexed", TokenSource: source, ReconnectDelay: 10 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer forward.Close()
	single, err := tunnel.StartTCP(context.Background(), "ws"+strings.TrimPrefix(i.URL, "http"), "", "", 0,
		tunnel.TCPOptions{Mode: "singleton", TokenSource: source, ReconnectDelay: 10 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer single.Close()
	conn, err := net.Dial("tcp", single.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	echo(t, conn, "before")

	clientBack := signal(c.OnConnectionStateChange, ConnectionState("connected"))
	forwardBack := signal(forward.OnConnectionStateChange, tunnel.Connected)
	mu.Lock()
	failures = 6
	mu.Unlock()
	i.expireToken()
	waitFor(t, "the client", clientBack)
	waitFor(t, "the tunnel", forwardBack)
	echo(t, conn, "after")
}
