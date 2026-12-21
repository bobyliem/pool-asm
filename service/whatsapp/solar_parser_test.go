package whatsapp_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"asm/service/whatsapp"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

const sampleWA = `Laporan solar
Tgl:24/11/26
Unit:sk05
Hm,:20852,7
Colokan 33cm
Isi solar:(jerigen)
Sesudah:(cm)

Laporan solar
Tgl:23/11/26
Unit: komatsu 
Hm:01372,5
Colokan 42cm
Isi solar:(jerigen)
Sesudah(cm)

Laporan solar 
Tgl 24 /11/ 20026
SK 200 (04 bleker
Clkn sebelum di isi 19 cm
Di isi 10 jerigen clkn 59
7427,9

Laporan Solar
Tanggal: 24nov.2026
Unit: SK.330.02
HM: 46143,5
Colokan..35.cm.star pagi
Isi Solar (cm)
Sesudah (cm)

Laporan Solar
Tanggal: .24.nov.2026
Unit: 330.01
HM: 14935,3
Colokan 56.cm ga isisolar.star.pagi
Isi Solar (Jerigen):
Sesudah (CM):

Laporan Solar
Tanggal: 24.nov.2026
Unit: SK.200.03
HM: 30644,0
Colokan.pagi.75.cm
Isi Solar (cm)
Sesudah (cm)

Laporan solar
Tgl:24/11/26
Unit:sk05
Hm20857,0h
Colokan awal 17cm
Isi solar:10jerigen colokan 71cm

----- 
Laporan solar
Tgl 24 NOV 2026
SK 200 (04 bleker
Cokan solar 39 cm
hm: 7434,9

Laporan solar 
Tgl:24/11/26
Unit komatsu
Hm:01376.3h
Colokan 23cm
Isi solar(jerigen)
Sesudah(cm)

Laporan solar
Tgl:24/11/26
Unit:sk05
Hm:20860.2h
Colokan:53cm
Isi solar(jerigen)
Sesudah(cm)

Laporan Solar
Tanggal: 24.nov2026
Unit: LDR.cat.950.g.02
HM: 20166,5
Colokan.80cm.ga isisolar. loder brigdon
Isi Solar (Jerigen):
Sesudah (CM):

Laporan Solar
Tanggal: 24nov.2026
Unit: SK.330.02
HM: 46147,6
Colokan..22.cm.ga isi solar
Isi Solar (cm)
Sesudah (cm)

Laporan solar
01/330/43/cm
HM:14942, 0

Laporan Solar
Tanggal: 24.nov.2026
Unit: SK.200.03
HM: 30649,4
Colokan.58.cm.ga isi
Isi Solar (cm)
Sesudah (cm)

Laporan solar
Tgl:24/11/26
Unit:sk05
Hm:20861,5h
Colokan, 50cm
Isi solar:(jerigen)
Sesudah:(cm)

Laporan Solar
Tanggal: .24.nov.2026.malam
Unit: 330.01
HM: 14943,1
Colokan 40.ga isi
Isi Solar (Jerigen):
Sesudah (CM):`

func TestParseSolarWA(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	now := time.Now()
	result := whatsapp.ParseSolarWA(db, sampleWA, &now)

	t.Logf("Total reports parsed: %d", len(result.Reports))
	t.Logf("Total errors: %d", len(result.Errors))

	for i, r := range result.Reports {
		t.Logf("[%2d] Tgl=%s | Jenis=%-7s | Unit=%-15s | RawUnit=%-20s | HM=%.1f | IAwal=%-7s (%.1f L) | IIsi=%-11s (%.1f L) | IAkhir=%-7s (%.1f L)",
			i+1, r.Tanggal.Format("2006-01-02"), r.JenisDt, r.Unit, r.RawUnit, r.Hm,
			r.IAwal, r.Awal, r.IIsi, r.Isi, r.IAkhir, r.Akhir)
	}

	for _, errStr := range result.Errors {
		t.Errorf("Error during parse: %s", errStr)
	}
}


func TestSaveParsedReports(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	now := time.Now()
	result := whatsapp.ParseSolarWA(db, sampleWA, &now)
	if len(result.Reports) == 0 {
		t.Fatalf("No reports parsed")
	}

	// Clean table first for testing
	db.Exec("TRUNCATE TABLE dt_solar_autowa")

	inserted, errors := whatsapp.SaveParsedReports(db, result.Reports)
	t.Logf("Inserted: %d rows", inserted)
	for _, e := range errors {
		t.Errorf("Insert error: %s", e)
	}

	// Verify from database
	var count int64
	db.Table("dt_solar_autowa").Count(&count)
	t.Logf("Rows in dt_solar_autowa after test: %d", count)
	if count != int64(len(result.Reports)) {
		t.Errorf("Expected %d rows, got %d", len(result.Reports), count)
	}

	// Print bot reply text simulation
	reply := whatsapp.FormatParseResult(result, inserted, errors)
	t.Logf("\n=== SIMULATED BOT WHATSAPP REPLY ===\n%s\n", reply)
}


func TestGroupFilter(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	// 1. Set target group
	targetJID := "120363028372618291@g.us"
	db.Exec("INSERT INTO wa_config (conf_key, conf_value) VALUES ('wa_solar_group_id', ?) ON DUPLICATE KEY UPDATE conf_value = VALUES(conf_value)", targetJID)

	got := whatsapp.GetTargetSolarGroup(db)
	if got != targetJID {
		t.Errorf("Expected target group %s, got %s", targetJID, got)
	}
	t.Logf("Configured target solar group: %s", got)

	// Clean up after test
	db.Exec("DELETE FROM wa_config WHERE conf_key IN ('wa_solar_group_id', 'wa_solar_group_name')")
	cleared := whatsapp.GetTargetSolarGroup(db)
	if cleared != "" {
		t.Errorf("Expected empty after cleanup, got %s", cleared)
	}
	t.Logf("Cleaned up successfully, current target group: '%s'", cleared)
}


