package i18n_test

import (
	"testing"

	"github.com/kukv/hashigo/internal/i18n"
)

func TestUnresolvedIDs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		rendered string
		want     []string
	}{
		{"clean render has none", "hashigo up  done", nil},
		{"typo in a message ID leaks as !id", "!cli.eror_prefix foo", []string{"cli.eror_prefix"}},
		{"several on one line", "!a.b !c.d_e", []string{"a.b", "c.d_e"}},
		{"an exclamation mark in prose is not an ID", "done! and no.dots after a space", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := i18n.UnresolvedIDs(tt.rendered)
			if len(got) != len(tt.want) {
				t.Fatalf("%s: got %v, want %v", tt.name, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("%s: got[%d] = %q, want %q", tt.name, i, got[i], tt.want[i])
				}
			}
		})
	}
}
