package accounting

import (
	"errors"
	"testing"
	"time"
)

func TestGrantReissuePreservesLimitsAndRevokesPreviousAddress(t *testing.T) {
	s, _ := fixture(t, 1000)
	limit := int64(2)
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	first, err := s.CreateGrant(t.Context(), Grant{ID: "recover", Outputs: []string{"output"}, MaxDownloads: &limit, ExpiresAt: &expires})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CountDownload(t.Context(), first, "output"); err != nil {
		t.Fatal(err)
	}
	second, err := s.ReissueGrant(t.Context(), "recover")
	if err != nil || first == second {
		t.Fatal("rotation failed", err)
	}
	if _, err = s.LookupGrant(t.Context(), first); !errors.Is(err, ErrDenied) {
		t.Fatal("old address still works", err)
	}
	g, err := s.LookupGrant(t.Context(), second)
	if err != nil || g.Downloads != 1 || *g.MaxDownloads != 2 || !g.ExpiresAt.Equal(expires) {
		t.Fatal(g, err)
	}
	// If the reissue response is lost, another explicit rotation recovers access.
	third, err := s.ReissueGrant(t.Context(), "recover")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.LookupGrant(t.Context(), second); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	if err = s.CountDownload(t.Context(), third, "output"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ReissueGrant(t.Context(), "recover"); !errors.Is(err, ErrDenied) {
		t.Fatal("rotation reset exhausted downloads", err)
	}
	for _, id := range []string{"revoked", "expired"} {
		g := Grant{ID: id, Outputs: []string{"output"}}
		if id == "expired" {
			past := time.Now().Add(-time.Minute)
			g.ExpiresAt = &past
		}
		if _, err = s.CreateGrant(t.Context(), g); err != nil {
			t.Fatal(err)
		}
		if id == "revoked" {
			if err = s.RevokeGrant(t.Context(), id); err != nil {
				t.Fatal(err)
			}
		}
		if _, err = s.ReissueGrant(t.Context(), id); !errors.Is(err, ErrDenied) {
			t.Fatal(id, err)
		}
	}
}