func TestParseDateWithTypo(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	testWA := `Laporan solar
Tgl: 26 NOV 026
Unit: sk05
Hm: 20865,0
Colokan 35cm
Isi solar: (jerigen)
Sesudah: (cm)`

	now := time.Now()
	res := whatsapp.ParseSolarWA(db, testWA, &now)
	if len(res.Reports) != 1 {
		t.Fatalf("Expected 1 report, got %d, errors: %v", len(res.Reports), res.Errors)
	}

	r := res.Reports[0]
	expectedDate := "2026-11-26"
	if r.Tanggal.Format("2006-01-02") != expectedDate {
		t.Errorf("Expected date %s, got %s", expectedDate, r.Tanggal.Format("2006-01-02"))
	}
	t.Logf("Successfully parsed date with typo '26 NOV 026' -> %s", r.Tanggal.Format("2006-01-02"))
}


func TestAlphanumericUnitMatching(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	testCases := []struct {
		inputUnit    string
		expectedUnit string
	}{
		{"sk05", "SK200-10 05"},
		{"SK.05", "SK200-10 05"},
		{"SK-05", "SK200-10 05"},
		{"SK 05", "SK200-10 05"},
		{"komatsu", "PC200-8"},
		{"KOMATSU.", "PC200-8"},
		{"SK 200 (04 bleker", "KOB 04"},
		{"SK200-04", "KOB 04"},
		{"SK.330.02", "SK330-8 02"},
		{"sk 330 02", "SK330-8 02"},
		{"sk.330.02", "SK330-8 02"},
		{"330.01", "SK330-8"},
		{"330 01", "SK330-8"},
		{"330-01", "SK330-8"},
		{"LDR.cat.950.g.02", "CAT 950G 02"},
		{"ldr cat 950 g 02", "CAT 950G 02"},
		{"SK.200.03", "KOB 03"},
		{"KOB 03", "KOB 03"},
		{"kob-03", "KOB 03"},
	}

	now := time.Now()
	for _, tc := range testCases {
		msg := fmt.Sprintf("Laporan solar\nTgl: 27/11/2026\nUnit: %s\nHm: 1000\nColokan 30cm\nIsi solar: (jerigen)\nSesudah: (cm)", tc.inputUnit)
		res := whatsapp.ParseSolarWA(db, msg, &now)
		if len(res.Reports) == 0 {
			t.Errorf("Failed to parse unit '%s': %v", tc.inputUnit, res.Errors)
			continue
		}
		got := res.Reports[0].Unit
		if got != tc.expectedUnit {
			t.Errorf("Unit '%s' matched to '%s', expected '%s'", tc.inputUnit, got, tc.expectedUnit)
		} else {
			t.Logf("✓ '%s' successfully matched to '%s'", tc.inputUnit, got)
		}
	}
}

func TestLtrAndSebelumIsiFormat(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	// 1. Format Lengkap dengan "Sebelum isi", "360 ltr", dan "Sesudah isi"
	msgFull := `Laporan Solar
Tanggal : 29 Nov 2026
Unit : sk330 02
HM : 26160.9
Sebelum isi : 12cm
Isi Solar : 360 ltr
Sesudah isi : 59 cm`

	now := time.Now()
	res := whatsapp.ParseSolarWA(db, msgFull, &now)
	if len(res.Reports) != 1 {
		t.Fatalf("Expected 1 report, got %d, errors: %v", len(res.Reports), res.Errors)
	}
	r := res.Reports[0]
	if r.Unit != "SK330-8 02" {
		t.Errorf("Expected unit SK330-8 02, got %s", r.Unit)
	}
	if r.JenisDt != "isi" {
		t.Errorf("Expected jenis 'isi', got %s", r.JenisDt)
	}
	if r.IAwal != "12 cm" {
		t.Errorf("Expected IAwal '12 cm', got %s", r.IAwal)
	}
	if r.IIsi != "360 ltr" {
		t.Errorf("Expected IIsi '360 ltr', got %s", r.IIsi)
	}
	if r.Isi != 360 {
		t.Errorf("Expected Isi 360 L, got %v", r.Isi)
	}
	if r.IAkhir != "59 cm" {
		t.Errorf("Expected IAkhir '59 cm', got %s", r.IAkhir)
	}
	t.Logf("✓ TestLtrAndSebelumIsiFormat Passed: Unit=%s, IAwal=%s, IIsi=%s (%.1fL), IAkhir=%s",
		r.Unit, r.IAwal, r.IIsi, r.Isi, r.IAkhir)

	// 2. Format ketika "Isi Solar" dan "Sesudah isi" kosong / template
	msgEmptyIsi := `Laporan Solar
Tanggal : 29 Nov 2026
Unit : sk330 02
HM : 26160.9
Sebelum isi : 12cm
Isi Solar :
Sesudah isi :`

	res2 := whatsapp.ParseSolarWA(db, msgEmptyIsi, &now)
	if len(res2.Reports) != 1 {
		t.Fatalf("Expected 1 report, got %d, errors: %v", len(res2.Reports), res2.Errors)
	}
	r2 := res2.Reports[0]
	if r2.JenisDt != "trigger" {
		t.Errorf("Expected jenis 'trigger', got %s", r2.JenisDt)
	}
	if r2.IAwal != "12 cm" {
		t.Errorf("Expected IAwal '12 cm', got %s", r2.IAwal)
	}
	if r2.Isi != 0 {
		t.Errorf("Expected Isi 0, got %v", r2.Isi)
	}
	t.Logf("✓ TestSebelumIsiOnlyWithoutRefill Passed: Unit=%s, IAwal=%s, Jenis=%s",
		r2.Unit, r2.IAwal, r2.JenisDt)

	// 3. Format kiriman caption gambar (Unit:kob SK.05, Colokan:43.cm)
	msgCaption := `Laporan solar
Tgl 29/11/2026
Unit:kob SK.05
HM:20892.5
Colokan:43.cm`

	res3 := whatsapp.ParseSolarWA(db, msgCaption, &now)
	if len(res3.Reports) != 1 {
		t.Fatalf("Expected 1 report, got %d, errors: %v", len(res3.Reports), res3.Errors)
	}
	r3 := res3.Reports[0]
	if r3.Unit != "SK200-10 05" {
		t.Errorf("Expected unit SK200-10 05, got %s", r3.Unit)
	}
	if r3.IAwal != "43 cm" {
		t.Errorf("Expected IAwal '43 cm', got %s", r3.IAwal)
	}
	if r3.JenisDt != "trigger" {
		t.Errorf("Expected jenis 'trigger', got %s", r3.JenisDt)
	}
	t.Logf("✓ TestCaptionWithColokanDot Passed: Unit=%s, IAwal=%s, Jenis=%s",
		r3.Unit, r3.IAwal, r3.JenisDt)
}

