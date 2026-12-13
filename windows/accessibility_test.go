package windows_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/limrun-inc/go-sdk/windows"
)

// notepadTree is a Windows instance's elementTree reply for Notepad, maximized,
// in the shape the instance writes it: every node carries children, empty or
// not.
const notepadTree = `[{"ControlType":"Window","LocalizedControlType":"window","Name":"Untitled - Notepad","ClassName":"Notepad","WindowVisualState":"Maximized","IsEnabled":true,"ProcessId":4140,"actions":["raise","setWindowState","setFrame"],"frame":{"x":0,"y":0,"width":1280,"height":760},"truncated":true,"children":[` +
	`{"ControlType":"Document","LocalizedControlType":"document","Value":"hello","Name":"Text Editor","AutomationId":"15","ClassName":"Edit","IsEnabled":true,"HasKeyboardFocus":true,"ProcessId":4140,"actions":["setValue"],"frame":{"x":8,"y":51,"width":1264,"height":680},"children":[]},` +
	`{"ControlType":"CheckBox","LocalizedControlType":"check box","ToggleState":"Indeterminate","Name":"Word Wrap","IsEnabled":true,"ProcessId":4140,"actions":["press"],"frame":{"x":10,"y":30,"width":90,"height":20},"children":[]},` +
	`{"ControlType":"Slider","LocalizedControlType":"slider","AriaRole":"slider","RangeValue":0,"Name":"Zoom","AcceleratorKey":"Ctrl+Plus","HelpText":"Text size","IsEnabled":true,"ProcessId":4140,"actions":["increment","decrement","setValue"],"frame":{"x":1100,"y":735,"width":120,"height":20},"children":[]},` +
	`{"ControlType":"Edit","LocalizedControlType":"edit","Name":"Password","IsPassword":true,"IsEnabled":true,"ProcessId":4140,"actions":["setValue"],"frame":{"x":200,"y":300,"width":200,"height":24},"children":[]},` +
	`{"ControlType":"MenuItem","LocalizedControlType":"menu item","Name":"Format","ExpandCollapseState":"Collapsed","IsEnabled":true,"ProcessId":4140,"actions":["expand","collapse"],"frame":{"x":80,"y":25,"width":50,"height":20},"children":[]}` +
	`]}]`

// notepadWindow is the window as an axPerform reply carries it, without its
// children.
var notepadWindow = map[string]any{
	"ControlType": "Window", "LocalizedControlType": "window", "Name": "Untitled - Notepad",
	"ClassName": "Notepad", "IsEnabled": true, "ProcessId": 4140, "WindowVisualState": "Normal",
	"actions": []string{"raise", "setWindowState", "setFrame"}, "children": []any{},
	"frame": map[string]any{"x": 0, "y": 0, "width": 1280, "height": 760},
}

// answerElementCommand answers the element commands as a Windows instance does.
func answerElementCommand(kind string, msg, result map[string]any) {
	switch kind {
	case "elementTree":
		result["json"] = notepadTree
		if msg["waitForIdleTimeoutMs"] != nil {
			result["idle"] = true
		}
	case "focusedElement":
		// The desktop holds focus, which counts as none.
		result["json"] = nil
	case "tapElement":
		result["elementLabel"], result["elementType"], result["method"] = "Text Editor", "Document", "click"
		if msg["activate"] == "ax" {
			result["method"] = "ax"
		}
	case "incrementElement", "decrementElement", "setElementValue":
		result["elementLabel"] = "Zoom"
	case "axPerform":
		window := map[string]any{}
		for k, v := range notepadWindow {
			window[k] = v
		}
		switch msg["action"] {
		case "setWindowState":
			window["WindowVisualState"] = map[any]string{"maximized": "Maximized", "fullScreen": "Maximized", "minimized": "Minimized"}[msg["state"]]
			if window["WindowVisualState"] == "" {
				window["WindowVisualState"] = "Normal"
			}
			result["element"] = window
		case "findText":
			result["ranges"] = []any{map[string]any{"location": 6, "length": 4, "frame": map[string]any{"x": 60, "y": 55, "width": 32, "height": 15}}}
		case "listMenuItems":
			if msg["bundleId"] == `C:\Windows\System32\mspaint.exe` {
				result["error"], result["code"] = `C:\Windows\System32\mspaint.exe is not running`, "element_not_found"
				break
			}
			result["menu"] = []any{
				map[string]any{"title": "Word Wrap", "enabled": true, "checked": true, "children": []any{}},
				map[string]any{"title": "Font...", "enabled": true, "children": []any{}},
			}
		case "selectMenuItem":
			result["path"] = []string{"Format", "Word Wrap"}
		case "waitForElement":
			if msg["gone"] == true {
				result["element"] = nil
				break
			}
			result["element"] = window
		default:
			result["element"] = window
		}
	}
}

