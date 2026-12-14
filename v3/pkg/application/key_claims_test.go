package application

import (
	"slices"
	"testing"
)

func TestPrintableKeyName(t *testing.T) {
	for keyval, want := range map[uint]string{'0': "0", '=': "=", '-': "-", '+': "+", 'A': "a", ' ': "space"} {
		if got, ok := printableKeyName(keyval); !ok || got != want {
			t.Errorf("printableKeyName(%#x) = %q, %v; want %q", keyval, got, ok, want)
		}
	}
	// Keypad plus (GDK_KEY_KP_Add), a control character and Latin-1 are not
	// named: they have no single-character accelerator.
	for _, keyval := range []uint{0xffab, 0x1f, 0x7f, 0xe9} {
		if got, ok := printableKeyName(keyval); ok {
			t.Errorf("printableKeyName(%#x) = %q, want none", keyval, got)
		}
	}
}

func TestPrintableAcceleratorCandidates(t *testing.T) {
	for _, test := range []struct {
		name    string
		mods    []modifier
		key     string
		want    []string
		matches string
	}{
		{"Ctrl+= is Zoom In", []modifier{ControlKey}, "=", []string{"Ctrl+="}, "CmdOrCtrl+="},
		{"Ctrl+Shift+= types + (CmdOrCtrl+plus)", []modifier{ControlKey, ShiftKey}, "+",
			[]string{"Ctrl+Shift++", "Ctrl++"}, "CmdOrCtrl+plus"},
		{"Ctrl+- is Zoom Out", []modifier{ControlKey}, "-", []string{"Ctrl+-"}, "CmdOrCtrl+-"},
		{"Ctrl+0 is Actual Size", []modifier{ControlKey}, "0", []string{"Ctrl+0"}, "CmdOrCtrl+0"},
		{"Shift on a named key stays", []modifier{ControlKey, ShiftKey}, "space", []string{"Ctrl+Shift+SPACE"}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := printableAcceleratorCandidates(test.mods, test.key)
			if !slices.Equal(got, test.want) {
				t.Errorf("candidates = %q, want %q", got, test.want)
			}
			if test.matches != "" && !slices.Contains(got, mustAccelerator(t, test.matches)) {
				t.Errorf("no candidate matches the accelerator %q", test.matches)
			}
		})
	}
}

// A binding the window or the application holds claims its key, so the Linux
// key handler consumes it instead of letting the webview have it too.
func TestClaimsKeyBinding(t *testing.T) {
	prev := globalApplication
	t.Cleanup(func() { globalApplication = prev })
	app := &App{keyBindings: map[string]func(Window){}}
	app.KeyBinding = newKeyBindingManager(app)
	globalApplication = app

	w := &WebviewWindow{menuBindings: map[string]*MenuItem{}, keyBindings: processKeyBindingOptions(map[string]func(Window){
		"CmdOrCtrl+=": func(Window) {},
		"F11":         func(Window) {},
	})}
	app.KeyBinding.Add(mustAccelerator(t, "CmdOrCtrl+Shift+Q"), func(Window) {})
	item := NewMenuItem("Reset").SetAccelerator("CmdOrCtrl+0")
	w.addMenuBinding(item.accelerator, item)

	for _, acc := range []string{"Ctrl+=", "F11", "Ctrl+Shift+Q", "Ctrl+0"} {
		if !w.claimsKeyBinding(mustAccelerator(t, acc)) {
			t.Errorf("%s is bound but not claimed", acc)
		}
	}
	if w.claimsKeyBinding(mustAccelerator(t, "Ctrl+-")) {
		t.Error("Ctrl+- has no binding but is claimed")
	}
}