func TestValidationNotes(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	// Ambil data acuan unit SK330-8 02 saat ini di database
	type UnitRow struct {
		Unit      string
		Hm        float64
		Sisasolar float64
		Konsumsi  float64
	}
	var u UnitRow
	err = db.Table("dt_solar_unit").Where("unit = ?", "SK330-8 02").First(&u).Error
	if err != nil {
		t.Fatalf("Failed to query SK330-8 02: %v", err)
	}
	prevSolarLiter := u.Sisasolar
	var autowaRow struct {
		Awal  float64
		Akhir float64
	}
	if res := db.Table("dt_solar_autowa").
		Select("COALESCE(awal, 0) as awal, COALESCE(akhir, 0) as akhir").
		Where("unit = ?", "SK330-8 02").
		Order("tgl DESC, jam DESC, id DESC").
		Limit(1).
		Scan(&autowaRow); res.Error == nil && res.RowsAffected > 0 {
		if autowaRow.Akhir > 0 {
			prevSolarLiter = autowaRow.Akhir
		} else if autowaRow.Awal > 0 {
			prevSolarLiter = autowaRow.Awal
		}
	}
	prevCm := prevSolarLiter / u.Konsumsi
	t.Logf("Acuan Unit: %s | HM DB: %.1f | Sisa Pembanding: %.1f L (%.1f cm)", u.Unit, u.Hm, prevSolarLiter, prevCm)

	now := time.Now()

	// 1. Uji Kasus 1: HM lebih kecil dari data dt_solar_unit.hm
	msgLowHM := fmt.Sprintf("Laporan Solar\nTanggal: 29 Nov 2026\nUnit: sk330 02\nHM: %.1f\nColokan: %.0f cm", u.Hm-10.0, prevCm)
	res1 := whatsapp.ParseSolarWA(db, msgLowHM, &now)
	if len(res1.Reports) == 0 {
		t.Fatalf("Gagal parse msgLowHM")
	}
	foundNote1 := false
	for _, n := range res1.Reports[0].Notes {
		if strings.Contains(n, "HM terindikasi salah, mohon cek ulang HM yang dilaporkan") {
			foundNote1 = true
			t.Logf("✓ Kasus 1 Berhasil: %s", n)
		}
	}
	if !foundNote1 {
		t.Errorf("Kasus 1 GAGAL: Note HM terindikasi salah tidak muncul! Notes: %v", res1.Reports[0].Notes)
	}

	// 2. Uji Kasus 2: Colokan sebelum isi lebih besar dari sisasolar sebelumnya
	msgColokanNaik := fmt.Sprintf("Laporan Solar\nTanggal: 29 Nov 2026\nUnit: sk330 02\nHM: %.1f\nColokan: %.0f cm", u.Hm+5.0, prevCm+15.0)
	res2 := whatsapp.ParseSolarWA(db, msgColokanNaik, &now)
	if len(res2.Reports) == 0 {
		t.Fatalf("Gagal parse msgColokanNaik")
	}
	foundNote2 := false
	for _, n := range res2.Reports[0].Notes {
		if strings.Contains(n, "colokan terindikasi bertambah dari sebelumnya, mohon laporkan pengisian solar?") {
			foundNote2 = true
			t.Logf("✓ Kasus 2 Berhasil: %s", n)
		}
	}
	if !foundNote2 {
		t.Errorf("Kasus 2 GAGAL: Note colokan bertambah tidak muncul! Notes: %v", res2.Reports[0].Notes)
	}

	// 3. Uji Kasus 3: Colokan berkurang tapi HM sama persis (indikasi susut solar tanpa pemakaian)
	msgSusut := fmt.Sprintf("Laporan Solar\nTanggal: 29 Nov 2026\nUnit: sk330 02\nHM: %.1f\nColokan: %.0f cm", u.Hm, prevCm-10.0)
	res3 := whatsapp.ParseSolarWA(db, msgSusut, &now)
	if len(res3.Reports) == 0 {
		t.Fatalf("Gagal parse msgSusut")
	}
	foundNote3 := false
	for _, n := range res3.Reports[0].Notes {
		if strings.Contains(n, "terindikasi susut solar tanpa pemakaian unit. Mohon crosscek kembali HM & Colokan, dan cek kebocoran pada tangki") {
			foundNote3 = true
			t.Logf("✓ Kasus 3 Berhasil: %s", n)
		}
	}
	if !foundNote3 {
		t.Errorf("Kasus 3 GAGAL: Note susut solar tidak muncul! Notes: %v", res3.Reports[0].Notes)
	}

	// 4. Verifikasi Tampilan Output FormatParseResult
	formatted := whatsapp.FormatParseResult(res3, 0, nil)
	t.Logf("\n=== CONTOH TAMPILAN BALASAN BOT DI WHATSAPP (GAGAL PARSE) ===\n%s", formatted)
	if !strings.Contains(formatted, "GAGAL PARSE LAPORAN SOLAR") {
		t.Errorf("FormatParseResult tidak memuat GAGAL PARSE LAPORAN SOLAR!")
	}
	if !strings.Contains(formatted, "_Unit SK330-8 02, terindikasi susut solar") {
		t.Errorf("FormatParseResult tidak memuat catatan miring!")
	}
}


