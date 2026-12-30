package service

import (
	"os"
	"path/filepath"
	"testing"

	"asm/models"
)

func TestBuildPerformanceMekanikExcel(t *testing.T) {
	rows := []models.PerformanceMekanikExportRow{
		{Site: "Cicangkal", JnsBengkel: "Asuransi", Leader: "Suwardi", Mekanik: "Ageng Santoso", Purpose: "Perbaikan", Nopol: "B 9883 JZE", NoteMekanik: "6.Selesai⚠", Mulai: "27-Dec-26 10:30", TenggatWkt: "27-Dec-26 12:30", Selesai: "29-Dec-26 09:55", Servis: "HELPER", Notes: "LCDDC0058 / CAT BUMPER (CD)"},
		{Site: "Cicangkal", JnsBengkel: "Asuransi", Leader: "Suwardi", Mekanik: "Ageng Santoso", Purpose: "Perbaikan", Nopol: "B 9871 JYU", NoteMekanik: "7.Selesai✓", Mulai: "29-Dec-26 08:58", TenggatWkt: "29-Dec-26 11:58", Selesai: "29-Dec-26 11:00", Servis: "HELPER", Notes: "LCDDK0013 / SERVICE KAP BODY"},
		{Site: "Cicangkal", JnsBengkel: "Asuransi", Leader: "Suwardi", Mekanik: "Ageng Santoso", Purpose: "Perbaikan", Nopol: "B 9883 JZE", NoteMekanik: "7.Selesai✓", Mulai: "29-Dec-26 08:00", TenggatWkt: "29-Dec-26 17:00", Selesai: "29-Dec-26 17:00", Servis: "SERVICE SPAKBOARD BAK RH/LH", Notes: ""},
		{Site: "Cicangkal", JnsBengkel: "Asuransi", Leader: "Suwardi", Mekanik: "Roni", Purpose: "Others", Nopol: "KABIN LOHAN 02", NoteMekanik: "6.Selesai⚠", Mulai: "29-Dec-26 08:58", TenggatWkt: "29-Dec-26 12:58", Selesai: "29-Dec-26 14:25", Servis: "HELPER", Notes: "LTRDK0008 / SERVICE BODY QUARTER RH/LH"},
		{Site: "Cicangkal", JnsBengkel: "Asuransi", Leader: "Suwardi", Mekanik: "Roni", Purpose: "Perbaikan", Nopol: "B 9871 JYU", NoteMekanik: "7.Selesai✓", Mulai: "27-Dec-26 07:55", TenggatWkt: "27-Dec-26 10:55", Selesai: "27-Dec-26 10:50", Servis: "CAT BAK (CD)", Notes: ""},
		{Site: "Cicangkal", JnsBengkel: "Asuransi", Leader: "Suwardi", Mekanik: "Roni", Purpose: "Storing", Nopol: "B 9871 JYU", NoteMekanik: "7.Selesai✓", Mulai: "28-Dec-26 08:00", TenggatWkt: "28-Dec-26 10:00", Selesai: "28-Dec-26 09:30", Servis: "STORING BAN", Notes: ""},
		{Site: "Cicangkal", JnsBengkel: "Asuransi", Leader: "Suwardi", Mekanik: "Ageng Santoso", Purpose: "Storing", Nopol: "B 9883 JZE", NoteMekanik: "6.Selesai⚠", Mulai: "29-Dec-26 10:00", TenggatWkt: "29-Dec-26 11:00", Selesai: "29-Dec-26 12:00", Servis: "STORING AKI", Notes: ""},
		{Site: "Cicangkal", JnsBengkel: "", Leader: "Tanpa Leader", Mekanik: "Budi Test", Purpose: "Perbaikan", Nopol: "B 1234 XYZ", NoteMekanik: "4.Kerja⚠", Mulai: "29-Dec-26 09:00", TenggatWkt: "29-Dec-26 11:00", Selesai: "", Servis: "CEK REM", Notes: "Backlog"},
	}

	data, filename, err := buildPerformanceMekanikExcel(rows, "2026-12-27", "2026-12-30", "Cicangkal")
	if err != nil {
		t.Fatalf("buildPerformanceMekanikExcel failed: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("generated xlsx is empty")
	}
	if filename != "Performance_Mekanik_Cicangkal_2026-12-27_sd_2026-12-30.xlsx" {
		t.Fatalf("unexpected filename: %s", filename)
	}

	outDir := `C:\Users\DELL\.gemini\antigravity\brain\bdf3a28b-9bc8-42b0-9198-b60f50636800\scratch`
	_ = os.MkdirAll(outDir, 0o755)
	outPath := filepath.Join(outDir, "sample_export.xlsx")
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		t.Fatalf("write sample xlsx failed: %v", err)
	}
	t.Logf("Generated %s (%d bytes)", outPath, len(data))

	priorData, priorFilename, err := buildPerformanceMekanikExcelWithMode(rows, "2026-12-27", "2026-12-30", "Cicangkal", "prior")
	if err != nil {
		t.Fatalf("buildPerformanceMekanikExcelWithMode(prior) failed: %v", err)
	}
	if len(priorData) == 0 {
		t.Fatal("generated prior xlsx is empty")
	}
	if priorFilename != "Performance_Mekanik_Prior_Cicangkal_2026-12-27_sd_2026-12-30.xlsx" {
		t.Fatalf("unexpected prior filename: %s", priorFilename)
	}
	priorPath := filepath.Join(outDir, "sample_prior_export.xlsx")
	if err := os.WriteFile(priorPath, priorData, 0o644); err != nil {
		t.Fatalf("write sample prior xlsx failed: %v", err)
	}
	t.Logf("Generated %s (%d bytes)", priorPath, len(priorData))
}
