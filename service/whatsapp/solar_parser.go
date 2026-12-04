package whatsapp

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"asm/models"

	"go.mau.fi/whatsmeow/types"
	"gorm.io/gorm"
)

// ==================== DATA STRUCTURES ====================

// SolarUnit represents a row from dt_solar_unit used for matching
type SolarUnit struct {
	ID        int      `gorm:"column:id"`
	Unit      string   `gorm:"column:unit"`
	Alias     string   `gorm:"column:alias"`
	Aliases   []string `gorm:"-"` // alias tambahan dari tabel dt_solar_unit_alias (unit_id = dt_solar_unit.id)
	Area      string   `gorm:"column:area"`
	Konsumsi  float64  `gorm:"column:konsumsi"`
	Level1    float64  `gorm:"column:level1"`
	Konsumsi2 float64  `gorm:"column:konsumsi2"`
	Tangki    string   `gorm:"column:tangki"`
	Hm        float64    `gorm:"column:hm"`
	Sisasolar float64    `gorm:"column:sisasolar"`
	Updated   *time.Time `gorm:"column:updated"`
}

// ParsedSolarReport represents a single parsed solar report from WA text
type ParsedSolarReport struct {
	JenisDt   string    // "trigger" or "isi"
	Tanggal   time.Time // parsed date
	Unit      string    // matched unit name from dt_solar_unit
	RawUnit   string    // original unit text from WA
	Hm        float64   // hour meter
	IAwal     string    // raw input awal (e.g. "33 cm")
	IIsi      string    // raw input isi (e.g. "10 jerigen")
	IAkhir    string    // raw input akhir (e.g. "59 cm")
	Awal      float64   // converted to liter
	Isi       float64   // converted to liter
	Akhir     float64   // converted to liter
	Konsumsi  float64   // liter per cm from dt_solar_unit
	InWa      *time.Time // WA message timestamp (nullable)
	ParseNote string    // any warnings during parse
	Notes     []string  // catatan validasi data terhadap dt_solar_unit
}

// ParseResult holds the overall result of parsing WA text
type ParseResult struct {
	Reports []ParsedSolarReport
	Errors  []string
}

// AllNotes collects all validation notes from all parsed reports
func (pr ParseResult) AllNotes() []string {
	var notes []string
	for _, r := range pr.Reports {
		notes = append(notes, r.Notes...)
	}
	return notes
}

// ==================== MAIN PARSER ====================

// ParseSolarWA is the main entry point: takes raw WA text and returns parsed reports
func ParseSolarWA(db *gorm.DB, rawText string, waTimestamp *time.Time) ParseResult {
	result := ParseResult{}

	// 1. Load unit master from DB
	units := loadSolarUnits(db)
	if len(units) == 0 {
		result.Errors = append(result.Errors, "Gagal memuat data dt_solar_unit")
		return result
	}

	// 2. Split text into individual report blocks
	blocks := splitReportBlocks(rawText)
	if len(blocks) == 0 {
		result.Errors = append(result.Errors, "Tidak ditemukan blok laporan solar dalam teks")
		return result
	}

	// 3. Parse each block
	for i, block := range blocks {
		report, err := parseOneBlock(db, block, units)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("Blok #%d: %v", i+1, err))
			continue
		}
		report.InWa = waTimestamp
		result.Reports = append(result.Reports, report)
	}

	return result
}

// ==================== UNIT LOADING ====================

func loadSolarUnits(db *gorm.DB) []SolarUnit {
	return loadSolarUnitsByFilter(db, true)
}

func loadAllSolarUnits(db *gorm.DB) []SolarUnit {
	return loadSolarUnitsByFilter(db, false)
}

func loadSolarUnitsByFilter(db *gorm.DB, onlyNonTank bool) []SolarUnit {
	var units []SolarUnit
	query := db.Table("dt_solar_unit").
		Select("id, unit, COALESCE(alias, '') as alias, COALESCE(area, '') as area, konsumsi, COALESCE(level1, 0) as level1, COALESCE(konsumsi2, 0) as konsumsi2, tangki, COALESCE(hm, 0) as hm, COALESCE(sisasolar, 0) as sisasolar, updated")
	if onlyNonTank {
		query = query.Where("tangki = 'No'")
	} else {
		query = query.Order("aktif DESC, tangki ASC, id ASC")
	}
	query.Find(&units)

	if len(units) == 0 {
		return units
	}

	idxByID := make(map[int]int, len(units))
	for i, u := range units {
		idxByID[u.ID] = i
	}

	var aliasRows []struct {
		UnitID int    `gorm:"column:unit_id"`
		Alias  string `gorm:"column:alias"`
	}
	if err := db.Table("dt_solar_unit_alias").
		Select("unit_id, COALESCE(alias, '') as alias").
		Where("alias IS NOT NULL AND alias != ''").
		Find(&aliasRows).Error; err == nil {
		for _, row := range aliasRows {
			trimmed := strings.TrimSpace(row.Alias)
			if trimmed == "" || trimmed == "0" {
				continue
			}
			if idx, ok := idxByID[row.UnitID]; ok {
				units[idx].Aliases = append(units[idx].Aliases, trimmed)
			}
		}
	}

	return units
}

// getLatestAutowaSolar mengambil sisa solar (liter) dan timestamp in_wa paling terakhir dari dt_solar_autowa untuk unit terkait.
// Urutan: tanggal paling akhir (tgl DESC), jam paling besar (jam DESC), dan id DESC.
// Memeriksa kolom "akhir"; jika 0, fallback ke kolom "awal".
func getLatestAutowaSolar(db *gorm.DB, unitName string) (float64, *time.Time, bool) {
	if db == nil || unitName == "" {
		return 0, nil, false
	}
	var row struct {
		Awal  float64    `gorm:"column:awal"`
		Akhir float64    `gorm:"column:akhir"`
		InWa  *time.Time `gorm:"column:in_wa"`
	}
	res := db.Table("dt_solar_autowa").
		Select("COALESCE(awal, 0) as awal, COALESCE(akhir, 0) as akhir, COALESCE(in_wa, TIMESTAMP(tgl, MAKETIME(jam, 0, 0))) as in_wa").
		Where("unit = ?", unitName).
		Order("tgl DESC, jam DESC, id DESC").
		Limit(1).
		Scan(&row)
	if res.Error != nil || res.RowsAffected == 0 {
		return 0, nil, false
	}
	if row.Akhir > 0 {
		return row.Akhir, row.InWa, true
	}
	if row.Awal > 0 {
		return row.Awal, row.InWa, true
	}
	return 0, row.InWa, false
}

// ==================== BLOCK SPLITTING ====================

// cleanInvisibleChars removes zero-width spaces, BOM, directional marks, etc.
func cleanInvisibleChars(s string) string {
	replacer := strings.NewReplacer(
		"\u200b", "",
		"\u200c", "",
		"\u200d", "",
		"\u200e", "",
		"\u200f", "",
		"\ufeff", "",
		"\u00a0", " ",
	)
	return replacer.Replace(s)
}

