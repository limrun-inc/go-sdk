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
const notepadTree = `[{"role":"Window","type":"Window","role_description":"window","title":"Untitled - Notepad","AXLabel":"Untitled - Notepad","className":"Notepad","maximized":true,"enabled":true,"pid":4140,"actions":["raise","setWindowState","setFrame"],"frame":{"x":0,"y":0,"width":1280,"height":760},"AXFrame":"{{0.0, 0.0}, {1280.0, 760.0}}","truncated":true,"children":[` +
	`{"role":"Document","type":"Document","role_description":"document","AXValue":"hello","AXLabel":"Text Editor","AXUniqueId":"15","className":"Edit","enabled":true,"focused":true,"pid":4140,"actions":["setValue"],"frame":{"x":8,"y":51,"width":1264,"height":680},"AXFrame":"{{8.0, 51.0}, {1264.0, 680.0}}","children":[]},` +
	`{"role":"CheckBox","type":"CheckBox","role_description":"check box","AXValue":"mixed","AXLabel":"Word Wrap","enabled":true,"pid":4140,"actions":["press"],"frame":{"x":10,"y":30,"width":90,"height":20},"AXFrame":"{{10.0, 30.0}, {90.0, 20.0}}","children":[]},` +
	`{"role":"Slider","type":"Slider","subrole":"slider","role_description":"slider","AXValue":24,"AXLabel":"Zoom","shortcut":"Ctrl+Plus","help":"Text size","enabled":true,"pid":4140,"actions":["increment","decrement","setValue"],"frame":{"x":1100,"y":735,"width":120,"height":20},"AXFrame":"{{1100.0, 735.0}, {120.0, 20.0}}","children":[]},` +
	`{"role":"MenuItem","type":"MenuItem","role_description":"menu item","AXLabel":"Format","expanded":false,"enabled":true,"pid":4140,"actions":["expand","collapse"],"frame":{"x":80,"y":25,"width":50,"height":20},"AXFrame":"{{80.0, 25.0}, {50.0, 20.0}}","children":[]}` +
	`]}]`

