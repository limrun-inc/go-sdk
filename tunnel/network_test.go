package tunnel

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/net/dns/dnsmessage"
)

func wsURL(s string) string { return "ws" + strings.TrimPrefix(s, "http") }

func TestDestinationHandshakeLimitExcludesTheTokenSource(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	const limit = 200 * time.Millisecond
	_, err := StartDestinationTCP(context.Background(), wsURL(server.URL), "", DestinationOptions{
		Selectors:        []string{"127.0.0.1:80"},
		HandshakeTimeout: limit,
		TokenSource: func(context.Context) (string, error) {
			time.Sleep(limit + 50*time.Millisecond)
			return "fresh", nil
		},
	})
	if err == nil || UpgradeStatus(err.Error()) != http.StatusNotFound {
		t.Fatalf("error = %v, want the server's 404", err)
	}
}

func TestRejectedWebSocketUpgradeRetainsStatus(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		for _, body := range []string{"", "upgrade rejected"} {
			t.Run(fmt.Sprintf("%d/body=%t", status, body != ""), func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(status)
					fmt.Fprint(w, body)
				}))
				defer server.Close()
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				conn, err := dialWebSocket(ctx, wsURL(server.URL), "expired", nil, nil)
				if conn != nil {
					conn.Close()
				}
				if err == nil {
					t.Fatal("expected the server to reject the upgrade")
				}
				// Both connector retry policy and instance tunnel retry policy must
				// recognize errors produced by the actual WebSocket dialer.
				if got := UpgradeStatus(err.Error()); got != status {
					t.Errorf("status=%d, want %d: %v", got, status, err)
				}
				if got, want := IsNonRetryableError(err.Error()), status >= 400 && status < 500; got != want {
					t.Errorf("non-retryable=%t, want %t: %v", got, want, err)
				}
			})
		}
	}
}