// stripLeadingSymbols removes leading bullets, dots, asterisks, dashes, and whitespace from a line
func stripLeadingSymbols(line string) string {
	cleaned := cleanInvisibleChars(line)
	return strings.TrimLeft(cleaned, " \t.*-_•>")
}

// hasReportFields checks if lines contain basic solar report indicators (for headerless blocks)
func hasReportFields(lines []string) bool {
	joined := strings.ToLower(strings.Join(lines, "\n"))
	hasUnitOrCompact := strings.Contains(joined, "unit") ||
		regexp.MustCompile(`\d{2}/\d{3}/\d+/cm`).MatchString(joined)
	hasDateOrHm := strings.Contains(joined, "tgl") || strings.Contains(joined, "tanggal") || strings.Contains(joined, "hm")
	return hasUnitOrCompact && hasDateOrHm
}

// splitReportBlocks splits a large WA text into individual report blocks
func splitReportBlocks(text string) []string {
	// Normalize line endings and invisible WA copy-paste characters
	text = cleanInvisibleChars(text)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	lines := strings.Split(text, "\n")

	var blocks []string
	var currentBlock []string
	seenHeader := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Skip separator lines
		if trimmed == "" || regexp.MustCompile(`^-{3,}$`).MatchString(trimmed) {
			continue
		}

		// Check if this line starts a new block
		if isBlockStart(trimmed) {
			if len(currentBlock) > 0 {
				// Abaikan teks pembuka sebelum "Laporan solar" pertama jika bukan isi laporan (misal salam/judul)
				if seenHeader || hasReportFields(currentBlock) {
					blocks = append(blocks, strings.Join(currentBlock, "\n"))
				}
			}
			seenHeader = true
			currentBlock = []string{trimmed}
		} else {
			currentBlock = append(currentBlock, trimmed)
		}
	}

	// Don't forget the last block
	if len(currentBlock) > 0 {
		blocks = append(blocks, strings.Join(currentBlock, "\n"))
	}

	return blocks
}

// isBlockStart detects whether a line starts a new solar report block
func isBlockStart(line string) bool {
	lower := strings.ToLower(line)
	return strings.Contains(lower, "laporan solar")
}

// ==================== SINGLE BLOCK PARSING ====================

func parseOneBlock(db *gorm.DB, block string, units []SolarUnit) (ParsedSolarReport, error) {
	report := ParsedSolarReport{}

	// Try compact format first (e.g. "01/330/43/cm\nHM:14942, 0")
	if compactReport, ok := parseCompactBlock(block, units); ok {
		// For compact blocks without an explicit date, use today's date
		if compactReport.Tanggal.IsZero() {
			compactReport.Tanggal = time.Now()
		}
		return compactReport, nil
	}

	lines := strings.Split(block, "\n")

	// Extract all fields
	rawUnit := extractUnit(lines)
	rawDate := extractDate(lines)
	rawHm := extractHM(lines)
	rawColokan, colokanContext := extractColokan(lines)
	rawIsi := extractIsi(lines)
	rawSesudah := extractSesudah(lines)

	// --- Parse Date ---
	tgl, err := parseDate(rawDate)
	if err != nil {
		return report, fmt.Errorf("gagal parse tanggal '%s': %v", rawDate, err)
	}
	report.Tanggal = tgl

	// --- Match Unit ---
	if rawUnit == "" {
		return report, fmt.Errorf("unit tidak ditemukan dalam blok")
	}
	matched, matchedUnit := matchUnit(rawUnit, units)
	if !matched {
		return report, fmt.Errorf("unit '%s' tidak cocok dengan master data", rawUnit)
	}
	report.Unit = matchedUnit.Unit
	report.RawUnit = rawUnit
	report.Konsumsi = matchedUnit.Konsumsi

	// --- Parse HM ---
	report.Hm = parseNumber(rawHm)

	// --- Validasi Data Terhadap dt_solar_unit & dt_solar_autowa ---
	// Pembanding HM tetap menggunakan dt_solar_unit.hm.
	// Pembanding sisa solar terakhir: cek dt_solar_unit.updated vs dt_solar_autowa.in_wa.
	// Jika dt_solar_unit.updated > dt_solar_autowa.in_wa, gunakan dt_solar_unit.sisasolar.
	// Sebaliknya, gunakan dt_solar_autowa.akhir (atau fallback dt_solar_autowa.awal jika akhir == 0).
	prevSolarLiter := matchedUnit.Sisasolar
	if latestLiter, latestInWa, ok := getLatestAutowaSolar(db, matchedUnit.Unit); ok && latestLiter > 0 {
		if matchedUnit.Updated == nil || latestInWa == nil || !matchedUnit.Updated.After(*latestInWa) {
			prevSolarLiter = latestLiter
		}
	}

	prevCm := math.Round(models.SolarLiterToCm(prevSolarLiter, matchedUnit.Konsumsi, matchedUnit.Level1, matchedUnit.Konsumsi2)*10) / 10

	// 1. Kalo HM yang didapat dari WA, lebih kecil dari data dt_solar_unit.hm
	if report.Hm > 0 && matchedUnit.Hm > 0 && report.Hm < matchedUnit.Hm {
		report.Notes = append(report.Notes, fmt.Sprintf("Unit %s, HM terindikasi salah, mohon cek ulang HM yang dilaporkan.", report.Unit))
	}

	const colokanToleranceCm = 1.0

	// 2. Kalo CM (sebelum isi) yang didapat dari WA, lebih besar dari sisa solar terakhir (toleransi 1 cm)
	if rawColokan > 0 && prevSolarLiter > 0 && prevCm > 0 && rawColokan > (prevCm+colokanToleranceCm) {
		report.Notes = append(report.Notes, fmt.Sprintf("Unit %s, colokan terindikasi bertambah dari sebelumnya, mohon laporkan pengisian solar?", report.Unit))
	}

	// 3. Kalo CM (sebelum isi) yang didapat dari WA, lebih kecil dari sisa solar terakhir. Tapi HM nya sama dengan dt_solar_unit.hm (toleransi 1 cm)
	if rawColokan > 0 && prevSolarLiter > 0 && prevCm > 0 && rawColokan < (prevCm-colokanToleranceCm) && math.Abs(report.Hm-matchedUnit.Hm) <= 0.05 {
		report.Notes = append(report.Notes, fmt.Sprintf("Unit %s, terindikasi susut solar tanpa pemakaian unit. Mohon crosscek kembali HM & Colokan, dan cek kebocoran pada tangki.", report.Unit))
	}

	// --- Determine type (trigger vs isi) and parse values ---
	hasIsi := rawIsi.Liters > 0
	hasSesudah := rawSesudah > 0
	gaIsi := containsGaIsi(block)

	if hasIsi {
		// JENIS: ISI SOLAR (bisa dalam jerigen atau liter/ltr)
		report.JenisDt = "isi"

		// i_awal: colokan sebelum isi (CM)
		if rawColokan > 0 {
			report.IAwal = fmt.Sprintf("%.0f cm", rawColokan)
			report.Awal = models.SolarCmToLiter(rawColokan, matchedUnit.Konsumsi, matchedUnit.Level1, matchedUnit.Konsumsi2)
		}

		// i_isi: jumlah jerigen atau liter
		report.IIsi = rawIsi.Raw
		report.Isi = rawIsi.Liters

		// i_akhir: colokan sesudah isi (CM)
		if hasSesudah {
			report.IAkhir = fmt.Sprintf("%.0f cm", rawSesudah)
			report.Akhir = models.SolarCmToLiter(rawSesudah, matchedUnit.Konsumsi, matchedUnit.Level1, matchedUnit.Konsumsi2)
		} else if report.Awal > 0 {
			// Jika ada pengisian ("isi") tanpa laporan colokan akhir, bantu kalkulasi kolom akhir = awal + isi
			report.Akhir = math.Round((report.Awal+report.Isi)*100) / 100
		} else if prevSolarLiter > 0 {
			report.Akhir = math.Round((prevSolarLiter+report.Isi)*100) / 100
		}

	} else if gaIsi || (!hasIsi && rawColokan > 0) {
		// JENIS: TRIGGER (hanya cek colokan / sebelum isi, tidak isi solar)
		report.JenisDt = "trigger"

		report.IAwal = fmt.Sprintf("%.0f cm", rawColokan)
		report.Awal = models.SolarCmToLiter(rawColokan, matchedUnit.Konsumsi, matchedUnit.Level1, matchedUnit.Konsumsi2)

		_ = colokanContext // extra info like "pagi", "malam", etc
	} else {
		// Template kosong / colokan ada tapi jerigen/sesudah template placeholder
		if rawColokan > 0 {
			report.JenisDt = "trigger"
			report.IAwal = fmt.Sprintf("%.0f cm", rawColokan)
			report.Awal = models.SolarCmToLiter(rawColokan, matchedUnit.Konsumsi, matchedUnit.Level1, matchedUnit.Konsumsi2)
		} else {
			return report, fmt.Errorf("data tidak lengkap: tidak ada nilai colokan atau pengisian")
		}
	}

	return report, nil
}