// notepadWindow is the window as an axPerform reply carries it, without its
// children.
var notepadWindow = map[string]any{
	"role": "Window", "type": "Window", "role_description": "window", "title": "Untitled - Notepad",
	"AXLabel": "Untitled - Notepad", "className": "Notepad", "enabled": true, "pid": 4140,
	"actions": []string{"raise", "setWindowState", "setFrame"}, "children": []any{},
	"frame": map[string]any{"x": 0, "y": 0, "width": 1280, "height": 760}, "AXFrame": "{{0.0, 0.0}, {1280.0, 760.0}}",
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
			window["maximized"] = msg["state"] == "maximized" || msg["state"] == "fullScreen"
			window["minimized"] = msg["state"] == "minimized"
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
	if len(tree) != 1 || len(tree[0].Children) != 4 {
		t.Fatalf("ElementTreeNodes = %+v", tree)
	}
	window := tree[0]
	if !window.Maximized || window.Minimized || *window.Title != "Untitled - Notepad" || *window.ClassName != "Notepad" || !window.Truncated {
		t.Errorf("window = %+v", window)
	}
	editor, check, slider, menu := window.Children[0], window.Children[1], window.Children[2], window.Children[3]
	if editor.AXValue != "hello" || *editor.AXUniqueID != "15" || !editor.Focused || editor.Frame != (windows.ElementTreeFrame{X: 8, Y: 51, Width: 1264, Height: 680}) {
		t.Errorf("editor = %+v", editor)
	}
	if check.AXValue != "mixed" || slider.AXValue != float64(24) || *slider.Subrole != "slider" || *slider.Shortcut != "Ctrl+Plus" || *slider.Help != "Text size" {
		t.Errorf("checkbox and slider = %+v, %+v", check, slider)
	}
	if menu.Expanded == nil || *menu.Expanded || editor.Expanded != nil || !reflect.DeepEqual(menu.Actions, []string{"expand", "collapse"}) {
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
	tapped, err := c.TapElement(ctx, windows.AccessibilitySelector{AccessibilityID: "15"})
	if err != nil || *tapped != (windows.TapElementResult{Method: "click", ElementLabel: "Text Editor", ElementType: "Document"}) {
		t.Errorf("TapElement = %+v, %v", tapped, err)
	}
	if tapped, err := c.TapElement(ctx, windows.AccessibilitySelector{Label: "Cancel", ElementType: "Button"}, windows.TapElementOptions{Activate: "ax"}); err != nil || tapped.Method != "ax" {
		t.Errorf("TapElement ax = %+v, %v", tapped, err)
	}
	if up, err := c.IncrementElement(ctx, windows.AccessibilitySelector{Label: "Zoom"}); err != nil || up.ElementLabel != "Zoom" {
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
		`{"selector":{"accessibilityId":"15"},"type":"tapElement"}`,
		`{"activate":"ax","selector":{"elementType":"Button","label":"Cancel"},"type":"tapElement"}`,
		`{"selector":{"label":"Zoom"},"type":"incrementElement"}`,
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
	notepad := windows.AccessibilitySelector{TitleContains: "Notepad"}
	type node = *windows.ElementTreeNode

	var wantSignals []string
	for _, step := range []struct {
		call      func() (node, error)
		signal    string
		maximized bool
	}{
		{call: func() (node, error) { return c.AXPress(ctx, notepad) }, signal: `{"action":"press","selector":{"titleContains":"Notepad"},"type":"axPerform"}`},
		{call: func() (node, error) { return c.AXRaise(ctx, notepad) }, signal: `{"action":"raise","selector":{"titleContains":"Notepad"},"type":"axPerform"}`},
		{call: func() (node, error) { return c.AXShowMenu(ctx, notepad) }, signal: `{"action":"showMenu","selector":{"titleContains":"Notepad"},"type":"axPerform"}`},
		{call: func() (node, error) { return c.AXExpand(ctx, notepad) }, signal: `{"action":"expand","selector":{"titleContains":"Notepad"},"type":"axPerform"}`},
		{call: func() (node, error) { return c.AXSelect(ctx, notepad, false) }, signal: `{"action":"select","selected":false,"selector":{"titleContains":"Notepad"},"type":"axPerform"}`},
		{call: func() (node, error) { return c.AXSelectText(ctx, nil, 6, 4) }, signal: `{"action":"selectText","length":4,"location":6,"type":"axPerform"}`},
		{call: func() (node, error) { return c.AXReplaceText(ctx, nil, "FROM") }, signal: `{"action":"replaceText","text":"FROM","type":"axPerform"}`},
		{
			call: func() (node, error) {
				return c.AXSetFrame(ctx, notepad, windows.Rect{X: 50, Y: 50, Width: 700, Height: 500})
			},
			signal: `{"action":"setFrame","frame":{"height":500,"width":700,"x":50,"y":50},"selector":{"titleContains":"Notepad"},"type":"axPerform"}`,
		},
		{
			call:      func() (node, error) { return c.AXSetWindowState(ctx, notepad, windows.WindowStateMaximized) },
			signal:    `{"action":"setWindowState","selector":{"titleContains":"Notepad"},"state":"maximized","type":"axPerform"}`,
			maximized: true,
		},
		{
			call:      func() (node, error) { return c.AXSetWindowState(ctx, notepad, windows.WindowStateFullScreen) },
			signal:    `{"action":"setWindowState","selector":{"titleContains":"Notepad"},"state":"fullScreen","type":"axPerform"}`,
			maximized: true,
		},
		{
			call:   func() (node, error) { return c.AXSetWindowState(ctx, notepad, windows.WindowStateNormal) },
			signal: `{"action":"setWindowState","selector":{"titleContains":"Notepad"},"state":"normal","type":"axPerform"}`,
		},
		{call: func() (node, error) { return c.AXWaitForElement(ctx, notepad) }, signal: `{"action":"waitForElement","selector":{"titleContains":"Notepad"},"timeoutMs":10000,"type":"axPerform"}`},
	} {
		got, err := step.call()
		if err != nil || got == nil || *got.Title != "Untitled - Notepad" || got.Maximized != step.maximized {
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
		`{"action":"waitForElement","gone":true,"selector":{"titleContains":"Notepad"},"timeoutMs":1000,"type":"axPerform"}`,
	)
	if got := signals(); !reflect.DeepEqual(got, wantSignals) {
		t.Errorf("signals =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(wantSignals, "\n"))
	}
}