func TestDestinationCreditAndHalfClose(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	local := make(chan string, 1)
	go func() {
		conn, e := listener.Accept()
		if e != nil {
			return
		}
		defer conn.Close()
		conn.Write([]byte("abcd"))
		conn.(*net.TCPConn).CloseWrite()
		data, _ := io.ReadAll(conn)
		local <- string(data)
	}()
	complete := make(chan error, 1)
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, e := upgrader.Upgrade(w, r, nil)
		if e != nil {
			complete <- e
			return
		}
		defer ws.Close()
		ws.SetReadDeadline(time.Now().Add(4 * time.Second))
		_, data, e := ws.ReadMessage()
		if e != nil {
			complete <- e
			return
		}
		start, e := DecodeClientMessage(data)
		if e != nil {
			complete <- e
			return
		}
		selectors, e := ParseSelectors(start.SelectorValues, ValidateOptions{})
		if e != nil {
			complete <- e
			return
		}
		hash, _ := ConfigHashWithInspection(selectors, start.Inspection)
		ready, _ := EncodeServerMessage(ServerMessage{Type: "ready", Version: Version, TunnelID: "tunnel-test", ConfigHash: hash, Selectors: SelectorReports(selectors)})
		ws.WriteMessage(websocket.TextMessage, ready)
		open, _ := EncodeServerMessage(ServerMessage{Type: "open", ConnID: 0, SelectorID: "selector-1", Host: "127.0.0.1", Port: port, Window: 2, Transport: TCPTransport()})
		ws.WriteMessage(websocket.TextMessage, open)
		_, data, e = ws.ReadMessage()
		if e != nil {
			complete <- e
			return
		}
		ack, e := DecodeClientMessage(data)
		if e != nil || ack.Type != "openOk" {
			complete <- fmt.Errorf("open ack: %s %v", data, e)
			return
		}
		ws.WriteMessage(websocket.BinaryMessage, encodeMessage(0, []byte("up")))
		fin, _ := EncodeServerMessage(ServerMessage{Type: "fin", ConnID: 0})
		ws.WriteMessage(websocket.TextMessage, fin)
		received := ""
		for {
			kind, data, e := ws.ReadMessage()
			if e != nil {
				complete <- e
				return
			}
			if kind == websocket.BinaryMessage {
				id, payload, e := DecodeDataFrame(data)
				if e != nil || id != 0 || len(payload) > 2 {
					complete <- fmt.Errorf("invalid credit-limited frame %x", data)
					return
				}
				received += string(payload)
				update, _ := EncodeServerMessage(ServerMessage{Type: "windowUpdate", ConnID: 0, Increment: 2})
				ws.WriteMessage(websocket.TextMessage, update)
			} else {
				m, e := DecodeClientMessage(data)
				if e != nil {
					complete <- e
					return
				}
				if m.Type == "fin" {
					if received != "abcd" {
						complete <- fmt.Errorf("data %q", received)
					} else {
						complete <- nil
					}
					return
				}
			}
		}
	}))
	defer server.Close()
	tunnel, err := StartDestinationTCP(ctx, wsURL(server.URL), "token", DestinationOptions{Selectors: []string{fmt.Sprintf("127.0.0.1:%d", port)}})
	if err != nil {
		t.Fatal(err)
	}
	defer tunnel.Close()
	select {
	case err = <-complete:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case got := <-local:
		if got != "up" {
			t.Fatalf("local got %q", got)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
func TestDestinationReachesANameWhoseServiceListensOnOneAddress(t *testing.T) {
	// The service listens on 127.0.0.1 only, while the name resolves to ::1 first.
	resolver := net.DefaultResolver
	net.DefaultResolver = loopbackResolver()
	defer func() { net.DefaultResolver = resolver }()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	acks := make(chan ClientMessage, 1)
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		_, data, _ := ws.ReadMessage()
		start, _ := DecodeClientMessage(data)
		selectors, _ := ParseSelectors(start.SelectorValues, ValidateOptions{})
		hash, _ := ConfigHashWithInspection(selectors, start.Inspection)
		ready, _ := EncodeServerMessage(ServerMessage{Type: "ready", Version: Version, TunnelID: "tunnel-test", ConfigHash: hash, Selectors: SelectorReports(selectors)})
		ws.WriteMessage(websocket.TextMessage, ready)
		open, _ := EncodeServerMessage(ServerMessage{Type: "open", ConnID: 0, SelectorID: "selector-2", Host: "app.localhost", Port: port, Window: 2, Transport: TCPTransport()})
		ws.WriteMessage(websocket.TextMessage, open)
		if _, data, err = ws.ReadMessage(); err == nil {
			ack, _ := DecodeClientMessage(data)
			acks <- ack
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tunnel, err := StartDestinationTCP(ctx, wsURL(server.URL), "token", DestinationOptions{Selectors: []string{fmt.Sprintf("localhost:%d", port), "app.localhost"}})
	if err != nil {
		t.Fatal(err)
	}
	defer tunnel.Close()
	select {
	case ack := <-acks:
		if ack.Type != "openOk" || ack.TransportResult.RemoteAddress != "127.0.0.1" {
			t.Fatalf("the open was answered with %+v, want openOk from 127.0.0.1", ack)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestConnectDestinationMovesOnFromAnAddressThatNeverAnswers(t *testing.T) {
	// The proxy stands in for the network: it never answers for the first address.
	silent := make(chan struct{})
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "192.0.2.1:80" {
			<-silent
			return
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
	}))
	defer proxy.Close()
	defer close(silent)
	t.Setenv("http_proxy", proxy.URL)
	t.Setenv("no_proxy", "none.invalid")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	conn, address, err := connectDestination(ctx, []string{"192.0.2.1", "192.0.2.2"}, "app.corp.example", 80, "http")
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if address != "192.0.2.2" {
		t.Fatalf("connected to %s, want 192.0.2.2", address)
	}
}

// loopbackResolver answers every name with ::1 and 127.0.0.1, as macOS does for names under localhost.
func loopbackResolver() *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			// A pipe is no packet connection, so queries have the length prefix of DNS over TCP.
			var length [2]byte
			if _, err := io.ReadFull(server, length[:]); err != nil {
				return
			}
			packed := make([]byte, binary.BigEndian.Uint16(length[:]))
			if _, err := io.ReadFull(server, packed); err != nil {
				return
			}
			var message dnsmessage.Message
			if err := message.Unpack(packed); err != nil {
				return
			}
			question := message.Questions[0]
			header := dnsmessage.ResourceHeader{Name: question.Name, Type: question.Type, Class: question.Class}
			message.Response, message.Additionals = true, nil
			switch question.Type {
			case dnsmessage.TypeA:
				message.Answers = []dnsmessage.Resource{{Header: header, Body: &dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}}}}
			case dnsmessage.TypeAAAA:
				message.Answers = []dnsmessage.Resource{{Header: header, Body: &dnsmessage.AAAAResource{AAAA: [16]byte{15: 1}}}}
			}
			answer, err := message.Pack()
			if err != nil {
				return
			}
			server.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(answer))), answer...))
		}()
		return client, nil
	}}
}

