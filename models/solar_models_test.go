package models

import (
	"math"
	"testing"
)

func almostEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestSolarSteppedTankConversion(t *testing.T) {
	// L-shaped tank: SK200-10 05 (konsumsi=4.65, level1=51, konsumsi2=1.875)
	k1, lvl1, k2 := 4.65, 51.0, 1.875

	// Below level1: 45 cm -> 45 * 4.65 = 209.25 L
	if got := SolarCmToLiter(45, k1, lvl1, k2); !almostEqual(got, 209.25, 1e-6) {
		t.Fatalf("SolarCmToLiter(45) = %.4f, want 209.25", got)
	}
	if got := SolarLiterToCm(209.25, k1, lvl1, k2); !almostEqual(got, 45.0, 1e-6) {
		t.Fatalf("SolarLiterToCm(209.25) = %.4f, want 45.0", got)
	}

	// Exact boundary: 51 cm -> 51 * 4.65 = 237.15 L
	if got := SolarCmToLiter(51, k1, lvl1, k2); !almostEqual(got, 237.15, 1e-6) {
		t.Fatalf("SolarCmToLiter(51) = %.4f, want 237.15", got)
	}
	if got := SolarLiterToCm(237.15, k1, lvl1, k2); !almostEqual(got, 51.0, 1e-6) {
		t.Fatalf("SolarLiterToCm(237.15) = %.4f, want 51.0", got)
	}

	// Above level1: 55 cm -> (51 * 4.65) + (4 * 1.875) = 244.65 L
	if got := SolarCmToLiter(55, k1, lvl1, k2); !almostEqual(got, 244.65, 1e-6) {
		t.Fatalf("SolarCmToLiter(55) = %.4f, want 244.65", got)
	}
	if got := SolarLiterToCm(244.65, k1, lvl1, k2); !almostEqual(got, 55.0, 1e-6) {
		t.Fatalf("SolarLiterToCm(244.65) = %.4f, want 55.0", got)
	}

	// Cross-level refill delta: 48 cm to 55 cm
	delta := SolarCmToLiter(55, k1, lvl1, k2) - SolarCmToLiter(48, k1, lvl1, k2)
	wantDelta := (3.0 * 4.65) + (4.0 * 1.875) // 13.95 + 7.5 = 21.45 L
	if !almostEqual(delta, wantDelta, 1e-6) {
		t.Fatalf("delta(48->55) = %.4f, want %.4f", delta, wantDelta)
	}

	// Uniform tank fallback (level1=200, konsumsi2=konsumsi or level1=0)
	if got := SolarCmToLiter(60, 7.663, 200, 7.663); !almostEqual(got, 459.78, 1e-6) {
		t.Fatalf("uniform tank cm->liter = %.4f, want 459.78", got)
	}
	if got := SolarCmToLiter(60, 7.663, 0, 0); !almostEqual(got, 459.78, 1e-6) {
		t.Fatalf("level1=0 fallback cm->liter = %.4f, want 459.78", got)
	}
	if got := SolarLiterToCm(459.78, 7.663, 0, 0); !almostEqual(got, 60.0, 1e-6) {
		t.Fatalf("level1=0 fallback liter->cm = %.4f, want 60.0", got)
	}
}
