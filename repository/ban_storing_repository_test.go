package repository

import "testing"

func TestValidateMutasiTransition(t *testing.T) {
	allActions := []string{
		"IN_GUDANG",
		"OUT_PINDAH_SITE",
		"OUT_UNIT_STORING",
		"OUT_DIPAKAI",
		"BUANG_UNAVAILABLE",
	}

	expectedAllowed := map[string]map[string]bool{
		"GUDANG": {
			"OUT_UNIT_STORING":  true,
			"OUT_PINDAH_SITE":   true,
			"BUANG_UNAVAILABLE": true,
		},
		"SITE_LAIN": {
			"IN_GUDANG":         true,
			"OUT_DIPAKAI":       true,
			"OUT_UNIT_STORING":  true,
			"OUT_PINDAH_SITE":   true,
			"BUANG_UNAVAILABLE": true,
		},
		"UNIT_STORING": {
			"IN_GUDANG":       true,
			"OUT_PINDAH_SITE": true,
			"OUT_DIPAKAI":     true,
		},
		"UNIT_TERPAKAI": {
			"IN_GUDANG": true,
		},
	}

	for loc, allowed := range expectedAllowed {
		for _, act := range allActions {
			err := validateMutasiTransition("AVAILABLE", loc, act)
			if allowed[act] && err != nil {
				t.Errorf("expected %s -> %s to be allowed, got error: %v", loc, act, err)
			}
			if !allowed[act] && err == nil {
				t.Errorf("expected %s -> %s to be rejected, got nil", loc, act)
			}
		}
	}

	for _, act := range allActions {
		if err := validateMutasiTransition("UNAVAILABLE", "GUDANG", act); err == nil {
			t.Errorf("expected UNAVAILABLE status to reject %s", act)
		}
	}
}