// withoutEmptyChildren drops every empty children array, which a node leaves
// out when it encodes.
func withoutEmptyChildren(v any) any {
	switch v := v.(type) {
	case map[string]any:
		if kids, ok := v["children"].([]any); ok && len(kids) == 0 {
			delete(v, "children")
		}
		for k, x := range v {
			v[k] = withoutEmptyChildren(x)
		}
	case []any:
		for i, x := range v {
			v[i] = withoutEmptyChildren(x)
		}
	}
	return v
}

func TestElementTreeAndElementCommands(t *testing.T) {
	ctx := context.Background()
	srv, _, signals := guest(t)
	c := connect(t, srv.URL)

	raw, err := c.ElementTree(ctx, nil)
	if err != nil || raw != notepadTree {
		t.Fatalf("ElementTree = %q, %v", raw, err)
	}
	tree, err := c.ElementTreeNodes(ctx, &windows.AccessibilityPoint{X: 640, Y: 400})
	if err != nil {
		t.Fatal(err)
	}
	if len(tree) != 1 || len(tree[0].Children) != 5 {
		t.Fatalf("ElementTreeNodes = %+v", tree)
	}
	window := tree[0]
	if window.WindowVisualState != "Maximized" || window.ControlType != "Window" || *window.Name != "Untitled - Notepad" || *window.ClassName != "Notepad" || !window.Truncated {
		t.Errorf("window = %+v", window)
	}
	editor, check, slider, password, menu := window.Children[0], window.Children[1], window.Children[2], window.Children[3], window.Children[4]
	if *editor.Value != "hello" || *editor.AutomationID != "15" || !editor.HasKeyboardFocus || editor.ProcessID != 4140 || editor.Frame != (windows.ElementTreeFrame{X: 8, Y: 51, Width: 1264, Height: 680}) {
		t.Errorf("editor = %+v", editor)
	}
	// A slider at its minimum still carries its value.
	if check.ToggleState != "Indeterminate" || slider.RangeValue == nil || *slider.RangeValue != 0 || *slider.AriaRole != "slider" || *slider.AcceleratorKey != "Ctrl+Plus" || *slider.HelpText != "Text size" {
		t.Errorf("checkbox and slider = %+v, %+v", check, slider)
	}
	if !password.IsPassword || password.Value != nil {
		t.Errorf("password field = %+v", password)
	}
	if menu.ExpandCollapseState != "Collapsed" || editor.ExpandCollapseState != "" || !reflect.DeepEqual(menu.Actions, []string{"expand", "collapse"}) {
		t.Errorf("menu item = %+v", menu)
	}
	// Every key of the instance's nodes survives a round trip.
	var want, got any
	again, _ := json.Marshal(tree)
	_ = json.Unmarshal([]byte(notepadTree), &want)
	_ = json.Unmarshal(again, &got)
	if !reflect.DeepEqual(got, withoutEmptyChildren(want)) {
		t.Errorf("round trip =\n%s\nwant\n%s", again, notepadTree)
	}

	read, err := c.ReadElementTree(ctx, nil, windows.ElementTreeOptions{VisibleOnly: true, WaitForIdleTimeout: 2 * time.Second})
	if err != nil || read.Idle == nil || !*read.Idle || len(read.Tree) != 1 {
		t.Fatalf("ReadElementTree = %+v, %v", read, err)
	}
	if focused, err := c.FocusedElement(ctx); err != nil || focused.Element != nil {
		t.Errorf("FocusedElement with the desktop focused = %+v, %v", focused, err)
	}
	tapped, err := c.TapElement(ctx, windows.Selector{AutomationID: "15"})
	if err != nil || *tapped != (windows.TapElementResult{Method: "click", ElementLabel: "Text Editor", ElementType: "Document"}) {
		t.Errorf("TapElement = %+v, %v", tapped, err)
	}
	if tapped, err := c.TapElement(ctx, windows.Selector{Name: "Cancel", ControlType: "Button"}, windows.TapElementOptions{Activate: "ax"}); err != nil || tapped.Method != "ax" {
		t.Errorf("TapElement ax = %+v, %v", tapped, err)
	}
	if up, err := c.IncrementElement(ctx, windows.Selector{Name: "Zoom"}); err != nil || up.ElementLabel != "Zoom" {
		t.Errorf("IncrementElement = %+v, %v", up, err)
	}
	if _, err := c.SetElementValue(ctx, "typed"); err != nil {
		t.Fatal(err)
	}

	wantSignals := []string{
		`{"type":"elementTree"}`,
		`{"point":{"x":640,"y":400},"type":"elementTree"}`,
		`{"type":"elementTree","visibleOnly":true,"waitForIdleTimeoutMs":2000}`,
		`{"type":"focusedElement"}`,
		`{"selector":{"AutomationId":"15"},"type":"tapElement"}`,
		`{"activate":"ax","selector":{"ControlType":"Button","Name":"Cancel"},"type":"tapElement"}`,
		`{"selector":{"Name":"Zoom"},"type":"incrementElement"}`,
		`{"text":"typed","type":"setElementValue"}`,
	}
	if got := signals(); !reflect.DeepEqual(got, wantSignals) {
		t.Errorf("signals =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(wantSignals, "\n"))
	}
}

func TestAXActionsOnWindows(t *testing.T) {
	ctx := context.Background()
	srv, _, signals := guest(t)
	c := connect(t, srv.URL)
	notepad := windows.Selector{ControlType: "Window", NameContains: "Notepad"}
	type node = *windows.ElementTreeNode

	var wantSignals []string
	for _, step := range []struct {
		call      func() (node, error)
		signal    string
		maximized bool
	}{
		{call: func() (node, error) { return c.AXPress(ctx, notepad) }, signal: `{"action":"press","selector":{"ControlType":"Window","NameContains":"Notepad"},"type":"axPerform"}`},
		{call: func() (node, error) { return c.AXRaise(ctx, notepad) }, signal: `{"action":"raise","selector":{"ControlType":"Window","NameContains":"Notepad"},"type":"axPerform"}`},
		{call: func() (node, error) { return c.AXShowMenu(ctx, notepad) }, signal: `{"action":"showMenu","selector":{"ControlType":"Window","NameContains":"Notepad"},"type":"axPerform"}`},
		{call: func() (node, error) { return c.AXExpand(ctx, notepad) }, signal: `{"action":"expand","selector":{"ControlType":"Window","NameContains":"Notepad"},"type":"axPerform"}`},
		{call: func() (node, error) { return c.AXSelect(ctx, notepad, false) }, signal: `{"action":"select","selected":false,"selector":{"ControlType":"Window","NameContains":"Notepad"},"type":"axPerform"}`},
		{call: func() (node, error) { return c.AXSelectText(ctx, nil, 6, 4) }, signal: `{"action":"selectText","length":4,"location":6,"type":"axPerform"}`},
		{call: func() (node, error) { return c.AXReplaceText(ctx, nil, "FROM") }, signal: `{"action":"replaceText","text":"FROM","type":"axPerform"}`},
		// An empty Value still selects: a field whose text is empty.
		{call: func() (node, error) {
			empty := ""
			return c.AXFocus(ctx, windows.Selector{ControlType: "Edit", Value: &empty})
		}, signal: `{"action":"focus","selector":{"ControlType":"Edit","Value":""},"type":"axPerform"}`},
		{
			call: func() (node, error) {
				return c.AXSetFrame(ctx, notepad, windows.Rect{X: 50, Y: 50, Width: 700, Height: 500})
			},
			signal: `{"action":"setFrame","frame":{"height":500,"width":700,"x":50,"y":50},"selector":{"ControlType":"Window","NameContains":"Notepad"},"type":"axPerform"}`,
		},
		{
			call:      func() (node, error) { return c.AXSetWindowState(ctx, notepad, windows.WindowStateMaximized) },
			signal:    `{"action":"setWindowState","selector":{"ControlType":"Window","NameContains":"Notepad"},"state":"maximized","type":"axPerform"}`,
			maximized: true,
		},
		{
			call:      func() (node, error) { return c.AXSetWindowState(ctx, notepad, windows.WindowStateFullScreen) },
			signal:    `{"action":"setWindowState","selector":{"ControlType":"Window","NameContains":"Notepad"},"state":"fullScreen","type":"axPerform"}`,
			maximized: true,
		},
		{
			call:   func() (node, error) { return c.AXSetWindowState(ctx, notepad, windows.WindowStateNormal) },
			signal: `{"action":"setWindowState","selector":{"ControlType":"Window","NameContains":"Notepad"},"state":"normal","type":"axPerform"}`,
		},
		{call: func() (node, error) { return c.AXWaitForElement(ctx, notepad) }, signal: `{"action":"waitForElement","selector":{"ControlType":"Window","NameContains":"Notepad"},"timeoutMs":10000,"type":"axPerform"}`},
	} {
		got, err := step.call()
		if err != nil || got == nil || *got.Name != "Untitled - Notepad" || (got.WindowVisualState == "Maximized") != step.maximized {
			t.Errorf("%s = %+v, %v", step.signal, got, err)
		}
		wantSignals = append(wantSignals, step.signal)
	}
	// Apple's actions with no Windows counterpart are refused before they are sent.
	if _, err := c.AXAction(ctx, notepad, "confirm"); err == nil {
		t.Error("AXAction confirm: want an error")
	}

	ranges, err := c.AXFindText(ctx, nil, "from", windows.AXFindTextOptions{IgnoreCase: true})
	if err != nil || len(ranges) != 1 || ranges[0].Location != 6 || ranges[0].Frame == nil {
		t.Errorf("AXFindText = %+v, %v", ranges, err)
	}
	notepadApp := windows.AXMenuOptions{BundleID: `C:\Windows\System32\notepad.exe`}
	menu, err := c.AXListMenuItems(ctx, []string{"Format"}, notepadApp)
	wantMenu := []windows.MenuItem{
		{Title: "Word Wrap", Enabled: true, Checked: true, Children: []windows.MenuItem{}},
		{Title: "Font...", Enabled: true, Children: []windows.MenuItem{}},
	}
	if err != nil || !reflect.DeepEqual(menu, wantMenu) {
		t.Errorf("AXListMenuItems = %+v, %v", menu, err)
	}
	_, err = c.AXListMenuItems(ctx, nil, windows.AXMenuOptions{BundleID: `C:\Windows\System32\mspaint.exe`})
	var rejected *windows.CommandError
	if !errors.As(err, &rejected) || rejected.Code != "element_not_found" {
		t.Errorf("AXListMenuItems of an app that is not running err = %#v", err)
	}
	picked, err := c.AXSelectMenuItem(ctx, []string{"format", "word wrap"})
	if err != nil || !reflect.DeepEqual(picked.Path, []string{"Format", "Word Wrap"}) {
		t.Errorf("AXSelectMenuItem = %+v, %v", picked, err)
	}
	if gone, err := c.AXWaitForElement(ctx, notepad, windows.AXWaitForElementOptions{Gone: true, Timeout: time.Second}); err != nil || gone != nil {
		t.Errorf("AXWaitForElement gone = %+v, %v", gone, err)
	}

	wantSignals = append(wantSignals,
		`{"action":"findText","ignoreCase":true,"text":"from","type":"axPerform"}`,
		`{"action":"listMenuItems","bundleId":"C:\\Windows\\System32\\notepad.exe","path":["Format"],"type":"axPerform"}`,
		`{"action":"listMenuItems","bundleId":"C:\\Windows\\System32\\mspaint.exe","type":"axPerform"}`,
		`{"action":"selectMenuItem","path":["format","word wrap"],"type":"axPerform"}`,
		`{"action":"waitForElement","gone":true,"selector":{"ControlType":"Window","NameContains":"Notepad"},"timeoutMs":1000,"type":"axPerform"}`,
	)
	if got := signals(); !reflect.DeepEqual(got, wantSignals) {
		t.Errorf("signals =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(wantSignals, "\n"))
	}
}