// ==================== FIELD EXTRACTORS ====================

// extractUnit finds the unit name from the block lines
func extractUnit(lines []string) string {
	for _, line := range lines {
		clean := stripLeadingSymbols(line)
		lower := strings.ToLower(clean)

		// Pattern: "Unit: xxx", ".unit: xxx", "*Unit: xxx*"
		if strings.HasPrefix(lower, "unit") {
			reLabel := regexp.MustCompile(`(?i)^unit\s*[:=\/\.\s]*`)
			val := reLabel.ReplaceAllString(clean, "")
			val = strings.Trim(val, " *_")
			val = strings.TrimSpace(val)
			if val != "" {
				return val
			}
		}

		// Pattern: "SK 200 (04" or "SK200-10" at the start of a line (without label)
		if matchesFreeformUnit(clean) {
			return strings.Trim(strings.TrimSpace(clean), "*_")
		}
	}
	return ""
}

// matchesFreeformUnit detects lines like "SK 200 (04 bleker" that are unit names without a label
func matchesFreeformUnit(line string) bool {
	lower := strings.ToLower(stripLeadingSymbols(line))

	// Skip lines that are clearly other fields
	if strings.HasPrefix(lower, "laporan") || strings.HasPrefix(lower, "tgl") ||
		strings.HasPrefix(lower, "tanggal") || strings.HasPrefix(lower, "hm") ||
		strings.HasPrefix(lower, "colokan") || strings.HasPrefix(lower, "clkn") ||
		strings.HasPrefix(lower, "isi") || strings.HasPrefix(lower, "sesudah") ||
		strings.HasPrefix(lower, "setelah") || strings.HasPrefix(lower, "sebelum") ||
		strings.HasPrefix(lower, "ebelum") || strings.HasPrefix(lower, "saldo") ||
		strings.HasPrefix(lower, "di isi") || strings.HasPrefix(lower, "cokan") {
		return false
	}

	// Match patterns like "SK 200", "SK200", "330.01", "01/330"
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?i)^SK\s*\d`),
		regexp.MustCompile(`(?i)^CAT\s`),
		regexp.MustCompile(`(?i)^KOB\s`),
		regexp.MustCompile(`(?i)^PC\d`),
		regexp.MustCompile(`(?i)^LDR`),
		regexp.MustCompile(`^\d{2,3}\.\d{2}`),                // "330.01"
		regexp.MustCompile(`^\d{2}/\d{3}`),                    // "01/330"
	}

	for _, p := range patterns {
		if p.MatchString(lower) {
			return true
		}
	}
	return false
}

// extractDate finds the date string from lines
func extractDate(lines []string) string {
	reLabel := regexp.MustCompile(`(?i)^(?:tanggal|tgl)\s*[:=\/\.\-\s]*`)
	for i, line := range lines {
		clean := stripLeadingSymbols(line)
		lower := strings.ToLower(clean)

		// Pattern: "Tgl:24/11/26", "Tgl/1/12/26", ".Tgl: 30/11/26", "Tanggal: 24nov.2026"
		if strings.HasPrefix(lower, "tgl") || strings.HasPrefix(lower, "tanggal") {
			val := reLabel.ReplaceAllString(clean, "")
			val = strings.Trim(strings.TrimSpace(val), "*_")
			if val == "" && i+1 < len(lines) {
				nextClean := strings.Trim(strings.TrimSpace(stripLeadingSymbols(lines[i+1])), "*_")
				if regexp.MustCompile(`^\d{1,2}[./\-\s]`).MatchString(nextClean) {
					return nextClean
				}
			}
			return val
		}
	}
	return ""
}

// extractHM finds the hour meter value from lines
func extractHM(lines []string) string {
	for _, line := range lines {
		clean := stripLeadingSymbols(line)
		lower := strings.ToLower(clean)

		// Pattern: "Hm:20852,7", ".HM:07466.1", "Hm 7427,9"
		if strings.HasPrefix(lower, "hm") {
			re := regexp.MustCompile(`(?i)^hm[,:.\s*=]*`)
			val := re.ReplaceAllString(clean, "")
			val = strings.TrimSpace(val)
			// Remove trailing 'h' or '*' suffix
			val = strings.TrimRight(val, "hH* ")
			return val
		}
	}

	// Fallback: look for a standalone number line (like "7427,9")
	reNum := regexp.MustCompile(`^\d{3,5}[.,]\d$`)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if reNum.MatchString(trimmed) {
			return trimmed
		}
	}

	return ""
}

// extractColokan finds the colokan / sebelum isi (dipstick level) value in CM
func extractColokan(lines []string) (float64, string) {
	for _, line := range lines {
		clean := stripLeadingSymbols(line)
		lower := strings.ToLower(clean)

		// Skip lines about "sesudah", "setelah", "sesudah isi"
		if strings.HasPrefix(lower, "sesudah") || strings.HasPrefix(lower, "setelah") ||
			strings.Contains(lower, "sesudah isi") || strings.Contains(lower, "setelah isi") {
			continue
		}

		// Pattern: "Colokan 33cm", "Sebelum(34.cm)", ".colokan solar:48.cm", ".ebelum: 34cm", "Saldo: 44cm"
		if strings.Contains(lower, "colokan") || strings.Contains(lower, "clkn") ||
			strings.Contains(lower, "cokan") || strings.Contains(lower, "sebelum") ||
			strings.Contains(lower, "ebelum") || strings.Contains(lower, "sblm") ||
			strings.Contains(lower, "saldo") || strings.Contains(lower, "awal") {
			// Skip if line is "isi solar" (unless it explicitly says sebelum)
			if (strings.HasPrefix(lower, "isi solar") || strings.HasPrefix(lower, "isi :") || strings.HasPrefix(lower, "isi:")) && !strings.Contains(lower, "sebelum") {
				continue
			}
			// Extract number from this line
			val, ctx := extractCmFromLine(clean)
			if val > 0 {
				return val, ctx
			}
		}

		// Pattern for compact format like "01/330/43/cm"
		reCompact := regexp.MustCompile(`(?i)\d{2}/\d{3}/(\d+)/cm`)
		if m := reCompact.FindStringSubmatch(line); m != nil {
			v, _ := strconv.ParseFloat(m[1], 64)
			return v, ""
		}
	}

	return 0, ""
}

// extractCmFromLine extracts a CM number and any context (pagi, malam, etc) from a colokan line
func extractCmFromLine(line string) (float64, string) {
	lower := strings.ToLower(line)

	// Normalize dots used as separators: "Colokan..35.cm.star pagi" -> "Colokan  35 cm star pagi"
	normalized := strings.ReplaceAll(lower, "..", " ")

	// Replace dots between words/numbers but keep decimal dots
	// Pattern: letter.number or number.letter -> add space
	reWordDot := regexp.MustCompile(`([a-z])\.(\d)`)
	normalized = reWordDot.ReplaceAllString(normalized, "$1 $2")
	reNumDot := regexp.MustCompile(`(\d)\.([a-z])`)
	normalized = reNumDot.ReplaceAllString(normalized, "$1 $2")
	// Replace remaining isolated dots
	normalized = strings.ReplaceAll(normalized, ".", " ")

	// Extract number followed by optional "cm"
	reNum := regexp.MustCompile(`(\d+)\s*cm`)
	if m := reNum.FindStringSubmatch(normalized); m != nil {
		v, _ := strconv.ParseFloat(m[1], 64)
		// Gather context words
		ctx := gatherContext(normalized)
		return v, ctx
	}

	// Fallback: just find any number in the line
	reFallback := regexp.MustCompile(`(\d+)`)
	matches := reFallback.FindAllString(normalized, -1)
	// Filter: take number that's reasonable for cm (1-150)
	for _, ms := range matches {
		v, _ := strconv.ParseFloat(ms, 64)
		if v >= 1 && v <= 150 {
			return v, gatherContext(normalized)
		}
	}

	return 0, ""
}

// gatherContext extracts context words like "pagi", "malam", "ga isi" from a line
func gatherContext(normalized string) string {
	keywords := []string{"pagi", "malam", "star", "ga isi", "ga isisolar", "brigdon", "loder", "sebelum", "awal"}
	var found []string
	for _, kw := range keywords {
		if strings.Contains(normalized, kw) {
			found = append(found, kw)
		}
	}
	return strings.Join(found, ", ")
}

// IsiInfo menyimpan informasi jumlah pengisian BBM
type IsiInfo struct {
	Liters float64
	Raw    string
}

// extractIsi mengekstrak data pengisian solar, baik dalam jerigen (x20L) maupun langsung liter/ltr
func extractIsi(lines []string) IsiInfo {
	fullText := strings.ToLower(cleanInvisibleChars(strings.Join(lines, "\n")))

	// 1. Cek pola Jerigen / Jrigen: misal "10 jerigen", "10,jrigen", "isi solar: 10 jerigen"
	reJerigen := regexp.MustCompile(`(?i)(?:di\s*isi\s+|isi\s*solar\s*[:=\s(]*)?(\d+(?:[.,]\d+)?)[ \t.,]*(?:jerigen|jrigen|derigen|drigen|jrg)\b`)
	if m := reJerigen.FindStringSubmatch(fullText); m != nil {
		v := parseNumber(m[1])
		if v > 0 {
			return IsiInfo{
				Liters: v * 20, // 1 jerigen = 20 Liter
				Raw:    fmt.Sprintf("%.0f jerigen", v),
			}
		}
	}

	// 2. Cek pola Liter / Ltr: misal "360 ltr", "Isi Solar (299,ltr)", "360.ltr", "isi solar : 360 liter"
	reLiter := regexp.MustCompile(`(?i)(?:di\s*isi\s+|isi\s*solar\s*[:=\s(]*)?(\d+(?:[.,]\d+)?)[ \t.,]*(?:liter|ltr|lt\b|l\b)`)
	if m := reLiter.FindStringSubmatch(fullText); m != nil {
		v := parseNumber(m[1])
		if v > 0 {
			return IsiInfo{
				Liters: v,
				Raw:    fmt.Sprintf("%.0f ltr", v),
			}
		}
	}

	// 3. Pengecekan baris per baris untuk awalan "isi solar" atau "isi" (termasuk ".isi solar: ...")
	for _, line := range lines {
		lower := strings.ToLower(strings.TrimSpace(stripLeadingSymbols(line)))
		if strings.HasPrefix(lower, "isi solar") || strings.HasPrefix(lower, "isi :") ||
			strings.HasPrefix(lower, "isi:") || strings.HasPrefix(lower, "isi(") || strings.HasPrefix(lower, "isi (") {
			// Abaikan template kosong yang TIDAK mengandung angka, misal "(jerigen)", "(jrigen)", "(liter)", "-", "...."
			if !regexp.MustCompile(`\d`).MatchString(lower) {
				continue
			}

			// Jika ada kata jerigen / jrigen
			if strings.Contains(lower, "jerigen") || strings.Contains(lower, "jrigen") ||
				strings.Contains(lower, "derigen") || strings.Contains(lower, "drigen") || strings.Contains(lower, "jrg") {
				reNum := regexp.MustCompile(`(\d+(?:[.,]\d+)?)`)
				if m := reNum.FindStringSubmatch(lower); m != nil {
					v := parseNumber(m[1])
					if v > 0 {
						return IsiInfo{
							Liters: v * 20,
							Raw:    fmt.Sprintf("%.0f jerigen", v),
						}
					}
				}
			}

			// Jika ada angka di baris isi solar (default liter)
			reNum := regexp.MustCompile(`(\d+(?:[.,]\d+)?)`)
			if m := reNum.FindStringSubmatch(lower); m != nil {
				v := parseNumber(m[1])
				if v > 0 {
					return IsiInfo{
						Liters: v,
						Raw:    fmt.Sprintf("%.0f ltr", v),
					}
				}
			}
		}
	}

	return IsiInfo{Liters: 0, Raw: ""}
}

// extractSesudah finds the "sesudah" (after filling) CM value
func extractSesudah(lines []string) float64 {
	fullText := strings.ToLower(cleanInvisibleChars(strings.Join(lines, "\n")))

	// 1. Look for pattern after jerigen/ltr on the same line: e.g. "10 jerigen clkn 59" or "360 ltr sesudah 59"
	reAfterFill := regexp.MustCompile(`(?i)(?:jerigen|jrigen|liter|ltr)[^\d\n]*?(?:clkn|colokan|sesudah|setelah)?[^\d\n]*?(\d+)(?:[.,\s]*cm)?`)
	if m := reAfterFill.FindStringSubmatch(fullText); m != nil {
		v, _ := strconv.ParseFloat(m[1], 64)
		if v > 0 {
			return v
		}
	}

	// 2. Look for explicit "Sesudah" / "Setelah" / "Colokan akhir" lines (including ".sesudah: ..." and "Sesudah (73.cm)")
	reDigit := regexp.MustCompile(`\d`)
	reNum := regexp.MustCompile(`(\d+(?:[.,]\d+)?)`)
	for _, line := range lines {
		clean := stripLeadingSymbols(line)
		lower := strings.ToLower(clean)
		isExplicitAfter := strings.Contains(lower, "sesudah") || strings.Contains(lower, "setelah") ||
			((strings.Contains(lower, "colokan") || strings.Contains(lower, "clkn") || strings.Contains(lower, "cokan") || strings.Contains(lower, "saldo")) && strings.Contains(lower, "akhir"))
		if isExplicitAfter {
			if !reDigit.MatchString(lower) {
				continue
			}
			if m := reNum.FindStringSubmatch(clean); m != nil {
				v := parseNumber(m[1])
				if v > 0 {
					return v
				}
			}
		}
	}

	// 3. Fallback: baris "Colokan 48 cm" (tanpa kata sesudah/akhir) yang muncul SETELAH baris pengisian solar ("di isi ... / isi solar ... / jerigen / liter")
	isiLineIdx := -1
	for i, line := range lines {
		clean := stripLeadingSymbols(line)
		lower := strings.ToLower(clean)
		if !reDigit.MatchString(lower) {
			continue
		}
		isFillLine := strings.HasPrefix(lower, "di isi") || strings.HasPrefix(lower, "diisi") ||
			strings.HasPrefix(lower, "isi solar") || strings.HasPrefix(lower, "isi :") ||
			strings.HasPrefix(lower, "isi:") || strings.HasPrefix(lower, "isi(") || strings.HasPrefix(lower, "isi (") ||
			strings.Contains(lower, "jerigen") || strings.Contains(lower, "jrigen") ||
			strings.Contains(lower, "derigen") || strings.Contains(lower, "drigen") || strings.Contains(lower, "jrg") ||
			regexp.MustCompile(`(?i)\d+(?:[.,]\d+)?[ \t.,]*(?:liter|ltr|lt\b|l\b)`).MatchString(lower)
		if isFillLine {
			isiLineIdx = i
			break
		}
	}

	if isiLineIdx >= 0 {
		for i := isiLineIdx + 1; i < len(lines); i++ {
			clean := stripLeadingSymbols(lines[i])
			lower := strings.ToLower(clean)
			if !reDigit.MatchString(lower) {
				continue
			}
			// Skip jika masih menyebut sebelum / awal / sblm
			if strings.Contains(lower, "sebelum") || strings.Contains(lower, "awal") || strings.Contains(lower, "sblm") {
				continue
			}
			if strings.Contains(lower, "colokan") || strings.Contains(lower, "clkn") ||
				strings.Contains(lower, "cokan") || strings.Contains(lower, "saldo") {
				// Pastikan memang sudah ada baris colokan awal sebelumnya agar colokan tunggal tidak terhitung ganda
				hasPrevColokan := false
				for j := 0; j < i; j++ {
					prevLower := strings.ToLower(stripLeadingSymbols(lines[j]))
					if reDigit.MatchString(prevLower) && (strings.Contains(prevLower, "colokan") || strings.Contains(prevLower, "clkn") ||
						strings.Contains(prevLower, "cokan") || strings.Contains(prevLower, "sebelum") ||
						strings.Contains(prevLower, "ebelum") || strings.Contains(prevLower, "sblm") ||
						strings.Contains(prevLower, "saldo") || strings.Contains(prevLower, "awal")) {
						hasPrevColokan = true
						break
					}
				}
				if !hasPrevColokan {
					continue
				}
				if m := reNum.FindStringSubmatch(clean); m != nil {
					v := parseNumber(m[1])
					if v > 0 {
						return v
					}
				}
			}
		}
	}

	return 0
}

// containsGaIsi checks if the block says "ga isi solar" or similar
func containsGaIsi(block string) bool {
	lower := strings.ToLower(block)
	patterns := []string{
		"ga isi", "ga isisolar", "ga isi solar", "tidak isi", "tdk isi",
	}
	for _, p := range patterns {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}

// ==================== UNIT MATCHING ====================

// stripNonAlphanumeric removes all spaces, dots, dashes, parentheses, symbols, etc., leaving only lowercase a-z and 0-9
func stripNonAlphanumeric(s string) string {
	s = strings.TrimSpace(s)
	re := regexp.MustCompile("[^a-zA-Z0-9]+")
	return strings.ToLower(re.ReplaceAllString(s, ""))
}

// matchUnit tries to match raw unit text to a master unit via alias or unit name
// Menggunakan normalisasi alfanumerik (menghilangkan spasi, titik, simbol) untuk memperbesar potensi kecocokan
func matchUnit(rawUnit string, units []SolarUnit) (bool, SolarUnit) {
	rawAlpha := stripNonAlphanumeric(rawUnit)
	if rawAlpha == "" {
		return false, SolarUnit{}
	}

	// 1. Exact alphanumeric match against Alias (e.g. "sk.330.02" -> "sk33002" == "sk33002")
	for _, u := range units {
		if u.Alias != "" && u.Alias != "0" {
			aliasAlpha := stripNonAlphanumeric(u.Alias)
			if aliasAlpha != "" && rawAlpha == aliasAlpha {
				return true, u
			}
		}
	}

	// 2. Exact alphanumeric match against Unit name (e.g. "cat950g02" == "cat950g02")
	for _, u := range units {
		unitAlpha := stripNonAlphanumeric(u.Unit)
		if unitAlpha != "" && rawAlpha == unitAlpha {
			return true, u
		}
	}

	// 3. Alphanumeric Contains: raw text contains alias (e.g. "sk20004bleker" contains "sk20004")
	for _, u := range units {
		if u.Alias != "" && u.Alias != "0" {
			aliasAlpha := stripNonAlphanumeric(u.Alias)
			if len(aliasAlpha) >= 3 && strings.Contains(rawAlpha, aliasAlpha) {
				return true, u
			}
		}
	}

	// 4. Alphanumeric Contains: raw text contains unit name (e.g. "cat950g02loader" contains "cat950g02")
	for _, u := range units {
		unitAlpha := stripNonAlphanumeric(u.Unit)
		if len(unitAlpha) >= 3 && strings.Contains(rawAlpha, unitAlpha) {
			return true, u
		}
	}

	// 5. Alphanumeric Reverse Contains: alias contains raw text (min 4 karakter alfanumerik)
	for _, u := range units {
		if u.Alias != "" && u.Alias != "0" {
			aliasAlpha := stripNonAlphanumeric(u.Alias)
			if len(rawAlpha) >= 4 && strings.Contains(aliasAlpha, rawAlpha) {
				return true, u
			}
		}
	}

	// 5b. Token match tidak bergantung urutan terhadap Alias (misal "kob SK.05" <-> "SK KOB 05")
	rawTokens := tokenizeAlphanumeric(rawUnit)
	if len(rawTokens) >= 2 {
		for _, u := range units {
			if u.Alias != "" && u.Alias != "0" {
				aliasTokens := tokenizeAlphanumeric(u.Alias)
				if tokensSubset(rawTokens, aliasTokens) {
					return true, u
				}
			}
		}
	}

	// 6. Special pattern matching untuk singkatan unik (misal 01/330 -> 330.01, sk05 -> SK KOB 05)
	for _, u := range units {
		if specialMatchUnit(rawUnit, u) {
			return true, u
		}
	}

	// 7. Fallback pencarian ke tabel dt_solar_unit_alias (unit_id -> dt_solar_unit.id)
	if ok, matched := matchUnitFromAliases(rawAlpha, rawTokens, units); ok {
		return true, matched
	}

	return false, SolarUnit{}
}

// matchUnitFromAliases mencari kecocokan input unit terhadap daftar alias dari dt_solar_unit_alias
func matchUnitFromAliases(rawAlpha string, rawTokens []string, units []SolarUnit) (bool, SolarUnit) {
	// 7a. Exact alphanumeric match
	for _, u := range units {
		for _, alias := range u.Aliases {
			if aliasAlpha := stripNonAlphanumeric(alias); aliasAlpha != "" && rawAlpha == aliasAlpha {
				return true, u
			}
		}
	}
	// 7b. Raw text contains alias
	for _, u := range units {
		for _, alias := range u.Aliases {
			if aliasAlpha := stripNonAlphanumeric(alias); len(aliasAlpha) >= 3 && strings.Contains(rawAlpha, aliasAlpha) {
				return true, u
			}
		}
	}
	// 7c. Alias contains raw text (min 4 char)
	for _, u := range units {
		for _, alias := range u.Aliases {
			if aliasAlpha := stripNonAlphanumeric(alias); len(rawAlpha) >= 4 && strings.Contains(aliasAlpha, rawAlpha) {
				return true, u
			}
		}
	}
	// 7d. Token subset match (tidak bergantung urutan kata)
	if len(rawTokens) >= 2 {
		for _, u := range units {
			for _, alias := range u.Aliases {
				if tokensSubset(rawTokens, tokenizeAlphanumeric(alias)) {
					return true, u
				}
			}
		}
	}
	return false, SolarUnit{}
}

func tokenizeAlphanumeric(s string) []string {
	re := regexp.MustCompile(`[a-zA-Z0-9]+`)
	raw := re.FindAllString(strings.ToLower(s), -1)
	return raw
}

func tokensSubset(sub, super []string) bool {
	if len(sub) == 0 || len(super) == 0 {
		return false
	}
	set := make(map[string]bool, len(super))
	for _, t := range super {
		set[t] = true
	}
	for _, t := range sub {
		if !set[t] {
			return false
		}
	}
	return true
}

// cleanUnitText normalizes unit text for comparison
func cleanUnitText(s string) string {
	return stripNonAlphanumeric(s)
}

// fuzzyMatchUnit does a fuzzy comparison between two cleaned unit strings
func fuzzyMatchUnit(input, target string) bool {
	inputLower := strings.ToLower(input)
	targetLower := strings.ToLower(target)

	// If the cleaned versions match
	if inputLower == targetLower {
		return true
	}

	// Check if one contains the other (for cases like "sk05" matching "SK05")
	if strings.Contains(inputLower, targetLower) || strings.Contains(targetLower, inputLower) {
		return true
	}

	return false
}

// specialMatchUnit handles tricky patterns like "SK 200 (04 bleker" -> "KOB 04"
func specialMatchUnit(rawUnit string, u SolarUnit) bool {
	lower := strings.ToLower(rawUnit)

	// Pattern: "komatsu" anywhere -> PC200-8
	if strings.Contains(lower, "komatsu") && strings.Contains(strings.ToLower(u.Alias), "komatsu") {
		return true
	}

	// Pattern: "SK 200 (04" or "sk200-04" or "200 04" -> match alias SK200-04 or SK200-03
	re200 := regexp.MustCompile(`(?i)(?:sk\s*)?200\s*[\(\-]?\s*0?(\d)`)
	if m := re200.FindStringSubmatch(lower); m != nil {
		num := m[1]
		aliasLower := strings.ToLower(u.Alias)
		unitLower := strings.ToLower(u.Unit)
		if strings.Contains(aliasLower, "200") && strings.HasSuffix(aliasLower, "0"+num) {
			return true
		}
		if strings.Contains(unitLower, "kob") && strings.HasSuffix(unitLower, "0"+num) {
			return true
		}
	}

	// Pattern: "01/330" or "330.01" -> SK330-8 (alias 330.01)
	re330 := regexp.MustCompile(`(?i)(?:0?1[/.]330|330[/.]0?1)`)
	if re330.MatchString(lower) {
		if strings.Contains(strings.ToLower(u.Alias), "330.01") {
			return true
		}
	}

	// Pattern: "sk05" or "sk 05" -> unit dengan alias mengandung "sk" & berakhiran "05" (misal "SK KOB 05")
	reSkNum := regexp.MustCompile(`(?i)^sk\s*[.\-]?\s*0?(\d)$`)
	if m := reSkNum.FindStringSubmatch(strings.TrimSpace(lower)); m != nil {
		num := m[1]
		aliasLower := strings.ToLower(u.Alias)
		if strings.Contains(aliasLower, "sk") && strings.HasSuffix(aliasLower, "0"+num) && !strings.Contains(strings.ToLower(u.Unit), "330") {
			return true
		}
	}

	return false
}

// ==================== DATE PARSING ====================

// parseDate handles multiple date formats from WA messages
func parseDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, fmt.Errorf("tanggal kosong")
	}

	// Clean common noise
	raw = strings.ReplaceAll(raw, "..", ".")
	raw = strings.TrimLeft(raw, ".")
	raw = strings.TrimRight(raw, ".")
	raw = strings.TrimSuffix(strings.ToLower(raw), ".malam")
	raw = strings.TrimSuffix(raw, " malam")
	raw = strings.TrimSuffix(raw, " pagi")

	// Remove excess spaces around slashes and dots
	re := regexp.MustCompile(`\s*/\s*`)
	raw = re.ReplaceAllString(raw, "/")
	re2 := regexp.MustCompile(`\s*\.\s*`)
	raw = re2.ReplaceAllString(raw, ".")

	// Map Indonesian month names
	monthMap := map[string]string{
		"jan": "01", "januari": "01",
		"feb": "02", "februari": "02",
		"mar": "03", "maret": "03",
		"apr": "04", "april": "04",
		"mei": "05", "may": "05",
		"jun": "06", "juni": "06",
		"jul": "07", "juli": "07",
		"agu": "08", "agustus": "08", "aug": "08",
		"sep": "09", "september": "09",
		"okt": "10", "oktober": "10", "oct": "10",
		"nov": "11", "november": "11",
		"des": "12", "desember": "12", "dec": "12",
	}

	// Try pattern: "24nov.2026" or "24.nov.2026" or "24 nov 2026" or "24nov2026" or "26 NOV 026"
	reMonthName := regexp.MustCompile(`(?i)(\d{1,2})\s*[.\s\-/]?\s*(jan(?:uari)?|feb(?:ruari)?|mar(?:et)?|apr(?:il)?|mei|may|jun(?:i)?|jul(?:i)?|agu(?:stus)?|aug|sep(?:tember)?|okt(?:ober)?|oct|nov(?:ember)?|des(?:ember)?|dec)\s*[.\s\-/]?\s*(\d{2,5})`)
	if m := reMonthName.FindStringSubmatch(raw); m != nil {
		day, _ := strconv.Atoi(m[1])
		monthStr := strings.ToLower(m[2])
		month := monthMap[monthStr]
		year := normalizeYear(m[3])
		dateStr := fmt.Sprintf("%04d-%s-%02d", year, month, day)
		return time.Parse("2006-01-02", dateStr)
	}

	// Try pattern: "dd/mm/yy" or "dd-mm-yyyy" or "dd/mm/026"
	reSlash := regexp.MustCompile(`(\d{1,2})[/\-](\d{1,2})[/\-](\d{2,5})`)
	if m := reSlash.FindStringSubmatch(raw); m != nil {
		day, _ := strconv.Atoi(m[1])
		month, _ := strconv.Atoi(m[2])
		year := normalizeYear(m[3])
		dateStr := fmt.Sprintf("%04d-%02d-%02d", year, month, day)
		return time.Parse("2006-01-02", dateStr)
	}

	// Try pattern: YYYY-MM-DD
	reISO := regexp.MustCompile(`(\d{4})[/\-](\d{1,2})[/\-](\d{1,2})`)
	if m := reISO.FindStringSubmatch(raw); m != nil {
		year, _ := strconv.Atoi(m[1])
		month, _ := strconv.Atoi(m[2])
		day, _ := strconv.Atoi(m[3])
		dateStr := fmt.Sprintf("%04d-%02d-%02d", year, month, day)
		return time.Parse("2006-01-02", dateStr)
	}

	return time.Time{}, fmt.Errorf("format tanggal tidak dikenali: %s", raw)
}

// normalizeYear handles typos like "20026" -> 2026, "26" -> 2026
func normalizeYear(s string) int {
	y, _ := strconv.Atoi(s)
	if y > 2099 {
		// Typo like "20026" -> take century (2000) + 2-digit year (y % 100)
		y = 2000 + (y % 100)
	} else if y < 100 {
		y += 2000
	}
	return y
}

// ==================== NUMBER PARSING ====================

// parseNumber cleans and parses a number string with comma/dot ambiguity
func parseNumber(s string) float64 {
	if s == "" {
		return 0
	}
	// Remove spaces, trailing 'h', and leading zeros (but keep at least one digit before decimal)
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "hH ")

	// Replace comma with dot for decimal
	s = strings.ReplaceAll(s, ",", ".")

	v, _ := strconv.ParseFloat(s, 64)
	return math.Round(v*10) / 10 // round to 1 decimal
}

// ==================== DATABASE INSERT ====================

// SaveParsedReports inserts parsed reports into dt_solar_autowa
func SaveParsedReports(db *gorm.DB, reports []ParsedSolarReport) (int, []string) {
	inserted := 0
	var errors []string

	for i, r := range reports {
		jam := guessJam(r.Tanggal, r.InWa)

		err := db.Exec(`
			INSERT INTO dt_solar_autowa (tgl, jam, unit, raw_unit, hm, i_awal, i_isi, i_akhir, awal, isi, akhir, in_wa, jns_dt)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.Tanggal.Format("2006-01-02"),
			jam,
			r.Unit,
			r.RawUnit,
			r.Hm,
			r.IAwal,
			r.IIsi,
			r.IAkhir,
			r.Awal,
			r.Isi,
			r.Akhir,
			r.InWa,
			r.JenisDt,
		).Error

		if err != nil {
			errors = append(errors, fmt.Sprintf("Row #%d (%s): %v", i+1, r.Unit, err))
		} else {
			inserted++
		}
	}

	return inserted, errors
}