func TestSingletonReconnectKeepsSession(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var connections atomic.Int32
	ids := make(chan string, 2)
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, e := upgrader.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer ws.Close()
		ids <- r.URL.Query().Get("sessionId")
		n := connections.Add(1)
		ws.WriteMessage(websocket.BinaryMessage, []byte(fmt.Sprint(n)))
		if n == 1 {
			return
		}
		for {
			kind, data, e := ws.ReadMessage()
			if e != nil {
				return
			}
			ws.WriteMessage(kind, data)
		}
	}))
	defer server.Close()
	tunnel, err := StartTCP(ctx, wsURL(server.URL), "token", "", 0, TCPOptions{ReconnectDelay: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer tunnel.Close()
	if !tunnel.Address.IP.IsLoopback() {
		t.Fatal(tunnel.Address)
	}
	conn, err := net.Dial("tcp", tunnel.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(4 * time.Second))
	two := make([]byte, 2)
	if _, err = io.ReadFull(conn, two); err != nil {
		t.Fatal(err)
	}
	if string(two) != "12" {
		t.Fatal(string(two))
	}
	first, second := <-ids, <-ids
	if first == "" || first != second {
		t.Fatalf("session IDs %q %q", first, second)
	}
	conn.Write([]byte("roundtrip"))
	data := make([]byte, 9)
	if _, err = io.ReadFull(conn, data); err != nil || string(data) != "roundtrip" {
		t.Fatalf("echo: %q %v", data, err)
	}
	tunnel.Close()
	if _, err = net.DialTimeout("tcp", tunnel.Addr(), 100*time.Millisecond); err == nil {
		t.Fatal("listener remains open")
	}
}
func TestReverseCloseDrainsPendingPayload(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	received := make(chan string, 1)
	go func() {
		c, e := listener.Accept()
		if e != nil {
			return
		}
		defer c.Close()
		b, _ := io.ReadAll(c)
		received <- string(b)
	}()
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, e := upgrader.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer ws.Close()
		ws.WriteJSON(map[string]any{"type": "ready", "remoteHost": "127.0.0.1", "remotePort": 57090})
		ws.WriteMessage(websocket.BinaryMessage, encodeMessage(7, []byte("payload before FIN")))
		ws.WriteMessage(websocket.BinaryMessage, EncodeConnectionHeader(7))
		for {
			if _, _, e = ws.ReadMessage(); e != nil {
				return
			}
		}
	}))
	defer server.Close()
	tunnel, e := StartReverseTCP(ctx, wsURL(server.URL), "token", ReverseTCPOptions{LocalPort: listener.Addr().(*net.TCPAddr).Port})
	if e != nil {
		t.Fatal(e)
	}
	defer tunnel.Close()
	select {
	case got := <-received:
		if got != "payload before FIN" {
			t.Fatalf("got %q", got)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
func TestForwardProxyIsLimitedToConfiguredDestination(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.String() != "/runner/status?q=1" || r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("upstream %s %v", r.URL, r.Header)
		}
		w.Write([]byte("ok"))
	}))
	defer upstream.Close()
	proxy, e := StartForwardHTTPProxy(ForwardHTTPProxyOptions{MatchPort: 7001, RemoteBaseURL: upstream.URL + "/runner", Headers: http.Header{"Authorization": []string{"Bearer token"}}})
	if e != nil {
		t.Fatal(e)
	}
	defer proxy.Close()
	for _, tc := range []struct {
		target string
		status int
	}{{"http://127.0.0.1:7001/status?q=1", 200}, {"http://example.com:7001/status", 403}, {"http://127.0.0.1:9999/status", 403}} {
		conn, e := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", proxy.Port))
		if e != nil {
			t.Fatal(e)
		}
		fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: ignored\r\nConnection: close\r\n\r\n", tc.target)
		data, _ := io.ReadAll(conn)
		conn.Close()
		if !strings.HasPrefix(string(data), fmt.Sprintf("HTTP/1.1 %d", tc.status)) {
			t.Fatalf("%s: %s", tc.target, data)
		}
	}
}
func TestInspectionRejectsMalformedFrames(t *testing.T) {
	for _, frame := range []string{`{"type":"body","requestId":"r","data":{"direction":"response","encoding":"base64","chunk":"Zh=="}}`, `{"type":"body","sequence":2,"requestId":"r","data":{"direction":"response","encoding":"base64","chunk":"Zg=="}}`, `{"type":"complete","requestId":"r","data":{}}`} {
		if _, err := DecodeInspectionSSEEvent("1", frame); err == nil {
			t.Fatalf("accepted %s", frame)
		}
	}
	good := map[string]any{"type": "body", "requestId": "r", "data": map[string]any{"direction": "response", "encoding": "base64", "chunk": "Zg=="}}
	raw, _ := json.Marshal(good)
	event, e := DecodeInspectionSSEEvent("1", string(raw))
	if e != nil || string(event.Body) != "f" {
		t.Fatalf("%v %v", event, e)
	}
}

