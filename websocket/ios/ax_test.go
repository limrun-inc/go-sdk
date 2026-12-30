package ios

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestAXActions(t *testing.T) {
	var mu sync.Mutex
	var signals []string
	c := fixtureClient(t, func(ws *websocket.Conn, req map[string]json.RawMessage) {
		id := field(req, "id")
		delete(req, "id")
		raw, _ := json.Marshal(req)
		mu.Lock()
		signals = append(signals, string(raw))
		mu.Unlock()
		reply := map[string]any{"id": id, "type": "axPerformResult"}
		var sel map[string]any
		_ = json.Unmarshal(req["selector"], &sel)
		switch {
		case sel["label"] == "Spinner":
			reply["error"], reply["code"] = "no element matched within 1s", "timeout"
		case sel["label"] == "Static":
			reply["error"], reply["code"] = `"Static" has no custom action "Delete"`, "action_failed"
		case string(req["gone"]) == "true":
			reply["element"] = nil
		default:
			reply["element"] = map[string]any{
				"type": "Cell", "role": "AXCell", "role_description": "cell", "AXLabel": "Groceries",
				"AXFrame": "{{0, 100}, {402, 44}}", "frame": map[string]any{"x": 0, "y": 100, "width": 402, "height": 44},
				"enabled": true, "pid": 7, "traits": []string{"button"}, "custom_actions": []string{"Delete", "Pin"},
				"content_required": false,
			}
		}
		_ = ws.WriteJSON(reply)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	row := AccessibilitySelector{Label: "Groceries"}
	label := "Groceries"
	wantElement := ElementTreeNode{
		Type: "Cell", Role: "AXCell", RoleDescription: "cell", AXLabel: &label, AXFrame: "{{0, 100}, {402, 44}}",
		Frame: ElementTreeFrame{Y: 100, Width: 402, Height: 44}, Enabled: true, PID: 7,
		Traits: []string{"button"}, CustomActions: []string{"Delete", "Pin"},
	}
	var wantSignals []string
	for _, step := range []struct {
		call   func() (*ElementTreeNode, error)
		signal string
	}{
		{func() (*ElementTreeNode, error) { return c.AXPress(ctx, row) }, `{"action":"press","selector":{"label":"Groceries"},"type":"axPerform"}`},
		{func() (*ElementTreeNode, error) { return c.AXIncrement(ctx, row) }, `{"action":"increment","selector":{"label":"Groceries"},"type":"axPerform"}`},
		{func() (*ElementTreeNode, error) { return c.AXDecrement(ctx, row) }, `{"action":"decrement","selector":{"label":"Groceries"},"type":"axPerform"}`},
		{func() (*ElementTreeNode, error) { return c.AXCustom(ctx, row, "Delete") }, `{"action":"custom","name":"Delete","selector":{"label":"Groceries"},"type":"axPerform"}`},
		{func() (*ElementTreeNode, error) { return c.AXCancel(ctx, row) }, `{"action":"cancel","selector":{"label":"Groceries"},"type":"axPerform"}`},
		{func() (*ElementTreeNode, error) { return c.AXScrollToVisible(ctx, row) }, `{"action":"scrollToVisible","selector":{"label":"Groceries"},"type":"axPerform"}`},
		{func() (*ElementTreeNode, error) { return c.AXScrollPage(ctx, row, ScrollDown) }, `{"action":"scrollPage","direction":"down","selector":{"label":"Groceries"},"type":"axPerform"}`},
		{func() (*ElementTreeNode, error) { return c.AXWaitForElement(ctx, row) }, `{"action":"waitForElement","selector":{"label":"Groceries"},"timeoutMs":10000,"type":"axPerform"}`},
	} {
		got, err := step.call()
		if err != nil || got == nil || !reflect.DeepEqual(*got, wantElement) {
			t.Errorf("%s = %+v, %v", step.signal, got, err)
		}
		wantSignals = append(wantSignals, step.signal)
	}

	gone, err := c.AXWaitForElement(ctx, row, AXWaitForElementOptions{Gone: true, Timeout: 5 * time.Second})
	if err != nil || gone != nil {
		t.Errorf("AXWaitForElement gone = %+v, %v", gone, err)
	}
	var rejected *CommandError
	_, err = c.AXWaitForElement(ctx, AccessibilitySelector{Label: "Spinner"}, AXWaitForElementOptions{Timeout: time.Second})
	if !errors.As(err, &rejected) || rejected.Code != "timeout" {
		t.Errorf("AXWaitForElement timing out err = %#v", err)
	}
	_, err = c.AXCustom(ctx, AccessibilitySelector{Label: "Static"}, "Delete")
	if !errors.As(err, &rejected) || rejected.Code != "action_failed" || !strings.Contains(err.Error(), "no custom action") {
		t.Errorf("AXCustom without the action err = %#v", err)
	}

	wantSignals = append(wantSignals,
		`{"action":"waitForElement","gone":true,"selector":{"label":"Groceries"},"timeoutMs":5000,"type":"axPerform"}`,
		`{"action":"waitForElement","selector":{"label":"Spinner"},"timeoutMs":1000,"type":"axPerform"}`,
		`{"action":"custom","name":"Delete","selector":{"label":"Static"},"type":"axPerform"}`,
	)
	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(signals, wantSignals) {
		t.Errorf("signals =\n%s\nwant\n%s", strings.Join(signals, "\n"), strings.Join(wantSignals, "\n"))
	}
}