// guessJam determines the jam (hour) value - uses WA timestamp if available, otherwise 0
func guessJam(tgl time.Time, waTimestamp *time.Time) int {
	if waTimestamp != nil {
		return waTimestamp.Hour()
	}
	return 0
}

// ==================== WA RESPONSE FORMATTER ====================

// FormatParseResult creates a WhatsApp-friendly summary of the parse result
func FormatParseResult(result ParseResult, insertCount int, insertErrors []string) string {
	var sb strings.Builder

	// Jika ada catatan anomali / notes validasi: GAGAL PARSE dan jabarkan notes (tulisan miring)
	allNotes := result.AllNotes()
	if len(allNotes) > 0 {
		sb.WriteString("❌ *GAGAL PARSE LAPORAN SOLAR*\n")
		sb.WriteString("==============================\n")
		for _, note := range allNotes {
			sb.WriteString(fmt.Sprintf("_%s_\n", note))
		}
		return sb.String()
	}

	if len(result.Reports) == 0 && len(result.Errors) > 0 {
		sb.WriteString("❌ *GAGAL PARSE LAPORAN SOLAR*\n")
		sb.WriteString("==============================\n")
		for _, e := range result.Errors {
			sb.WriteString(fmt.Sprintf("_• %s_\n", e))
		}
		return sb.String()
	}

	if len(result.Reports) == 1 {
		sb.WriteString("📋 *LAPORAN SOLAR TERPARSE*\n")
	} else {
		sb.WriteString(fmt.Sprintf("📋 *LAPORAN SOLAR - %d DATA TERPARSE*\n", len(result.Reports)))
	}
	sb.WriteString("==============================\n")

	for _, r := range result.Reports {
		jenis := "⛽ ISI"
		if r.JenisDt == "trigger" {
			jenis = "📏 TRIGGER"
		}
		// Tanpa nomor urut karena rata-rata mengirim 1 data saja
		sb.WriteString(fmt.Sprintf("%s | *%s*\n", jenis, r.Unit))
		sb.WriteString(fmt.Sprintf("   Tgl: %s | HM: %.1f\n", r.Tanggal.Format("02/01/2006"), r.Hm))

		if r.JenisDt == "isi" {
			sb.WriteString(fmt.Sprintf("   Awal: %s (%.1f L)\n", r.IAwal, r.Awal))
			sb.WriteString(fmt.Sprintf("   Isi: %s (%.1f L)\n", r.IIsi, r.Isi))
			if r.IAkhir != "" {
				sb.WriteString(fmt.Sprintf("   Akhir: %s (%.1f L)\n", r.IAkhir, r.Akhir))
			} else if r.Akhir > 0 {
				sb.WriteString(fmt.Sprintf("   Akhir: (%.1f L)\n", r.Akhir))
			}
		} else {
			sb.WriteString(fmt.Sprintf("   Saldo: %s (%.1f L)\n", r.IAwal, r.Awal))
		}
		sb.WriteString("------------------------------\n")
	}

	if insertCount > 0 {
		sb.WriteString(fmt.Sprintf("\n✅ %d data berhasil disimpan ke database\n", insertCount))
	}

	if len(result.Errors) > 0 {
		sb.WriteString("\n⚠️ *Peringatan Parse:*\n")
		for _, e := range result.Errors {
			sb.WriteString(fmt.Sprintf("• %s\n", e))
		}
	}

	if len(insertErrors) > 0 {
		sb.WriteString("\n❌ *Gagal Simpan:*\n")
		for _, e := range insertErrors {
			sb.WriteString(fmt.Sprintf("• %s\n", e))
		}
	}

	return sb.String()
}

