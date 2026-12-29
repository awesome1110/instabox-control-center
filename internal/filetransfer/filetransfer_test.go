package filetransfer

import "testing"

func TestQuote(t *testing.T) {
	cases := map[string]string{
		"a b":      `'a b'`,
		"it's":     `'it'\''s'`,
		"~":        `"$HOME"`,
		"~/x y":    `"$HOME"/'x y'`,
		"$(rm -x)": `'$(rm -x)'`,
		".":        `'.'`,
	}
	for in, want := range cases {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q)=%s want %s", in, got, want)
		}
	}
}

func TestValidName(t *testing.T) {
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, "a\nb"} {
		if ValidName(bad) == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
	if ValidName("report v2.pdf") != nil {
		t.Error("plain name rejected")
	}
}

func TestRemotePathRejectsControlChars(t *testing.T) {
	if validRemote("a\nb") == nil || validRemote("") == nil {
		t.Error("expected rejection")
	}
}
