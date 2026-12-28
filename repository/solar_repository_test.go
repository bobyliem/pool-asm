package repository

import (
	"asm/models"
	"testing"
	"time"
)

func TestBuildIndukRekap3Days_FillsMissingDatesWithZero(t *testing.T) {
	endDate, err := time.Parse("2006-01-02", "2026-12-28")
	if err != nil {
		t.Fatalf("failed to parse date: %v", err)
	}

	indukNames := map[int]string{
		14: "TANGKI-CCK",
		15: "TANGKI-PION",
	}

	rows := []models.DashboardIndukRekapItem{
		{
			IndukID:    14,
			IndukName:  "TANGKI-CCK",
			Tgl:        "2026-12-26",
			TglLabel:   "26-Dec-2026",
			TotalIsi:   500,
			TotalPakai: 320.5,
			UnitCount:  4,
		},
	}

	got := buildIndukRekap3Days(endDate, indukNames, rows)

	cck := got["TANGKI-CCK"]
	if len(cck) != 3 {
		t.Fatalf("expected 3 days for TANGKI-CCK, got %d", len(cck))
	}

	wantDates := []struct {
		tgl      string
		tglLabel string
		isi      float64
		pakai    float64
	}{
		{"2026-12-26", "26-Dec-2026", 500, 320.5},
		{"2026-12-27", "27-Dec-2026", 0, 0},
		{"2026-12-28", "28-Dec-2026", 0, 0},
	}
	for i, w := range wantDates {
		if cck[i].Tgl != w.tgl || cck[i].TglLabel != w.tglLabel {
			t.Errorf("cck[%d] date = (%s, %s), want (%s, %s)", i, cck[i].Tgl, cck[i].TglLabel, w.tgl, w.tglLabel)
		}
		if cck[i].TotalIsi != w.isi || cck[i].TotalPakai != w.pakai {
			t.Errorf("cck[%d] totals = (%.1f, %.1f), want (%.1f, %.1f)", i, cck[i].TotalIsi, cck[i].TotalPakai, w.isi, w.pakai)
		}
	}

	pion := got["15"]
	if len(pion) != 3 {
		t.Fatalf("expected 3 zero-filled days for induk 15 even with no DB rows, got %d", len(pion))
	}
	for i, w := range wantDates {
		if pion[i].Tgl != w.tgl || pion[i].TotalIsi != 0 || pion[i].TotalPakai != 0 {
			t.Errorf("pion[%d] = %+v, want date %s with 0 totals", i, pion[i], w.tgl)
		}
	}
}