// ==================== COMPACT FORMAT PARSER ====================

// parseCompactBlock handles the ultra-compact format: "01/330/43/cm\nHM:14942, 0"
func parseCompactBlock(block string, units []SolarUnit) (ParsedSolarReport, bool) {
	report := ParsedSolarReport{}

	// Pattern: XX/XXX/NN/cm
	reCompact := regexp.MustCompile(`(?i)(\d{2})/(\d{3})/(\d+)/cm`)
	if m := reCompact.FindStringSubmatch(block); m == nil {
		return report, false
	} else {
		unitCode := m[1] + "/" + m[2] // e.g. "01/330"
		cm, _ := strconv.ParseFloat(m[3], 64)

		// Try to match unit
		matched, matchedUnit := matchUnit(unitCode, units)
		if !matched {
			return report, false
		}

		report.Unit = matchedUnit.Unit
		report.RawUnit = unitCode
		report.Konsumsi = matchedUnit.Konsumsi
		report.JenisDt = "trigger"
		report.IAwal = fmt.Sprintf("%.0f cm", cm)
		report.Awal = models.SolarCmToLiter(cm, matchedUnit.Konsumsi, matchedUnit.Level1, matchedUnit.Konsumsi2)

		// Try to find HM
		reHm := regexp.MustCompile(`(?i)hm\s*[:.]?\s*([\d.,]+)`)
		if hm := reHm.FindStringSubmatch(block); hm != nil {
			report.Hm = parseNumber(hm[1])
		}

		return report, true
	}
}


