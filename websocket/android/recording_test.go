package android

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestSpeakerRecordingAndAudioOptions(t *testing.T) {
	frames := make(chan map[string]json.RawMessage, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/files" {
			if r.Header.Get("Authorization") != "Bearer test" || r.URL.Query().Get("path") != "/data/local/tmp/recordings/speaker_spk-1.wav" {
				t.Errorf("unexpected download: %s, auth=%s", r.URL, r.Header.Get("Authorization"))
			}
			_, _ = w.Write([]byte("WAV data"))
			return
		}
		ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			var req map[string]json.RawMessage
			if ws.ReadJSON(&req) != nil {
				return
			}
			frames <- req
			var id, kind string
			_ = json.Unmarshal(req["id"], &id)
			_ = json.Unmarshal(req["type"], &kind)
			_ = ws.WriteJSON(map[string]any{"type": kind + "Result", "id": id, "payload": map[string]any{"recordingId": "spk-1"}})
		}
	}))
	defer srv.Close()
	c, err := NewClient(srv.URL, "test", WithReconnect(0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	noAudio := false
	if err := c.StartRecording(ctx, &RecordingOptions{Audio: &noAudio}); err != nil {
		t.Fatal(err)
	}
	if frame := <-frames; string(frame["audio"]) != "false" {
		t.Fatalf("lost opt-out: %v", frame)
	}
	if _, err := c.StartRecordingSession(ctx, &RecordingOptions{Audio: &noAudio}); err != nil {
		t.Fatal(err)
	}
	if frame := <-frames; string(frame["audio"]) != "false" {
		t.Fatalf("lost session opt-out: %v", frame)
	}
	id, err := c.StartSpeakerRecording(ctx, &SpeakerRecordingOptions{RecordingID: "spk-1"})
	if err != nil || id != "spk-1" {
		t.Fatalf("start %s %v", id, err)
	}
	if frame := <-frames; string(frame["recordingId"]) != `"spk-1"` {
		t.Fatalf("lost ID: %v", frame)
	}
	path := filepath.Join(t.TempDir(), "speaker.wav")
	if _, err := c.StopSpeakerRecording(ctx, "", &SpeakerRecordingDestination{LocalPath: path}); err != nil {
		t.Fatal(err)
	}
	if frame := <-frames; frame["recordingId"] != nil {
		t.Fatal("implicit stop sent an ID")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "WAV data" {
		t.Fatalf("download %q %v", data, err)
	}
	if _, err := c.StartSpeakerRecording(ctx, &SpeakerRecordingOptions{RecordingID: "../bad"}); err == nil {
		t.Fatal("accepted unsafe ID")
	}
	if _, err := c.StopSpeakerRecording(ctx, "../bad", nil); err == nil {
		t.Fatal("accepted unsafe stop ID")
	}
	if len(frames) != 0 {
		t.Fatal("sent invalid ID")
	}
}
