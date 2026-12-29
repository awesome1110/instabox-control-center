//go:build windows

package main

import "testing"

func TestSentence(t *testing.T) {
	cases := map[string]string{
		"RUNTIME TODAY":                    "Runtime today",
		"SEARCH VPS / ALIAS / WORKSPACE":   "Search VPS / alias / workspace",
		"IANA TIME ZONE":                   "IANA time zone",
		"HTTPS SIGNED MANIFEST URL":        "HTTPS signed manifest URL",
		"LOCAL TIME HH:MM":                 "Local time HH:MM",
		"WINDOWS OPENSSH CONFIG":           "Windows OpenSSH config",
		"API KEY · SAVED TO WINDOWS STORE": "API key · saved to Windows store",
		"Already Mixed Case":               "Already Mixed Case",
		"":                                 "",
		"123":                              "123",
	}
	for in, want := range cases {
		if got := sentence(in); got != want {
			t.Errorf("sentence(%q) = %q, want %q", in, got, want)
		}
	}
}
