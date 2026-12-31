package android

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func installClient(t *testing.T, handle func(*websocket.Conn, map[string]any)) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ws" {
			t.Errorf("unexpected HTTP call: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			var req map[string]any
			if ws.ReadJSON(&req) != nil {
				return
			}
			handle(ws, req)
		}
	}))
	t.Cleanup(server.Close)
	client, err := NewClient(server.URL, "test", WithReconnect(0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

func installReply(id any, result, message string) map[string]any {
	reply := map[string]any{"type": "appInstallation", "id": id, "result": result}
	if result == "success" {
		reply["packageName"] = "com.example.app"
	} else {
		reply["message"] = message
	}
	return reply
}

func TestInstallAppSources(t *testing.T) {
	frames := make(chan map[string]any, 3)
	client := installClient(t, func(ws *websocket.Conn, req map[string]any) {
		frames <- req
		if req["assetName"] == "denied.apk" {
			_ = ws.WriteJSON(installReply(req["id"], "failure", "asset read denied"))
			return
		}
		_ = ws.WriteJSON(installReply(req["id"], "success", ""))
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := client.InstallAppByName(ctx, "team/app:prod+版本.apk", nil); err != nil {
		t.Fatal(err)
	}
	installed, err := client.InstallApp(ctx, "https://storage.example/app.apk", &AppInstallationOptions{MD5: "abc"})
	if err != nil {
		t.Fatal(err)
	}
	if installed.PackageName != "com.example.app" {
		t.Fatalf("package name: %q", installed.PackageName)
	}
	if _, err := client.InstallAppByName(ctx, "denied.apk", nil); err == nil || !strings.Contains(err.Error(), "read denied") {
		t.Fatalf("denial: %v", err)
	}
	named, url, denied := <-frames, <-frames, <-frames
	if named["assetName"] != "team/app:prod+版本.apk" || named["urls"] != nil || named["md5List"] != nil {
		t.Fatalf("named: %v", named)
	}
	if !reflect.DeepEqual(url["urls"], []any{"https://storage.example/app.apk"}) || !reflect.DeepEqual(url["md5List"], []any{"abc"}) || url["assetName"] != nil {
		t.Fatalf("url: %v", url)
	}
	if named["id"] == url["id"] || url["id"] == denied["id"] {
		t.Fatalf("IDs: %v %v %v", named, url, denied)
	}
	if _, err := new(Client).InstallAppByName(ctx, "", nil); err == nil {
		t.Fatal("accepted empty asset name")
	}
}

func TestInstallAppCorrelation(t *testing.T) {
	for _, mode := range []string{"name", "url"} {
		t.Run(mode, func(t *testing.T) {
			firstReceived := make(chan struct{})
			var first map[string]any
			client := installClient(t, func(ws *websocket.Conn, req map[string]any) {
				if first == nil {
					first = req
					close(firstReceived)
					return
				}
				_ = ws.WriteJSON(installReply(req["id"], "success", ""))
				_ = ws.WriteJSON(installReply(first["id"], "failure", "first failed"))
			})
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			install := func() error {
				var err error
				if mode == "name" {
					_, err = client.InstallAppByName(ctx, "same.apk", nil)
				} else {
					_, err = client.InstallApp(ctx, "https://storage.example/same.apk", nil)
				}
				return err
			}
			firstDone := make(chan error, 1)
			go func() { firstDone <- install() }()
			select {
			case <-firstReceived:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if err := install(); err != nil {
				t.Fatalf("second: %v", err)
			}
			if err := <-firstDone; err == nil || err.Error() != "first failed" {
				t.Fatalf("first: %v", err)
			}
		})
	}
}

func TestInstallAppLateReplyCannotCompleteRetry(t *testing.T) {
	var first map[string]any
	client := installClient(t, func(ws *websocket.Conn, req map[string]any) {
		if first == nil {
			first = req
			return
		}
		_ = ws.WriteJSON(installReply(first["id"], "success", ""))
		_ = ws.WriteJSON(installReply(req["id"], "failure", "retry failed"))
	})
	url := "https://storage.example/same.apk"
	if _, err := client.InstallApp(context.Background(), url, &AppInstallationOptions{Timeout: 30 * time.Millisecond}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
	if _, err := client.InstallApp(context.Background(), url, &AppInstallationOptions{Timeout: time.Second}); err == nil || err.Error() != "retry failed" {
		t.Fatalf("retry: %v", err)
	}
}

func TestInstallAppDisconnect(t *testing.T) {
	client := installClient(t, func(ws *websocket.Conn, _ map[string]any) { ws.Close() })
	_, err := client.InstallAppByName(context.Background(), "app.apk", &AppInstallationOptions{Timeout: time.Second})
	if err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("disconnect: %v", err)
	}
}
