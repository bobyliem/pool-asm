package whatsapp_test

import (
	"strings"
	"testing"
	"time"

	"asm/service/whatsapp"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestParseStoringFormats1To5(t *testing.T) {
	refTime := time.Date(2026, 12, 16, 8, 30, 0, 0, time.Local)

	t.Run("Format1", func(t *testing.T) {
		msg := `INFO SETORING
CDD B
unit : canter
odo mtr : 38317
nopol : B 9725 jyu
nama sopir : arfan
no hp : 089681813138
kosong isi :  isi
kendala : ban bocor yang sebelah kiri bagian luar
kebutuhan : dongkrak - ban step
lokasi : Depan kantor kecamatan kronjo`

		res := whatsapp.ParseStoringWA(msg, false, &refTime)
		if len(res.MissingFields) != 0 {
			t.Fatalf("unexpected missing fields: %v", res.MissingFields)
		}
		r := res.Report
		if r.Tgl == nil || r.Tgl.Format("2006-01-02") != "2026-12-16" {
			t.Errorf("tgl = %v, want 2026-12-16", r.Tgl)
		}
		if r.Unit != "CANTER" {
			t.Errorf("unit = %q, want CANTER", r.Unit)
		}
		if r.Odometer != "38317" {
			t.Errorf("odometer = %q, want 38317", r.Odometer)
		}
		if r.Nopol != "B 9725 JYU" {
			t.Errorf("nopol = %q, want B 9725 JYU", r.Nopol)
		}
		if r.Nama != "Arfan" {
			t.Errorf("nama = %q, want Arfan", r.Nama)
		}
		if r.Hp != "089681813138" {
			t.Errorf("hp = %q, want 089681813138", r.Hp)
		}
		if r.Muatan != "Isi" {
			t.Errorf("muatan = %q, want Isi", r.Muatan)
		}
		if r.Kendala != "ban bocor yang sebelah kiri bagian luar" {
			t.Errorf("kendala = %q", r.Kendala)
		}
		if r.Kebutuhan != "dongkrak - ban step" {
			t.Errorf("kebutuhan = %q", r.Kebutuhan)
		}
		if r.Lokasi != "Depan kantor kecamatan kronjo" {
			t.Errorf("lokasi = %q", r.Lokasi)
		}
		if r.Foto != "Tidak" {
			t.Errorf("foto = %q, want Tidak", r.Foto)
		}
	})

	t.Run("Format2", func(t *testing.T) {
		msg := `INFO STORING 
tanggal :11-12-2026
Nopo: B 9568 fyz 
Unit : Isuzu giga
Planner : pak hedy
Nama :  agus sulaeman
No hp : 082114398554
Odo meter : 44166


Isi/kosong : isi 
Kendala :  pecah ban belakang
keperluan : ban 1 pcs ukuran 1100 dan perlengkapan bongkar pasang.
Lokasi= cilegon sebelum jembatan terate pas danau`

		res := whatsapp.ParseStoringWA(msg, true, &refTime)
		if len(res.MissingFields) != 0 {
			t.Fatalf("unexpected missing fields: %v", res.MissingFields)
		}
		r := res.Report
		if r.Tgl == nil || r.Tgl.Format("2006-01-02") != "2026-12-11" {
			t.Errorf("tgl = %v, want 2026-12-11", r.Tgl)
		}
		if r.Nopol != "B 9568 FYZ" {
			t.Errorf("nopol = %q, want B 9568 FYZ", r.Nopol)
		}
		if r.Unit != "ISUZU GIGA" {
			t.Errorf("unit = %q, want ISUZU GIGA", r.Unit)
		}
		if r.Planner != "Pak Hedy" {
			t.Errorf("planner = %q, want Pak Hedy", r.Planner)
		}
		if r.Nama != "Agus Sulaeman" {
			t.Errorf("nama = %q, want Agus Sulaeman", r.Nama)
		}
		if r.Hp != "082114398554" {
			t.Errorf("hp = %q, want 082114398554", r.Hp)
		}
		if r.Odometer != "44166" {
			t.Errorf("odometer = %q, want 44166", r.Odometer)
		}
		if r.Muatan != "Isi" {
			t.Errorf("muatan = %q, want Isi", r.Muatan)
		}
		if r.Kendala != "pecah ban belakang" {
			t.Errorf("kendala = %q", r.Kendala)
		}
		if r.Kebutuhan != "ban 1 pcs ukuran 1100 dan perlengkapan bongkar pasang." {
			t.Errorf("kebutuhan = %q", r.Kebutuhan)
		}
		if r.Lokasi != "cilegon sebelum jembatan terate pas danau" {
			t.Errorf("lokasi = %q", r.Lokasi)
		}
		if r.Foto != "Ada" {
			t.Errorf("foto = %q, want Ada", r.Foto)
		}
	})

	t.Run("Format3", func(t *testing.T) {
		msg := `impo storing
Typ unit isuzu giga
Tgl 11 Des
Plener pk Hedi
Nama junaedi
No B9564 fyz
No bak 2476
Odo 45376
No HP 085770351679
Posisi isian
Res area bogeg
Kendala ban kempes blakang
Dongkrak sama ban dua biji  ban blakang`

		res := whatsapp.ParseStoringWA(msg, false, &refTime)
		if len(res.MissingFields) != 0 {
			t.Fatalf("unexpected missing fields: %v", res.MissingFields)
		}
		r := res.Report
		if r.Tgl == nil || r.Tgl.Format("2006-01-02") != "2026-12-11" {
			t.Errorf("tgl = %v, want 2026-12-11", r.Tgl)
		}
		if r.Unit != "ISUZU GIGA" {
			t.Errorf("unit = %q, want ISUZU GIGA", r.Unit)
		}
		if r.Planner != "Pak Hedi" {
			t.Errorf("planner = %q, want Pak Hedi", r.Planner)
		}
		if r.Nama != "Junaedi" {
			t.Errorf("nama = %q, want Junaedi", r.Nama)
		}
		if r.Nopol != "B 9564 FYZ" {
			t.Errorf("nopol = %q, want B 9564 FYZ", r.Nopol)
		}
		if r.Nobak != "2476" {
			t.Errorf("nobak = %q, want 2476", r.Nobak)
		}
		if r.Odometer != "45376" {
			t.Errorf("odometer = %q, want 45376", r.Odometer)
		}
		if r.Hp != "085770351679" {
			t.Errorf("hp = %q, want 085770351679", r.Hp)
		}
		if r.Muatan != "Isi" {
			t.Errorf("muatan = %q, want Isi", r.Muatan)
		}
		if r.Lokasi != "Res area bogeg" {
			t.Errorf("lokasi = %q, want Res area bogeg", r.Lokasi)
		}
		if r.Kendala != "ban kempes blakang" {
			t.Errorf("kendala = %q, want ban kempes blakang", r.Kendala)
		}
		if r.Kebutuhan != "Dongkrak sama ban dua biji ban blakang" {
			t.Errorf("kebutuhan = %q", r.Kebutuhan)
		}
	})

	t.Run("Format4", func(t *testing.T) {
		msg := `INFO SETORING
CDD B
unit :ALBERTH 
odo mtr : 
nopol : B 9700JYU
nobak : 2320
nama supir: Aldi
no hp :083121174460
kosong isi : isian 
kendala : baud roda sebelah kiri patah 2 
kebutuhan : baud roda
lokasi : kronjo`

		res := whatsapp.ParseStoringWA(msg, false, &refTime)
		if len(res.MissingFields) != 0 {
			t.Fatalf("unexpected missing fields: %v", res.MissingFields)
		}
		r := res.Report
		if r.Unit != "ALBERTH" {
			t.Errorf("unit = %q, want ALBERTH", r.Unit)
		}
		if r.Odometer != "" {
			t.Errorf("odometer = %q, want empty", r.Odometer)
		}
		if r.Nopol != "B 9700 JYU" {
			t.Errorf("nopol = %q, want B 9700 JYU", r.Nopol)
		}
		if r.Nobak != "2320" {
			t.Errorf("nobak = %q, want 2320", r.Nobak)
		}
		if r.Nama != "Aldi" {
			t.Errorf("nama = %q, want Aldi", r.Nama)
		}
		if r.Hp != "083121174460" {
			t.Errorf("hp = %q, want 083121174460", r.Hp)
		}
		if r.Muatan != "Isi" {
			t.Errorf("muatan = %q, want Isi", r.Muatan)
		}
		if r.Kendala != "baud roda sebelah kiri patah 2" {
			t.Errorf("kendala = %q", r.Kendala)
		}
		if r.Kebutuhan != "baud roda" {
			t.Errorf("kebutuhan = %q", r.Kebutuhan)
		}
		if r.Lokasi != "kronjo" {
			t.Errorf("lokasi = %q", r.Lokasi)
		}
	})

	t.Run("Format5", func(t *testing.T) {
		msg := `INFO SETORING
CDD B
unit :ALBERTH 
odo mtr :77172
nopol : B 9727JYU
nobak : 23226
nama supir: jamani
no hp :08561317427
kosong isi : isian 
kendala : baud roda sebelah kiri patah 2 
kebutuhan : baud roda
lokasi : pion`

		res := whatsapp.ParseStoringWA(msg, false, &refTime)
		if len(res.MissingFields) != 0 {
			t.Fatalf("unexpected missing fields: %v", res.MissingFields)
		}
		r := res.Report
		if r.Unit != "ALBERTH" {
			t.Errorf("unit = %q, want ALBERTH", r.Unit)
		}
		if r.Odometer != "77172" {
			t.Errorf("odometer = %q, want 77172", r.Odometer)
		}
		if r.Nopol != "B 9727 JYU" {
			t.Errorf("nopol = %q, want B 9727 JYU", r.Nopol)
		}
		if r.Nobak != "23226" {
			t.Errorf("nobak = %q, want 23226", r.Nobak)
		}
		if r.Nama != "Jamani" {
			t.Errorf("nama = %q, want Jamani", r.Nama)
		}
		if r.Hp != "08561317427" {
			t.Errorf("hp = %q, want 08561317427", r.Hp)
		}
		if r.Muatan != "Isi" {
			t.Errorf("muatan = %q, want Isi", r.Muatan)
		}
		if r.Kendala != "baud roda sebelah kiri patah 2" {
			t.Errorf("kendala = %q", r.Kendala)
		}
		if r.Kebutuhan != "baud roda" {
			t.Errorf("kebutuhan = %q", r.Kebutuhan)
		}
		if r.Lokasi != "pion" {
			t.Errorf("lokasi = %q", r.Lokasi)
		}
	})
	t.Run("NewFormat1_NoPhoneAndMultilineKendala", func(t *testing.T) {
		msg := `Info storing 
Unit giga Cilegon 
Planer pak Hedy 
Tgl:15 Des 
No pol: B 9558 FYZ 
No bak 2467
No 085545837705
Kendala bocor solar di 
 bagian mesing
Posisi tol Cikunir arah ke Marunda
Isi,/kosong: kosong`

		res := whatsapp.ParseStoringWA(msg, false, &refTime)
		r := res.Report
		if r.Tgl == nil || r.Tgl.Format("2006-01-02") != "2026-12-15" {
			t.Errorf("tgl = %v, want 2026-12-15", r.Tgl)
		}
		if r.Hp != "085545837705" {
			t.Errorf("hp = %q, want 085545837705", r.Hp)
		}
		if r.Nopol != "B 9558 FYZ" {
			t.Errorf("nopol = %q, want B 9558 FYZ", r.Nopol)
		}
		if r.Nobak != "2467" {
			t.Errorf("nobak = %q, want 2467", r.Nobak)
		}
		if r.Kendala != "bocor solar di bagian mesing" {
			t.Errorf("kendala = %q, want 'bocor solar di bagian mesing'", r.Kendala)
		}
		if r.Lokasi != "tol Cikunir arah ke Marunda" {
			t.Errorf("lokasi = %q, want 'tol Cikunir arah ke Marunda'", r.Lokasi)
		}
		if r.Muatan != "Kosong" {
			t.Errorf("muatan = %q, want Kosong", r.Muatan)
		}
		// Hanya nopol/nobak dan hp yang wajib; nama sopir opsional
		if len(res.MissingFields) != 0 {
			t.Errorf("missingFields = %v, want empty", res.MissingFields)
		}
	})

	t.Run("NewFormat2_NoTLP_UnlabelledDayDate_PosisiKondisi", func(t *testing.T) {
		msg := `Impo setoring 
Unit cdd
Senin 15 desember 
Unit canter
Unit Albert
Nama Eka erlangga
No TLP:089509047280
Nopol B 9729 jyu
Odo:57789
Isi/kosong:isi muatan/tanah
Kendala:per pikul patah sebelah kiri&baut roda patah 1 sebelah kiri
Lokasi tanara
Posisi ban udah mengsol/ngga senter`

		res := whatsapp.ParseStoringWA(msg, false, &refTime)
		if len(res.MissingFields) != 0 {
			t.Fatalf("unexpected missing fields: %v", res.MissingFields)
		}
		r := res.Report
		if r.Tgl == nil || r.Tgl.Format("2006-01-02") != "2026-12-15" {
			t.Errorf("tgl = %v, want 2026-12-15", r.Tgl)
		}
		if r.Unit != "CDD / CANTER / ALBERT" {
			t.Errorf("unit = %q, want 'CDD / CANTER / ALBERT'", r.Unit)
		}
		if r.Nama != "Eka Erlangga" {
			t.Errorf("nama = %q, want 'Eka Erlangga'", r.Nama)
		}
		if r.Hp != "089509047280" {
			t.Errorf("hp = %q, want 089509047280", r.Hp)
		}
		if r.Nopol != "B 9729 JYU" {
			t.Errorf("nopol = %q, want 'B 9729 JYU'", r.Nopol)
		}
		if r.Odometer != "57789" {
			t.Errorf("odometer = %q, want 57789", r.Odometer)
		}
		if r.Muatan != "Isi" {
			t.Errorf("muatan = %q, want Isi", r.Muatan)
		}
		if r.Lokasi != "tanara" {
			t.Errorf("lokasi = %q, want tanara", r.Lokasi)
		}
		if r.Kendala != "per pikul patah sebelah kiri&baut roda patah 1 sebelah kiri | Posisi ban udah mengsol/ngga senter" {
			t.Errorf("kendala = %q", r.Kendala)
		}
	})

	t.Run("LiveFormats_MarkdownAndCombinedLabels", func(t *testing.T) {
		msgBold := `*Rabu 16 Des 2026*
*Info setoring*
*No pol*   b9864 jyu
*Supir*       sopian
*Odo*        : 58552
*Lokasi*     : jl rya Bogor.. Deket lampu merah yasmin
*no hp driver* : 089635069448
*kendala*     :per depan kiri patah semuah..
*Isi/kosong*:isi bata merah.. bongkaran mutiara bogor`

		res1 := whatsapp.ParseStoringWA(msgBold, false, &refTime)
		if len(res1.MissingFields) != 0 {
			t.Fatalf("msgBold missing: %v", res1.MissingFields)
		}
		if res1.Report.Nopol != "B 9864 JYU" {
			t.Errorf("msgBold nopol = %q, want 'B 9864 JYU'", res1.Report.Nopol)
		}
		if res1.Report.Lokasi != "jl rya Bogor.. Deket lampu merah yasmin" {
			t.Errorf("msgBold lokasi = %q", res1.Report.Lokasi)
		}
		if res1.Report.Hp != "089635069448" {
			t.Errorf("msgBold hp = %q", res1.Report.Hp)
		}

		msgCombined := `*INFO STORING*

Tanggal: 15 desember 2026
No polisi/Nomor bak: 2229
Type unit: engkel
Nama: budi baharudin
No hp: 085722515824
Odometer: 158625
Kendala: ban meledak  2 sebelah kanan
Kebutuhan: ban
Posisi: haduyang


#lampirkan shareloc`

		res2 := whatsapp.ParseStoringWA(msgCombined, false, &refTime)
		if len(res2.MissingFields) != 0 {
			t.Fatalf("msgCombined missing: %v", res2.MissingFields)
		}
		if res2.Report.Nobak != "2229" || res2.Report.Nopol != "" {
			t.Errorf("msgCombined nopol=%q nobak=%q, want nopol='' nobak='2229'", res2.Report.Nopol, res2.Report.Nobak)
		}
		if res2.Report.Lokasi != "haduyang" {
			t.Errorf("msgCombined lokasi = %q, want haduyang", res2.Report.Lokasi)
		}

		msgStandalonePhone := `INFO STORING
Nopol: B 9001 XYZ
Nama: Budi
081234567890
Kendala: ban kempes
Lokasi: Cikupa`
		res3 := whatsapp.ParseStoringWA(msgStandalonePhone, false, &refTime)
		if len(res3.MissingFields) != 0 {
			t.Fatalf("msgStandalonePhone missing: %v", res3.MissingFields)
		}
		if res3.Report.Hp != "081234567890" {
			t.Errorf("msgStandalonePhone hp = %q, want 081234567890", res3.Report.Hp)
		}

		msgMaps := `INFO STORING
Nopol: B 9001 XYZ
Nama: Budi
No HP: 081234567890
Kendala: ban kempes
Lokasi: Tol Cikupa https://maps.app.goo.gl/abcXYZ123`
		res4 := whatsapp.ParseStoringWA(msgMaps, false, &refTime)
		if res4.Report.Maps != "https://maps.app.goo.gl/abcXYZ123" {
			t.Errorf("msgMaps maps = %q, want https://maps.app.goo.gl/abcXYZ123", res4.Report.Maps)
		}
		if res4.Report.Lokasi != "Tol Cikupa" {
			t.Errorf("msgMaps lokasi = %q, want 'Tol Cikupa'", res4.Report.Lokasi)
		}
		formattedMaps := whatsapp.FormatStoringResult(res4, nil)
		if !strings.Contains(formattedMaps, "Maps: https://maps.app.goo.gl/abcXYZ123") {
			t.Errorf("expected Maps line in formatted result, got:\n%s", formattedMaps)
		}
	})

	t.Run("NopolNobakVariantsAndStoringLabelAndUnknownToKendala", func(t *testing.T) {
		msgSlash := `INFO STORING
Nopol: B 9827 JYT / 2238
Nama: Andi
No HP: 081234567890
Kendala: pecah ban`
		r1 := whatsapp.ParseStoringWA(msgSlash, false, &refTime)
		if r1.Report.Nopol != "B 9827 JYT" || r1.Report.Nobak != "2238" {
			t.Errorf("slash nopol/nobak = (%q, %q), want ('B 9827 JYT', '2238')", r1.Report.Nopol, r1.Report.Nobak)
		}

		msgDot := `INFO STORING
Nopol: B 9878 JYU.
Nama: Andi
No HP: 081234567890
Kendala: pecah ban`
		r2 := whatsapp.ParseStoringWA(msgDot, false, &refTime)
		if r2.Report.Nopol != "B 9878 JYU" || r2.Report.Nobak != "" {
			t.Errorf("dot nopol = (%q, %q), want ('B 9878 JYU', '')", r2.Report.Nopol, r2.Report.Nobak)
		}

		msgBak := `INFO STORING
Nopol: B 9837 JYT BAK 2227
Nama: Andi
No HP: 081234567890
Kendala: pecah ban`
		r3 := whatsapp.ParseStoringWA(msgBak, false, &refTime)
		if r3.Report.Nopol != "B 9837 JYT" || r3.Report.Nobak != "2227" {
			t.Errorf("bak nopol/nobak = (%q, %q), want ('B 9837 JYT', '2227')", r3.Report.Nopol, r3.Report.Nobak)
		}

		msgNew := `Info storing Mitsubisi canter 
Tanggal:Senin, 29 desember 2026
Unit :cdd 

Nama supir : muslih hermansyah
No pol.         :B 9703  jyu
ODO.              : 
Storing         :  ban belakang bocor 
Isi/kosong.  :isian sprit 
Lokasi.        :  jln citeureup      : 
No hp:085772060548 yg di perlukan ban satu dan alat2
Catatan tambahan tidak dikenal`

		r4 := whatsapp.ParseStoringWA(msgNew, false, &refTime)
		if len(r4.MissingFields) != 0 {
			t.Fatalf("unexpected missing fields: %v", r4.MissingFields)
		}
		rep := r4.Report
		if rep.Tgl == nil || rep.Tgl.Format("2006-01-02") != "2026-12-29" {
			t.Errorf("tgl = %v, want 2026-12-29", rep.Tgl)
		}
		if rep.Unit != "MITSUBISI CANTER / CDD" {
			t.Errorf("unit = %q, want 'MITSUBISI CANTER / CDD'", rep.Unit)
		}
		if rep.Nama != "Muslih Hermansyah" {
			t.Errorf("nama = %q, want 'Muslih Hermansyah'", rep.Nama)
		}
		if rep.Nopol != "B 9703 JYU" {
			t.Errorf("nopol = %q, want 'B 9703 JYU'", rep.Nopol)
		}
		if rep.Odometer != "" {
			t.Errorf("odometer = %q, want empty", rep.Odometer)
		}
		if rep.Muatan != "Isi" {
			t.Errorf("muatan = %q, want Isi", rep.Muatan)
		}
		if rep.Lokasi != "jln citeureup" {
			t.Errorf("lokasi = %q, want 'jln citeureup'", rep.Lokasi)
		}
		if rep.Hp != "085772060548" {
			t.Errorf("hp = %q, want '085772060548'", rep.Hp)
		}
		if rep.Kebutuhan != "ban satu dan alat2" {
			t.Errorf("kebutuhan = %q, want 'ban satu dan alat2'", rep.Kebutuhan)
		}
		if rep.Kendala != "ban belakang bocor | Catatan tambahan tidak dikenal" {
			t.Errorf("kendala = %q, want 'ban belakang bocor | Catatan tambahan tidak dikenal'", rep.Kendala)
		}
	})

	t.Run("InpoStoringAndJlnAndPerluDibawa", func(t *testing.T) {
		msg := `inpo storing 
Unit cdd
Rabu 31 Desember 2026
Unit canter
Unit Albert
Nama : Ahmad Mulyadih 
No tlpn: 085659428477
Nopol: B 9097 JYV
Odo meter: 84689
Isi/kosong: isian
Kendala:  ban belakang sebelah kiri bagianndalam meledak...
Yang perlu di bawa peralatan bongkar ban SMA ban
Posisi : jln.pontang dekat kawasan industri`
		refTime := time.Date(2026, 12, 31, 10, 30, 0, 0, time.Local)
		res := whatsapp.ParseStoringWA(msg, false, &refTime)
		if len(res.MissingFields) != 0 {
			t.Fatalf("expected no missing fields, got: %v", res.MissingFields)
		}
		if res.Report.Nopol != "B 9097 JYV" {
			t.Errorf("nopol = %q, want 'B 9097 JYV'", res.Report.Nopol)
		}
		if res.Report.Hp != "085659428477" {
			t.Errorf("hp = %q, want '085659428477'", res.Report.Hp)
		}
		if res.Report.Nama != "Ahmad Mulyadih" {
			t.Errorf("nama = %q, want 'Ahmad Mulyadih'", res.Report.Nama)
		}
		if res.Report.Odometer != "84689" {
			t.Errorf("odometer = %q, want '84689'", res.Report.Odometer)
		}
		if res.Report.Muatan != "Isi" {
			t.Errorf("muatan = %q, want 'Isi'", res.Report.Muatan)
		}
		if res.Report.Tgl == nil || res.Report.Tgl.Format("2006-01-02") != "2026-12-31" {
			t.Errorf("tgl = %v, want 2026-12-31", res.Report.Tgl)
		}
		if !strings.Contains(strings.ToLower(res.Report.Lokasi), "pontang") {
			t.Errorf("lokasi = %q, want contains 'pontang'", res.Report.Lokasi)
		}
		if !strings.Contains(strings.ToLower(res.Report.Kebutuhan), "peralatan bongkar ban") {
			t.Errorf("kebutuhan = %q, want contains 'peralatan bongkar ban'", res.Report.Kebutuhan)
		}
	})

	t.Run("BotReplyTemplateFormat", func(t *testing.T) {
		msg := `✅ Data storing diterima
==============================
📅 Tgl: 02/01/2027
🚛 Unit: GIGA CILEGON | Nopol: B 9569 FYZ
🔢 No Bak: 2482
⏱️ Odometer: 59106
👤 Sopir: Robby Iswara (089530025750)
📋 Planner: P @hedy Roseno Pengurus Asm
📦 Muatan: Kosong
🔧 Kendala: /: mobil mati
📍 Lokasi: pol kds
📷 Foto: Tidak
📨 Sender: 089530025750`
		refTime := time.Date(2027, 1, 2, 10, 15, 0, 0, time.Local)
		res := whatsapp.ParseStoringWA(msg, false, &refTime)
		if len(res.MissingFields) != 0 {
			t.Fatalf("expected no missing fields, got: %v", res.MissingFields)
		}
		if res.Report.Tgl == nil || res.Report.Tgl.Format("2006-01-02") != "2027-01-02" {
			t.Errorf("tgl = %v, want 2027-01-02", res.Report.Tgl)
		}
		if res.Report.Unit != "GIGA CILEGON" {
			t.Errorf("unit = %q, want 'GIGA CILEGON'", res.Report.Unit)
		}
		if res.Report.Nopol != "B 9569 FYZ" {
			t.Errorf("nopol = %q, want 'B 9569 FYZ'", res.Report.Nopol)
		}
		if res.Report.Nobak != "2482" {
			t.Errorf("nobak = %q, want '2482'", res.Report.Nobak)
		}
		if res.Report.Odometer != "59106" {
			t.Errorf("odometer = %q, want '59106'", res.Report.Odometer)
		}
		if res.Report.Nama != "Robby Iswara" {
			t.Errorf("nama = %q, want 'Robby Iswara'", res.Report.Nama)
		}
		if res.Report.Hp != "089530025750" {
			t.Errorf("hp = %q, want '089530025750'", res.Report.Hp)
		}
		if res.Report.Muatan != "Kosong" {
			t.Errorf("muatan = %q, want 'Kosong'", res.Report.Muatan)
		}
		if res.Report.Kendala != "mobil mati" {
			t.Errorf("kendala = %q, want 'mobil mati'", res.Report.Kendala)
		}
		if res.Report.Lokasi != "pol kds" {
			t.Errorf("lokasi = %q, want 'pol kds'", res.Report.Lokasi)
		}
		if res.Report.Foto != "Tidak" {
			t.Errorf("foto = %q, want 'Tidak'", res.Report.Foto)
		}
	})

	t.Run("InpoStoringJenisUnitNamaPlannerPerluDibawa", func(t *testing.T) {
		msg := `INPO STORING*
Tanggal : 2 Januari 2027
No polisi : B9875 jyu
Jenis unit :canter
Nama planner : Hedi
Nama sopir : PAHRU
No HP :085624426486
Kendala : master kopling bawah
Odometer : 69331
Isi/kosong : isi
Perlu di bawa : master kopling bawah 
Lokasi : MBI`
		refTime := time.Date(2027, 1, 2, 10, 18, 0, 0, time.Local)
		res := whatsapp.ParseStoringWA(msg, false, &refTime)
		if len(res.MissingFields) != 0 {
			t.Fatalf("expected no missing fields, got: %v", res.MissingFields)
		}
		if res.Report.Tgl == nil || res.Report.Tgl.Format("2006-01-02") != "2027-01-02" {
			t.Errorf("tgl = %v, want 2027-01-02", res.Report.Tgl)
		}
		if res.Report.Nopol != "B 9875 JYU" {
			t.Errorf("nopol = %q, want 'B 9875 JYU'", res.Report.Nopol)
		}
		if res.Report.Unit != "CANTER" {
			t.Errorf("unit = %q, want 'CANTER'", res.Report.Unit)
		}
		if res.Report.Planner != "Hedi" {
			t.Errorf("planner = %q, want 'Hedi'", res.Report.Planner)
		}
		if res.Report.Nama != "Pahru" {
			t.Errorf("nama = %q, want 'Pahru'", res.Report.Nama)
		}
		if res.Report.Hp != "085624426486" {
			t.Errorf("hp = %q, want '085624426486'", res.Report.Hp)
		}
		if res.Report.Kendala != "master kopling bawah" {
			t.Errorf("kendala = %q, want 'master kopling bawah'", res.Report.Kendala)
		}
		if res.Report.Odometer != "69331" {
			t.Errorf("odometer = %q, want '69331'", res.Report.Odometer)
		}
		if res.Report.Muatan != "Isi" {
			t.Errorf("muatan = %q, want 'Isi'", res.Report.Muatan)
		}
		if res.Report.Kebutuhan != "master kopling bawah" {
			t.Errorf("kebutuhan = %q, want 'master kopling bawah'", res.Report.Kebutuhan)
		}
		if res.Report.Lokasi != "MBI" {
			t.Errorf("lokasi = %q, want 'MBI'", res.Report.Lokasi)
		}
	})
}

func TestFormatStoringResultCaptions(t *testing.T) {
	refTime := time.Date(2026, 12, 16, 8, 30, 0, 0, time.Local)

	// Valid minimal report: hanya nopol dan no hp -> "Data storing diterima"
	okRes := whatsapp.ParseStoringWA(`INFO STORING
nopol: B 9725 jyu
no hp: 089681813138`, false, &refTime)
	okRes.Report.WaSender = "081234567890"
	if len(okRes.MissingFields) != 0 {
		t.Fatalf("expected no missing fields with nopol+hp only, got: %v", okRes.MissingFields)
	}
	okMsg := whatsapp.FormatStoringResult(okRes, nil)
	if !strings.Contains(okMsg, "Data storing diterima") {
		t.Errorf("expected 'Data storing diterima', got:\n%s", okMsg)
	}
	if !strings.Contains(okMsg, "Sender: 081234567890") {
		t.Errorf("expected 'Sender: 081234567890', got:\n%s", okMsg)
	}

	// Valid minimal report: hanya nobak dan no hp -> "Data storing diterima"
	okBakRes := whatsapp.ParseStoringWA(`INFO STORING
nobak: 2238
no hp: 089681813138`, false, &refTime)
	if len(okBakRes.MissingFields) != 0 {
		t.Fatalf("expected no missing fields with nobak+hp only, got: %v", okBakRes.MissingFields)
	}

	// Incomplete report with nopol -> "Data storing terindikasi tidak lengkap [B 1234 ABC]"
	badRes := whatsapp.ParseStoringWA(`INFO STORING
nopol: B 1234 ABC
unit: canter
kendala: ban bocor`, false, &refTime)
	if len(badRes.MissingFields) == 0 {
		t.Fatalf("expected missing fields for incomplete report")
	}
	badMsg := whatsapp.FormatStoringResult(badRes, nil)
	if !strings.Contains(badMsg, "Data storing terindikasi tidak lengkap [B 1234 ABC]") {
		t.Errorf("expected 'Data storing terindikasi tidak lengkap [B 1234 ABC]', got:\n%s", badMsg)
	}
}

func TestStoringDBIntegration(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	refTime := time.Date(2026, 12, 16, 8, 30, 0, 0, time.Local)
	res := whatsapp.ParseStoringWA(`INFO STORING
tanggal :11-12-2026
Nopo: B 9568 fyz
Unit : Isuzu giga
Planner : pak hedy
Nama : agus sulaeman
No hp : 082114398554
Odo meter : 44166
Isi/kosong : isi
Kendala : pecah ban belakang
keperluan : ban 1 pcs ukuran 1100
Lokasi= cilegon`, false, &refTime)

	if len(res.MissingFields) != 0 {
		t.Fatalf("unexpected missing fields: %v", res.MissingFields)
	}
	res.Report.WaSender = whatsapp.NormalizeWaSender("6281808568111")
	if res.Report.WaSender != "081808568111" {
		t.Fatalf("NormalizeWaSender = %q, want 081808568111", res.Report.WaSender)
	}

	res.Report.Nobak = "2299"
	if err := whatsapp.SaveStoringReport(db, &res.Report); err != nil {
		t.Fatalf("SaveStoringReport failed: %v", err)
	}
	if res.Report.ID == 0 {
		t.Fatalf("expected auto-increment ID > 0")
	}

	t.Cleanup(func() {
		db.Exec("DELETE FROM storing_autowa WHERE id = ?", res.Report.ID)
	})

	foundID, foundLabel, hasMapsBefore, found := whatsapp.FindRecentStoringBySender(db, "081808568111", 30*time.Minute)
	if !found || foundID != res.Report.ID || foundLabel != "B 9568 FYZ" || hasMapsBefore {
		t.Fatalf("FindRecentStoringBySender before maps = (%d, %q, %v, %v)", foundID, foundLabel, hasMapsBefore, found)
	}

	mapsURL := "https://maps.google.com/?q=-6.1753924,106.8271528"
	updated, err := whatsapp.UpdateStoringMaps(db, res.Report.ID, mapsURL)
	if err != nil {
		t.Fatalf("UpdateStoringMaps failed: %v", err)
	}
	if !updated {
		t.Fatalf("expected UpdateStoringMaps to update empty maps column")
	}

	_, _, hasMapsAfter, foundAfter := whatsapp.FindRecentStoringBySender(db, "081808568111", 30*time.Minute)
	if !foundAfter || !hasMapsAfter {
		t.Fatalf("FindRecentStoringBySender after maps = (%v, %v), want (true, true)", hasMapsAfter, foundAfter)
	}

	dupID, dupKind, dupVal, dupCreated, isDup := whatsapp.FindDuplicateStoring(db, "b9568fyz", "", 1*time.Hour)
	if !isDup || dupID != res.Report.ID || dupKind != "Nopol" || dupVal != "B 9568 FYZ" {
		t.Fatalf("FindDuplicateStoring by nopol = (%d, %q, %q, %v, %v), want id=%d, Nopol", dupID, dupKind, dupVal, dupCreated, isDup, res.Report.ID)
	}
	dupMsg := whatsapp.FormatStoringDuplicate(dupKind, dupVal, dupCreated)
	if !strings.Contains(dupMsg, "B 9568 FYZ") || !strings.Contains(dupMsg, dupCreated.In(time.Local).Format("15:04")) {
		t.Errorf("unexpected duplicate nopol message:\n%s", dupMsg)
	}

	// Cek duplikat berdasarkan No Bak (meski nopol kosong/berbeda)
	dupBakID, dupBakKind, dupBakVal, dupBakCreated, isBakDup := whatsapp.FindDuplicateStoring(db, "", "2299", 1*time.Hour)
	if !isBakDup || dupBakID != res.Report.ID || dupBakKind != "No Bak" || dupBakVal != "2299" {
		t.Fatalf("FindDuplicateStoring by nobak = (%d, %q, %q, %v, %v), want id=%d, No Bak 2299", dupBakID, dupBakKind, dupBakVal, dupBakCreated, isBakDup, res.Report.ID)
	}
	dupBakMsg := whatsapp.FormatStoringDuplicate(dupBakKind, dupBakVal, dupBakCreated)
	if !strings.Contains(dupBakMsg, "No Bak: 2299") || !strings.Contains(dupBakMsg, dupBakCreated.In(time.Local).Format("15:04")) {
		t.Errorf("unexpected duplicate nobak message:\n%s", dupBakMsg)
	}

	if _, _, _, _, isOtherDup := whatsapp.FindDuplicateStoring(db, "B 9999 ZZZ", "9999", 1*time.Hour); isOtherDup {
		t.Errorf("expected no duplicate for unrelated nopol and nobak")
	}
	// Update kedua saat maps sudah terisi harus diabaikan (tidak menimpa posisi awal)
	updatedAgain, err := whatsapp.UpdateStoringMaps(db, res.Report.ID, "https://maps.google.com/?q=-6.2000000,106.9000000")
	if err != nil {
		t.Fatalf("second UpdateStoringMaps failed: %v", err)
	}
	if updatedAgain {
		t.Fatalf("expected second UpdateStoringMaps to be ignored when maps is already filled")
	}
	var savedMaps string
	db.Raw("SELECT COALESCE(maps, '') FROM storing_autowa WHERE id = ?", res.Report.ID).Scan(&savedMaps)
	if savedMaps != mapsURL {
		t.Errorf("saved maps = %q, want %q", savedMaps, mapsURL)
	}

	// Test wa_config lookup for storing group
	var prevGroup string
	hadPrev := db.Raw("SELECT conf_value FROM wa_config WHERE conf_key = 'wa_storing_group_id' LIMIT 1").Scan(&prevGroup).RowsAffected > 0

	testGroupID := "120363999999999999@g.us"
	db.Exec("INSERT INTO wa_config (conf_key, conf_value) VALUES ('wa_storing_group_id', ?) ON DUPLICATE KEY UPDATE conf_value = VALUES(conf_value)", testGroupID)
	t.Cleanup(func() {
		if hadPrev {
			db.Exec("INSERT INTO wa_config (conf_key, conf_value) VALUES ('wa_storing_group_id', ?) ON DUPLICATE KEY UPDATE conf_value = VALUES(conf_value)", prevGroup)
		} else {
			db.Exec("DELETE FROM wa_config WHERE conf_key = 'wa_storing_group_id'")
		}
	})

	got := whatsapp.GetTargetStoringGroup(db)
	if got != testGroupID {
		t.Errorf("GetTargetStoringGroup = %q, want %q", got, testGroupID)
	}

	// Test storing_config blocked flag (id = 1)
	var prevBlocked int
	hadConfig := db.Raw("SELECT COALESCE(blocked, 0) FROM storing_config WHERE id = 1 LIMIT 1").Scan(&prevBlocked).RowsAffected > 0
	if hadConfig {
		t.Cleanup(func() {
			db.Exec("UPDATE storing_config SET blocked = ? WHERE id = 1", prevBlocked)
		})
		db.Exec("UPDATE storing_config SET blocked = 0 WHERE id = 1")
		if whatsapp.IsStoringResponseBlocked(db) {
			t.Errorf("expected IsStoringResponseBlocked = false when blocked = 0")
		}
		db.Exec("UPDATE storing_config SET blocked = 1 WHERE id = 1")
		if !whatsapp.IsStoringResponseBlocked(db) {
			t.Errorf("expected IsStoringResponseBlocked = true when blocked = 1")
		}
	}
}