func TestSampleFormatsNew(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	now := time.Now()

	// Sample 1: Isi Solar (299,ltr) + Sebelum(34.cm) + Sesudah (73.cm)
	sample1 := `*Laporan Solar*
Tanggal: 30.nov.2026
Unit: 330.01
HM: 14977,5
Sebelum(34.cm)
Isi Solar (299,ltr)
Sesudah (73.cm)`

	res1 := whatsapp.ParseSolarWA(db, sample1, &now)
	if len(res1.Errors) > 0 || len(res1.Reports) != 1 {
		t.Fatalf("Sample 1 gagal parse: reports=%d errors=%v", len(res1.Reports), res1.Errors)
	}
	r1 := res1.Reports[0]
	if r1.JenisDt != "isi" || r1.Isi != 299 || r1.IIsi != "299 ltr" || r1.IAwal != "34 cm" || r1.IAkhir != "73 cm" || r1.Hm != 14977.5 {
		t.Fatalf("Sample 1 hasil tidak sesuai: %+v", r1)
	}
	t.Logf("✓ Sample 1 OK: Unit=%s Tgl=%s HM=%.1f Awal=%s Isi=%s (%.1fL) Akhir=%s",
		r1.Unit, r1.Tanggal.Format("2006-01-02"), r1.Hm, r1.IAwal, r1.IIsi, r1.Isi, r1.IAkhir)

	// Sample 2: Tgl:30/11/26 + salam pembuka + zero-width char
	sample2 := "Pagi pak\n\u200bLaporan solar\n\u200bTgl:30/11/26\nUnit:kob05\nHm:20907,3h\nColokan 50cm\nIsi solar:(jerigen)\nSesudah:(cm)"
	res2 := whatsapp.ParseSolarWA(db, sample2, &now)
	if len(res2.Errors) > 0 || len(res2.Reports) != 1 {
		t.Fatalf("Sample 2 gagal parse: reports=%d errors=%v", len(res2.Reports), res2.Errors)
	}
	r2 := res2.Reports[0]
	if r2.Tanggal.Format("2006-01-02") != "2026-11-30" || r2.Hm != 20907.3 || r2.IAwal != "50 cm" || r2.JenisDt != "trigger" {
		t.Fatalf("Sample 2 hasil tidak sesuai: %+v", r2)
	}
	t.Logf("✓ Sample 2 OK: Unit=%s Tgl=%s HM=%.1f Awal=%s Jenis=%s",
		r2.Unit, r2.Tanggal.Format("2006-01-02"), r2.Hm, r2.IAwal, r2.JenisDt)

	// Sample 3: Tgl/1/12/26 + awalan titik (.unit, .colokan, .isi, .ebelum, .sesudah) + typo jrigen
	sample3 := `Laporan solar
Tgl/1/12/26
.unit:kob.04
HM:07466.1
.colokan solar:48.cm
.isi solar:(jrigen)
.ebelum:(....)
.sesudah:(...)`

	res3 := whatsapp.ParseSolarWA(db, sample3, &now)
	if len(res3.Errors) > 0 || len(res3.Reports) != 1 {
		t.Fatalf("Sample 3 gagal parse: reports=%d errors=%v", len(res3.Reports), res3.Errors)
	}
	r3 := res3.Reports[0]
	if r3.Tanggal.Format("2006-01-02") != "2026-12-01" || r3.Hm != 7466.1 || r3.IAwal != "48 cm" || r3.JenisDt != "trigger" {
		t.Fatalf("Sample 3 hasil tidak sesuai: %+v", r3)
	}
	t.Logf("✓ Sample 3 OK: Unit=%s Tgl=%s HM=%.1f Awal=%s Jenis=%s",
		r3.Unit, r3.Tanggal.Format("2006-01-02"), r3.Hm, r3.IAwal, r3.JenisDt)

	// Sample 3b: Variasi isi terisi pakai .isi solar: 5 jrigen dan .sesudah: 60 cm
	sample3b := `Laporan solar
Tgl/1/12/26
.unit:kob.04
HM:07466.1
.ebelum: 40cm
.isi solar: 5 jrigen
.sesudah: 60 cm`

	res3b := whatsapp.ParseSolarWA(db, sample3b, &now)
	if len(res3b.Errors) > 0 || len(res3b.Reports) != 1 {
		t.Fatalf("Sample 3b gagal parse: reports=%d errors=%v", len(res3b.Reports), res3b.Errors)
	}
	r3b := res3b.Reports[0]
	if r3b.JenisDt != "isi" || r3b.Isi != 100 || r3b.IAwal != "40 cm" || r3b.IAkhir != "60 cm" {
		t.Fatalf("Sample 3b hasil tidak sesuai: %+v", r3b)
	}
	t.Logf("✓ Sample 3b OK: Unit=%s Awal=%s Isi=%s (%.1fL) Akhir=%s",
		r3b.Unit, r3b.IAwal, r3b.IIsi, r3b.Isi, r3b.IAkhir)
}