func TestFollowInspectionEventsKeepsTheTokenOutOfErrors(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	endpoint := server.URL + "/session/network/events?token=stream-secret"
	server.Close()
	errs := make(chan error, 1)
	stream := FollowInspectionEvents(context.Background(), endpoint, InspectionStreamOptions{OnError: func(err error) {
		select {
		case errs <- err:
		default:
		}
	}})
	defer stream.Close()
	select {
	case err := <-errs:
		if strings.Contains(err.Error(), "stream-secret") {
			t.Errorf("the stream error carries the token: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stream reported no error")
	}
}

func TestMultiplexedSlowReaderGetsResponseAfterRemoteClose(t *testing.T) {
	const size = 8 << 20
	received := make(chan string, 4)
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			_, data, err := ws.ReadMessage()
			if err != nil {
				return
			}
			id, payload, _ := decodeMessage(data)
			if len(payload) == 0 {
				continue
			}
			received <- string(payload)
			chunk := make([]byte, 64<<10)
			for sent := 0; sent < size; sent += len(chunk) {
				_ = ws.WriteMessage(websocket.BinaryMessage, encodeMessage(id, chunk))
			}
			_ = ws.WriteMessage(websocket.BinaryMessage, EncodeConnectionHeader(id))
			// A reply on the closed connection, as when client data crosses the close.
			_ = ws.WriteMessage(websocket.BinaryMessage, encodeMessage(id, []byte("stray")))
		}
	}))
	defer server.Close()
	tcp, err := StartTCP(context.Background(), wsURL(server.URL), "test", "", 0, TCPOptions{Mode: "multiplexed"})
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	conn, err := net.Dial("tcp", tcp.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write([]byte("request")); err != nil {
		t.Fatal(err)
	}
	<-received
	// Long enough for the whole response and the close signal to reach the tunnel.
	time.Sleep(500 * time.Millisecond)
	if _, err := conn.Write([]byte("late")); err != nil {
		t.Fatal(err)
	}
	if err := conn.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if n, err := io.Copy(io.Discard, conn); err != nil || n != size {
		t.Fatalf("read %d of %d bytes: %v", n, size, err)
	}
	select {
	case data := <-received:
		t.Fatalf("the remote side got %q on a connection it had closed", data)
	default:
	}
}
