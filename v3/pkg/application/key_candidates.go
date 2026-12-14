package application

import (
	"slices"
	"strings"
	"unicode"
)

// punctuationAcceleratorCandidates lists the accelerator strings a press of a
// punctuation key can mean, most specific first, for platforms that report
// keys by virtual key (Windows):
//
//   - the key's own character with the modifiers as pressed: Ctrl+Shift+=
//     when Shift is held, Ctrl+= when not;
//   - when Shift is held and changes the character, the shifted character
//     without Shift: Ctrl++, which is what CmdOrCtrl+plus means (the "+"
//     character is Shift+= on a US keyboard);
//   - legacy, the name the key was reported by before (OEM_PLUS), so a
//     binding written that way keeps working.
//
// unshifted and shifted are 0 when the layout gives the key no character.
func punctuationAcceleratorCandidates(mods []modifier, unshifted, shifted rune, legacy string) []string {
	var out []string
	add := func(a accelerator) {
		if s := a.String(); !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	shift := slices.Contains(mods, ShiftKey)
	if unshifted != 0 {
		add(accelerator{Key: string(unshifted), Modifiers: mods})
	}
	if shift && shifted != 0 && shifted != unshifted {
		var rest []modifier
		for _, m := range mods {
			if m != ShiftKey {
				rest = append(rest, m)
			}
		}
		add(accelerator{Key: string(shifted), Modifiers: rest})
	}
	if legacy != "" {
		add(accelerator{Key: legacy, Modifiers: mods})
	}
	return out
}

// printableKeyName names a key by the ASCII character its GDK keyval stands
// for, the way parseKey stores a single-character accelerator key: GDK keyvals
// from 0x20 to 0x7e are the character itself. Keypad keys have keyvals of their
// own and are not named here.
func printableKeyName(keyval uint) (string, bool) {
	if keyval == 0x20 {
		return "space", true
	}
	if keyval < 0x21 || keyval > 0x7e {
		return "", false
	}
	return strings.ToLower(string(rune(keyval))), true
}

// printableAcceleratorCandidates lists the accelerator strings a press of a
// printable key can mean, most specific first, for platforms that report the
// character the key typed (GTK): the character with the modifiers as pressed,
// and, when Shift is held and the key is not a letter, the character without
// Shift: Ctrl+Shift+= types "+", which is what CmdOrCtrl+plus means.
func printableAcceleratorCandidates(mods []modifier, key string) []string {
	out := []string{(&accelerator{Key: key, Modifiers: mods}).String()}
	if len(key) != 1 || !slices.Contains(mods, ShiftKey) || unicode.IsLetter(rune(key[0])) {
		return out
	}
	var rest []modifier
	for _, m := range mods {
		if m != ShiftKey {
			rest = append(rest, m)
		}
	}
	if s := (&accelerator{Key: key, Modifiers: rest}).String(); !slices.Contains(out, s) {
		out = append(out, s)
	}
	return out
}