func TestDtSolarUnitAliasLookup(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	// Insert temporary custom alias in dt_solar_unit_alias for unit_id = 8 (KOB 04)
	customAlias := "EXCAVATOR KUNING PION"
	if err := db.Exec("INSERT INTO dt_solar_unit_alias (unit_id, alias) VALUES (?, ?)", 8, customAlias).Error; err != nil {
		t.Fatalf("Gagal insert test alias: %v", err)
	}
	defer func() {
		db.Exec("DELETE FROM dt_solar_unit_alias WHERE unit_id = ? AND alias = ?", 8, customAlias)
	}()

	now := time.Now()
	msg := `Laporan Solar
Tanggal: 01/12/2026
Unit: excavator.kuning pion
HM: 7500.5
Colokan: 45 cm`

	res := whatsapp.ParseSolarWA(db, msg, &now)
	if len(res.Errors) > 0 || len(res.Reports) != 1 {
		t.Fatalf("Gagal parse unit dari dt_solar_unit_alias: reports=%d errors=%v", len(res.Reports), res.Errors)
	}
	if res.Reports[0].Unit != "KOB 04" {
		t.Fatalf("Expected Unit KOB 04, got %s", res.Reports[0].Unit)
	}
	t.Logf("✓ Alias custom '%s' berhasil resolve ke Unit=%s via dt_solar_unit_alias", res.Reports[0].RawUnit, res.Reports[0].Unit)
}

func TestAutowaLatestFuelPriority(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	// Unit uji: KOB 04 (konsumsi ~4.96 L/cm, hm di dt_solar_unit = 7449.0)
	unitName := "KOB 04"
	tag := "TEST_AUTOWA_PRIORITY"
	defer func() {
		db.Exec("DELETE FROM dt_solar_autowa WHERE unit = ? AND raw_unit = ?", unitName, tag)
	}()

	now := time.Now()

	// 1. Insert baris autowa terbaru dengan akhir = 248.0 L (50 cm) & awal = 99.2 L (20 cm), hm jauh lebih tinggi (99999)
	if err := db.Exec(`INSERT INTO dt_solar_autowa (tgl, jam, unit, raw_unit, hm, i_awal, i_isi, i_akhir, awal, isi, akhir, jns_dt)
		VALUES ('2099-12-30', 10, ?, ?, 99999, '20 cm', '150 ltr', '50 cm', 99.2, 150, 248.0, 'isi')`, unitName, tag).Error; err != nil {
		t.Fatalf("Gagal insert autowa row 1: %v", err)
	}

	// Kirim laporan colokan 45 cm (< akhir 50 cm, > awal 20 cm), HM 7500 (> dt_solar_unit.hm 7449.0, < autowa hm 99999)
	// Harusnya TIDAK ada note HM salah (karena HM hanya cek dt_solar_unit) & TIDAK ada note colokan bertambah (karena 45 < 50 cm)
	msg1 := "Laporan Solar\nTanggal: 31 Des 2099\nUnit: kob.04\nHM: 7500\nColokan: 45 cm"
	res1 := whatsapp.ParseSolarWA(db, msg1, &now)
	if len(res1.Reports) != 1 || len(res1.Reports[0].Notes) != 0 {
		t.Fatalf("Kasus 1 (akhir=50cm, HM=7500) seharusnya tidak memicu note, dapat: %+v", res1)
	}
	t.Logf("✓ Kasus 1 OK: akhir=50cm dipakai (45cm aman), autowa.hm=99999 diabaikan (HM cek dt_solar_unit)")

	// Kirim colokan 55 cm (> akhir 50 cm) -> harusnya memicu note colokan bertambah
	msg1b := "Laporan Solar\nTanggal: 31 Des 2099\nUnit: kob.04\nHM: 7500\nColokan: 55 cm"
	res1b := whatsapp.ParseSolarWA(db, msg1b, &now)
	if len(res1b.Reports) != 1 || len(res1b.Reports[0].Notes) == 0 {
		t.Fatalf("Kasus 1b (55cm > akhir 50cm) seharusnya memicu note colokan bertambah!")
	}
	t.Logf("✓ Kasus 1b OK: %s", res1b.Reports[0].Notes[0])

	// 2. Insert baris autowa lebih baru (tgl sama 2099-12-30, jam 18 > 10) dengan akhir = 0, awal = 148.8 L (30 cm)
	if err := db.Exec(`INSERT INTO dt_solar_autowa (tgl, jam, unit, raw_unit, hm, i_awal, i_isi, i_akhir, awal, isi, akhir, jns_dt)
		VALUES ('2099-12-30', 18, ?, ?, 99999, '30 cm', '', '', 148.8, 0, 0, 'trigger')`, unitName, tag).Error; err != nil {
		t.Fatalf("Gagal insert autowa row 2: %v", err)
	}

	// Sekarang pembanding harusnya awal = 30 cm (karena akhir == 0). Kirim 35 cm -> harus memicu note colokan bertambah!
	msg2 := "Laporan Solar\nTanggal: 31 Des 2099\nUnit: kob.04\nHM: 7505\nColokan: 35 cm"
	res2 := whatsapp.ParseSolarWA(db, msg2, &now)
	if len(res2.Reports) != 1 || len(res2.Reports[0].Notes) == 0 {
		t.Fatalf("Kasus 2 (akhir=0 -> awal=30cm, lapor 35cm) seharusnya memicu note colokan bertambah!")
	}
	t.Logf("✓ Kasus 2 OK (jam lebih besar & akhir=0 pakai awal=30cm): %s", res2.Reports[0].Notes[0])
}

