package ingest

import (
	"testing"
)

func TestLanguageTags(t *testing.T) {
	for header, want := range map[string]string{"de-DE,de;q=0.9": "de-DE", "en": "en", "fr-ch;q=0.8": "fr-CH", "*": "", "": ""} {
		if got := language(header); got != want {
			t.Errorf("language(%q) = %q, want %q", header, got, want)
		}
	}
}