// ==================== BOT INTEGRATION ====================

// isSolarReport detects if the incoming WA message is a solar report (not a slash command)
func isSolarReport(body string) bool {
	lower := strings.ToLower(body)
	trimmed := strings.TrimSpace(lower)
	if strings.HasPrefix(trimmed, "/") {
		return false
	}
	if strings.Contains(lower, "laporan solar") {
		return true
	}
	// Fallback jika tidak menyertakan kata "laporan solar" tapi berisi format unit, hm, dan colokan/sebelum
	hasUnit := strings.Contains(lower, "unit:") || strings.Contains(lower, "unit :")
	hasHM := strings.Contains(lower, "hm:") || strings.Contains(lower, "hm :")
	hasColokan := strings.Contains(lower, "colokan") || strings.Contains(lower, "isi solar") ||
		strings.Contains(lower, "sebelum") || strings.Contains(lower, "saldo")
	return hasUnit && hasHM && hasColokan
}

// GetTargetSolarGroup retrieves the configured group ID from wa_config or .env
func GetTargetSolarGroup(db *gorm.DB) string {
	if db != nil {
		var val string
		err := db.Raw("SELECT conf_value FROM wa_config WHERE conf_key = 'wa_solar_group_id' LIMIT 1").Scan(&val).Error
		if err == nil && strings.TrimSpace(val) != "" {
			return strings.TrimSpace(val)
		}
	}
	// Fallback to environment variable
	return ""
}