func TestProgressiveTankSK05(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	unitName := "SK200-10 05"
	tag := "TEST_PROGRESSIVE_SK05"
	defer func() {
		db.Exec("DELETE FROM dt_solar_autowa WHERE unit = ? AND raw_unit = ?", unitName, tag)
	}()

	now := time.Now()

	// Insert latest autowa row: akhir = 244.65 L (= 55 cm pada level1=51, k1=4.65, k2=1.875)
	if err := db.Exec(`INSERT INTO dt_solar_autowa (tgl, jam, unit, raw_unit, hm, i_awal, i_isi, i_akhir, awal, isi, akhir, jns_dt)
		VALUES ('2099-12-30', 10, ?, ?, 99999, '48 cm', '21.45 ltr', '55 cm', 223.2, 21.45, 244.65, 'isi')`, unitName, tag).Error; err != nil {
		t.Fatalf("Gagal insert autowa row: %v", err)
	}

	// Kirim colokan 53 cm (< 55 cm, HM lebih tinggi dari dt_solar_unit.hm) -> harusnya aman (tidak memicu note tambah) dan Awal = 240.9 L
	msgSafe := "Laporan Solar\nTanggal: 31 Des 2099\nUnit: sk05\nHM: 30000\nColokan: 53 cm"
	resSafe := whatsapp.ParseSolarWA(db, msgSafe, &now)
	if len(resSafe.Reports) != 1 || len(resSafe.Reports[0].Notes) != 0 {
		t.Fatalf("Kasus aman (53 cm < 55 cm = 244.65 L) seharusnya tidak memicu note, dapat: %+v", resSafe)
	}
	if resSafe.Reports[0].Awal < 240.89 || resSafe.Reports[0].Awal > 240.91 {
		t.Fatalf("Konversi 53 cm seharusnya ~240.90 L, dapat: %.4f", resSafe.Reports[0].Awal)
	}

	// Kirim colokan 56 cm (> 55 cm) -> harus memicu note colokan bertambah!
	msgUp := "Laporan Solar\nTanggal: 31 Des 2099\nUnit: sk05\nHM: 30000\nColokan: 56 cm"
	resUp := whatsapp.ParseSolarWA(db, msgUp, &now)
	if len(resUp.Reports) != 1 || len(resUp.Reports[0].Notes) == 0 {
		t.Fatalf("Kasus 56 cm (> 55 cm) seharusnya memicu note colokan bertambah!")
	}
	t.Logf("✓ TestProgressiveTankSK05 OK: 53 cm=%.2f L (aman), 56 cm memicu note: %s", resSafe.Reports[0].Awal, resUp.Reports[0].Notes[0])
}

func TestHandleCommandUnit(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	out := whatsapp.HandleCommandUnit(db, "KOB 05")
	t.Logf("\n=== /unit KOB 05 ===\n%s", out)
	if !strings.Contains(out, "SK200-10 05") || !strings.Contains(out, "Pion") || !strings.Contains(out, "HM") || !strings.Contains(out, "Sisa Solar") {
		t.Fatalf("Output /unit KOB 05 tidak sesuai: %s", out)
	}

	outTank := whatsapp.HandleCommandUnit(db, "TANGKI-CCK")
	t.Logf("\n=== /unit TANGKI-CCK ===\n%s", outTank)
	if !strings.Contains(outTank, "TANGKI-CCK") || !strings.Contains(outTank, "Cicangkal") {
		t.Fatalf("Output /unit TANGKI-CCK tidak sesuai: %s", outTank)
	}

	outEmpty := whatsapp.HandleCommandUnit(db, "")
	if !strings.Contains(outEmpty, "/unit [nama_unit]") {
		t.Fatalf("Output /unit kosong tidak sesuai: %s", outEmpty)
	}

	outNotFound := whatsapp.HandleCommandUnit(db, "UNIT-NONEXISTENT-999")
	if !strings.Contains(outNotFound, "tidak ditemukan") {
		t.Fatalf("Output /unit tidak ditemukan tidak sesuai: %s", outNotFound)
	}
}

func TestColokanAkhirMultiline(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	now := time.Now()
	msg := `Laporan solar
TGL 2/12/2026
Unit Komatsu
Hm01406.3
Colokan awal 6 cm
Di isi (10 jerigen
Colokan 48 cm`

	res := whatsapp.ParseSolarWA(db, msg, &now)
	if len(res.Reports) != 1 || len(res.Errors) > 0 {
		t.Fatalf("Gagal parse multiline colokan akhir: reports=%d errors=%v", len(res.Reports), res.Errors)
	}

	r := res.Reports[0]
	if r.Unit != "PC200-8" || r.JenisDt != "isi" || r.IAwal != "6 cm" || r.IIsi != "10 jerigen" || r.Isi != 200 || r.IAkhir != "48 cm" {
		t.Fatalf("Hasil parse tidak sesuai: %+v", r)
	}
	t.Logf("✓ Multiline Colokan Akhir OK: Unit=%s HM=%.1f Awal=%s (%.2fL) Isi=%s (%.1fL) Akhir=%s (%.2fL)",
		r.Unit, r.Hm, r.IAwal, r.Awal, r.IIsi, r.Isi, r.IAkhir, r.Akhir)

	// Varian eksplisit "Colokan akhir 48 cm"
	msg2 := strings.Replace(msg, "Colokan 48 cm", "Colokan akhir 48 cm", 1)
	res2 := whatsapp.ParseSolarWA(db, msg2, &now)
	if len(res2.Reports) != 1 || res2.Reports[0].IAkhir != "48 cm" {
		t.Fatalf("Varian Colokan akhir gagal: %+v", res2)
	}
}

func TestUpdatedVsInWaAndAutoCalcAkhir(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	now := time.Now()

	// 1. Test PC200-8 (updated 2026-12-03 10:17 > in_wa 2026-12-02 16:57):
	// patokan dari dt_solar_unit.sisasolar (228.24L ≈ 48.1 cm), sehingga Colokan:35.cm valid tanpa error!
	msgPC := "Laporan solar\nTgl/3/12/2026\nUnit:Komatsu\nHM:01408.9\nColokan:35.cm"
	resPC := whatsapp.ParseSolarWA(db, msgPC, &now)
	if len(resPC.Reports) != 1 || len(resPC.Reports[0].Notes) != 0 {
		t.Fatalf("PC200-8 seharusnya memakai dt_solar_unit.sisasolar (48.1cm > 35cm), dapat notes: %+v", resPC)
	}
	t.Logf("✓ updated > in_wa OK: PC200-8 Colokan 35cm aman terhadap dt_solar_unit.sisasolar")

	// 2. Test autowa in_wa > dt_solar_unit.updated: patokan harus dari dt_solar_autowa.akhir
	unitName := "KOB 04"
	tag := "TEST_UPDATED_VS_INWA"
	defer func() {
		db.Exec("DELETE FROM dt_solar_autowa WHERE unit = ? AND raw_unit = ?", unitName, tag)
	}()

	if err := db.Exec(`INSERT INTO dt_solar_autowa (tgl, jam, unit, raw_unit, hm, i_awal, i_isi, i_akhir, awal, isi, akhir, in_wa, jns_dt)
		VALUES ('2099-12-30', 10, ?, ?, 7500, '20 cm', '50 ltr', '', 99.2, 50, 149.2, '2099-12-30 10:00:00', 'isi')`, unitName, tag).Error; err != nil {
		t.Fatalf("Gagal insert test row: %v", err)
	}

	// akhir = 149.2L ≈ 30.1 cm -> lapor 35cm harus ditolak
	msgKob := "Laporan solar\nTgl: 31/12/2099\nUnit: KOB 04\nHM: 7505\nColokan: 35 cm"
	resKob := whatsapp.ParseSolarWA(db, msgKob, &now)
	if len(resKob.Reports) != 1 || len(resKob.Reports[0].Notes) == 0 {
		t.Fatalf("in_wa > updated seharusnya memakai autowa.akhir (30.1cm < 35cm), harusnya memicu note!")
	}
	t.Logf("✓ in_wa > updated OK: memakai autowa.akhir (149.2L), memicu note: %s", resKob.Reports[0].Notes[0])

	// 3. Test "isi" tanpa colokan akhir: kolom Akhir dibantu kalkulasi (Awal + Isi), IAkhir tetap kosong
	msgIsiOnly := "Laporan solar\nTgl: 31/12/2099\nUnit: KOB 04\nHM: 7505\nColokan awal 20 cm\nDi isi 10 jerigen"
	resIsi := whatsapp.ParseSolarWA(db, msgIsiOnly, &now)
	if len(resIsi.Reports) != 1 || len(resIsi.Errors) > 0 {
		t.Fatalf("Gagal parse isi tanpa colokan akhir: %+v", resIsi)
	}
	ri := resIsi.Reports[0]
	if ri.IAkhir != "" {
		t.Fatalf("IAkhir seharusnya kosong, dapat: '%s'", ri.IAkhir)
	}
	expectedAkhir := ri.Awal + ri.Isi
	if ri.Akhir < expectedAkhir-0.02 || ri.Akhir > expectedAkhir+0.02 {
		t.Fatalf("Akhir kalkulasi seharusnya %.2f (%.2f + %.2f), dapat: %.2f", expectedAkhir, ri.Awal, ri.Isi, ri.Akhir)
	}
	t.Logf("✓ Kalkulasi Akhir otomatis OK: Awal=%.2f + Isi=%.2f => Akhir=%.2f (IAkhir='%s')", ri.Awal, ri.Isi, ri.Akhir, ri.IAkhir)
}