// handleSolarReport processes an incoming solar report message from WhatsApp
func (b *WhatsAppBot) handleSolarReport(chatJID types.JID, body, senderPhone string, waTimestamp *time.Time) string {
	if b.dbCsv == nil {
		return "❌ Database tidak terhubung."
	}

	// Filter grup target jika sudah dikonfigurasi
	targetGroup := GetTargetSolarGroup(b.dbCsv)
	if targetGroup != "" {
		if chatJID.String() != targetGroup {
			// Silent ignore: bukan dari grup solar resmi
			fmt.Printf("[WhatsApp Solar] Laporan diabaikan karena bukan dari grup solar resmi (Chat: %s, Target: %s)\n",
				chatJID.String(), targetGroup)
			return ""
		}
	}

	// Parse the WA text
	result := ParseSolarWA(b.dbCsv, body, waTimestamp)

	if len(result.Reports) == 0 {
		if len(result.Errors) > 0 {
			return FormatParseResult(result, 0, nil)
		}
		return "" // empty, no reports found — don't reply
	}

	for _, r := range result.Reports {
		fmt.Printf("[Solar Report] Unit: %s | HM: %.1f | Colokan: %s | Notes: %v\n", r.Unit, r.Hm, r.IAwal, r.Notes)
	}

	// Jangan simpan ke database jika ada notes validasi anomali!
	if len(result.AllNotes()) > 0 {
		return FormatParseResult(result, 0, nil)
	}

	// Save to database
	insertCount, insertErrors := SaveParsedReports(b.dbCsv, result.Reports)

	// Format and return the response
	return FormatParseResult(result, insertCount, insertErrors)
}