func TestColokanTolerance1Cm(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	unitName := "KOB 04"
	tag := "TEST_TOLERANCE_1CM"
	defer func() {
		db.Exec("DELETE FROM dt_solar_autowa WHERE unit = ? AND raw_unit = ?", unitName, tag)
	}()

	var unitHM float64
	if err := db.Table("dt_solar_unit").Select("hm").Where("unit = ?", unitName).Scan(&unitHM).Error; err != nil {
		t.Fatalf("Gagal query HM KOB 04: %v", err)
	}

	// Set autowa terbaru dengan akhir = 148.8 L (30.0 cm pada KOB 04, k=4.958)
	if err := db.Exec(`INSERT INTO dt_solar_autowa (tgl, jam, unit, raw_unit, hm, i_awal, i_isi, i_akhir, awal, isi, akhir, in_wa, jns_dt)
		VALUES ('2099-12-30', 10, ?, ?, ?, '20 cm', '50 ltr', '30 cm', 99.16, 49.58, 148.74, '2099-12-30 10:00:00', 'isi')`, unitName, tag, unitHM).Error; err != nil {
		t.Fatalf("Gagal insert test row: %v", err)
	}

	now := time.Now()

	// 1. Selisih +1 cm (31 cm vs 30.0 cm) dengan HM >= unitHM -> masih dalam toleransi (aman)
	msgWithinUp := fmt.Sprintf("Laporan solar\nTgl: 31/12/2099\nUnit: KOB 04\nHM: %.1f\nColokan: 31 cm", unitHM+1)
	res1 := whatsapp.ParseSolarWA(db, msgWithinUp, &now)
	if len(res1.Reports) != 1 || len(res1.Reports[0].Notes) != 0 {
		t.Fatalf("31 cm (+1 cm dari 30.0 cm) seharusnya lolos toleransi 1cm, dapat notes: %+v", res1)
	}

	// 2. Selisih +2 cm (32 cm vs 30.0 cm) -> melebihi toleransi 1 cm, harus ditolak
	msgOverUp := fmt.Sprintf("Laporan solar\nTgl: 31/12/2099\nUnit: KOB 04\nHM: %.1f\nColokan: 32 cm", unitHM+1)
	res2 := whatsapp.ParseSolarWA(db, msgOverUp, &now)
	if len(res2.Reports) != 1 || len(res2.Reports[0].Notes) == 0 {
		t.Fatalf("32 cm (+2 cm dari 30.0 cm) seharusnya memicu note colokan bertambah!")
	}

	// 3. Selisih -1 cm (29 cm vs 30.0 cm) dengan HM sama -> masih dalam toleransi 1 cm (aman)
	msgWithinDown := fmt.Sprintf("Laporan solar\nTgl: 31/12/2099\nUnit: KOB 04\nHM: %.1f\nColokan: 29 cm", unitHM)
	res3 := whatsapp.ParseSolarWA(db, msgWithinDown, &now)
	if len(res3.Reports) != 1 || len(res3.Reports[0].Notes) != 0 {
		t.Fatalf("29 cm (-1 cm dari 30.0 cm) dengan HM sama seharusnya lolos toleransi 1cm, dapat notes: %+v", res3)
	}

	// 4. Selisih -2 cm (28 cm vs 30.0 cm) dengan HM sama -> memicu susut solar
	msgOverDown := fmt.Sprintf("Laporan solar\nTgl: 31/12/2099\nUnit: KOB 04\nHM: %.1f\nColokan: 28 cm", unitHM)
	res4 := whatsapp.ParseSolarWA(db, msgOverDown, &now)
	if len(res4.Reports) != 1 || len(res4.Reports[0].Notes) == 0 {
		t.Fatalf("28 cm (-2 cm dari 30.0 cm) dengan HM sama seharusnya memicu note susut solar!")
	}

	t.Logf("✓ Toleransi 1 cm OK (31cm & 29cm aman; 32cm & 28cm terdeteksi)")
}

func TestHandleCommandNopolBanStoring(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	outWithBan := whatsapp.HandleCommandNopol(db, "B 9378 JYV")
	t.Logf("\n=== /nopol B 9378 JYV ===\n%s", outWithBan)
	if !strings.Contains(outWithBan, "----------\n*BAN STORING*:\n") ||
		!strings.Contains(outWithBan, "- D6E3B0588") ||
		!strings.Contains(outWithBan, "- D6L1B0201") {
		t.Fatalf("Output /nopol B 9378 JYV tidak memuat daftar ban storing yang diharapkan: %s", outWithBan)
	}

	outNoSpace := whatsapp.HandleCommandNopol(db, "B9378JYV")
	if !strings.Contains(outNoSpace, "- D6E3B0588") {
		t.Fatalf("Output /nopol tanpa spasi gagal mencocokkan ban storing: %s", outNoSpace)
	}

	outWithoutBan := whatsapp.HandleCommandNopol(db, "B 9026 IR")
	t.Logf("\n=== /nopol B 9026 IR ===\n%s", outWithoutBan)
	if strings.Contains(outWithoutBan, "BAN STORING") {
		t.Fatalf("Output /nopol B 9026 IR seharusnya tidak menampilkan BAN STORING: %s", outWithoutBan)
	}
}

func TestHandleCommandSpkPrior(t *testing.T) {
	dsnHo := "boby:Boby@150926@tcp(10.2.1.2:3306)/workshop?charset=utf8mb4&parseTime=True&loc=Local&timeout=5s"
	dbHo, err := gorm.Open(mysql.Open(dsnHo), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect HO DB: %v", err)
	}

	outAll := whatsapp.HandleCommandSpkPrior(dbHo, "")
	t.Logf("\n=== /spkprior (ALL) ===\n%s", outAll)
	if !strings.Contains(outAll, "==========\n*CICANGKAL*\n==========") {
		t.Fatalf("Output /spkprior (all) tidak memuat header *CICANGKAL*: %s", outAll)
	}

	outCck := whatsapp.HandleCommandSpkPrior(dbHo, "cicangkal")
	t.Logf("\n=== /spkprior cicangkal ===\n%s", outCck)
	if !strings.Contains(outCck, "==========\n*CICANGKAL*\n==========") {
		t.Fatalf("Output /spkprior cicangkal tidak memuat header *CICANGKAL*: %s", outCck)
	}
	if strings.Contains(outCck, "*CILEGON*") || strings.Contains(outCck, "*LAMPUNG*") {
		t.Fatalf("Output /spkprior cicangkal seharusnya hanya menampilkan Cicangkal: %s", outCck)
	}

	outUnknown := whatsapp.HandleCommandSpkPrior(dbHo, "SITE-TIDAK-ADA")
	if !strings.Contains(outUnknown, "Tidak ada data SPK prioritas") {
		t.Fatalf("Output /spkprior site tidak ada tidak sesuai: %s", outUnknown)
	}
}
