package whatsapp

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.mau.fi/whatsmeow/types"
	"gorm.io/gorm"
)

// StoringReport merepresentasikan satu baris data hasil parse pesan WA Storing
// yang dipetakan ke tabel storing_autowa.
type StoringReport struct {
	ID        int        `gorm:"primaryKey;column:id;autoIncrement"`
	Tgl       *time.Time `gorm:"column:tgl;type:date"`
	Nama      string     `gorm:"column:nama"`
	Hp        string     `gorm:"column:hp"`
	Nopol     string     `gorm:"column:nopol"`
	Nobak     string     `gorm:"column:nobak"`
	Odometer  string     `gorm:"column:odometer"`
	Muatan    string     `gorm:"column:muatan"`
	Kendala   string     `gorm:"column:kendala"`
	Kebutuhan string     `gorm:"column:kebutuhan"`
	Lokasi    string     `gorm:"column:lokasi"`
	Foto      string     `gorm:"column:foto"`
	Unit      string     `gorm:"column:unit"`
	Planner   string     `gorm:"column:planner"`
	WaSender  string     `gorm:"column:wa_sender"`
	Maps      string     `gorm:"column:maps"`
}

func (StoringReport) TableName() string {
	return "storing_autowa"
}

// StoringParseResult menyimpan hasil parsing beserta daftar field wajib yang kurang.
type StoringParseResult struct {
	Report        StoringReport
	MissingFields []string
}

var (
	reStoringHeader        = regexp.MustCompile(`(?i)\b(?:info|impo|inpo)\s+se?toring\b`)
	reStoringSeparator     = regexp.MustCompile(`^[=\-_*~]{3,}$`)
	reStoringTemplateTitle = regexp.MustCompile(`(?i)^data\s+storing\s+(?:diterima|terindikasi\s+tidak\s+lengkap)\b.*$`)
	reStoringNamaWithPhone = regexp.MustCompile(`^(.*?)\s*\(\s*(\+?\d[\d\s\-]{8,}\d)\s*\)\s*$`)
	reStoringPlateVal = regexp.MustCompile(`(?i)^([A-Z]{1,2})\s*(\d{1,4})\s*([A-Z]{1,3})?$`)
	reStoringPlateIn  = regexp.MustCompile(`(?i)\b([A-Z]{1,2})\s*(\d{1,4})\s*([A-Z]{1,3})\b`)
	reStoringDayPrefix = regexp.MustCompile(`(?i)^(?:senin|selasa|rabu|kamis|jum['’]?at|sabtu|minggu)\s*,?\s*`)
	reStoringDateDM   = regexp.MustCompile(`(?i)^(\d{1,2})\s*[.\s\-/]?\s*(jan(?:uari)?|feb(?:ruari)?|mar(?:et)?|apr(?:il)?|mei|may|jun(?:i)?|jul(?:i)?|agu(?:stus)?|aug|sep(?:tember)?|okt(?:ober)?|oct|nov(?:ember)?|des(?:ember)?|dec)(?:\s*[.\s\-/]?\s*(\d{2,4}))?\b`)
	reStoringLokasi   = regexp.MustCompile(`(?i)\b(?:res\s*area|rest\s*area|km\s*\d+|tol|jln\.?|jl\.?|jalan|depan|simpang|gerbang|exit|spbu|pom|jembatan|terminal|pelabuhan|pasar|kec\.?|kecamatan|kab\.?|desa)\b`)
	reStoringButuh    = regexp.MustCompile(`(?i)\b(?:dongkrak|ban|baut|baud|kunci|oli|selang|aki|accu|velg|pelek|kampas|per|bearing|laher|radiator|fanbelt|vanbelt|step|serep|pcs|biji|buah|set|perlengkapan|bongkar|mekanik)\b`)
	reStoringVehClass = regexp.MustCompile(`(?i)^(?:cdd(?:\s*[a-z0-9]+)?|cde(?:\s*[a-z0-9]+)?|fuso|tronton|wingbox|dump\s*truck|engkel)$`)
	reStoringPhoneSeq = regexp.MustCompile(`(?:\+?\d[\d\s\-]{9,}\d)`)
	reStoringMapsURL  = regexp.MustCompile(`(?i)https?://(?:maps\.app\.goo\.gl/\S+|goo\.gl/maps/\S+|(?:www\.)?(?:maps\.google\.com|google\.com/maps)\S*)`)
	reStoringSpaces   = regexp.MustCompile(`\s+`)
)

// IsStoringResponseBlocked memeriksa apakah respon WA untuk data storing sedang diblokir di tabel storing_config (id = 1).
func IsStoringResponseBlocked(db *gorm.DB) bool {
	if db == nil {
		return false
	}
	var blocked int
	err := db.Raw("SELECT COALESCE(blocked, 0) FROM storing_config WHERE id = 1 LIMIT 1").Scan(&blocked).Error
	if err != nil {
		return false
	}
	return blocked == 1
}

func (b *WhatsAppBot) storingReplyIfAllowed(reply string) string {
	if reply == "" || IsStoringResponseBlocked(b.dbCsv) {
		return ""
	}
	return reply
}

// GetTargetStoringGroup mengambil ID grup WA resmi untuk laporan mobil storing dari tabel wa_config.
func GetTargetStoringGroup(db *gorm.DB) string {
	if db != nil {
		var val string
		err := db.Raw("SELECT conf_value FROM wa_config WHERE conf_key = 'wa_storing_group_id' LIMIT 1").Scan(&val).Error
		if err == nil && strings.TrimSpace(val) != "" {
			return strings.TrimSpace(val)
		}
	}
	return ""
}

// isStoringReport mendeteksi apakah pesan masuk merupakan laporan mobil storing (bukan command slash).
func isStoringReport(body string) bool {
	cleaned := cleanInvisibleChars(body)
	trimmed := strings.TrimSpace(cleaned)
	if trimmed == "" || strings.HasPrefix(trimmed, "/") {
		return false
	}

	if reStoringHeader.MatchString(cleaned) {
		return true
	}

	// Jangan bentrok dengan laporan solar
	lower := strings.ToLower(cleaned)
	if strings.Contains(lower, "laporan solar") || strings.Contains(lower, "colokan") || strings.Contains(lower, "isi solar") {
		return false
	}

	// Fallback jika header lupa ditulis namun berisi field khas laporan storing
	hasNopol := strings.Contains(lower, "nopol") || strings.Contains(lower, "nopo") || reStoringPlateIn.MatchString(cleaned)
	hasKendala := strings.Contains(lower, "kendala")
	hasLokasi := strings.Contains(lower, "lokasi") || reStoringLokasi.MatchString(lower)
	return hasNopol && hasKendala && hasLokasi
}

// ParseStoringWA mem-parsing teks WA laporan mobil storing menjadi StoringParseResult yang terstandarisasi.
func ParseStoringWA(rawText string, hasPhoto bool, waTimestamp *time.Time) StoringParseResult {
	refTime := time.Now()
	if waTimestamp != nil && !waTimestamp.IsZero() {
		refTime = *waTimestamp
	}

	fotoVal := "Tidak"
	if hasPhoto {
		fotoVal = "Ada"
	}

	report := StoringReport{
		Foto: fotoVal,
	}

	cleaned := cleanInvisibleChars(rawText)
	rawLines := strings.Split(cleaned, "\n")

	var fallbackUnit string
	var unitParts []string
	var parsedDate *time.Time
	lastField := ""

	var expandedLines []string
	for _, rawLine := range rawLines {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" {
			continue
		}
		// Bersihkan formatting WA (*bold*, ~coret~), emoji, dan simbol awal baris
		cleanedLine := strings.NewReplacer("*", "", "~", "").Replace(trimmed)
		cleanedLine = strings.TrimSpace(stripLeadingSymbols(cleanedLine))
		if reStoringSeparator.MatchString(cleanedLine) {
			continue
		}
		cleanedLine = stripLeadingEmojiAndSymbols(cleanedLine)
		if cleanedLine == "" || strings.HasPrefix(cleanedLine, "#") {
			continue
		}
		// Jika baris menggabungkan beberapa field dengan '|' (contoh: "Unit: GIGA | Nopol: B 9569 FYZ"), pecah per field.
		if strings.Contains(cleanedLine, "|") {
			parts := strings.Split(cleanedLine, "|")
			if len(parts) > 1 {
				allLabeled := true
				cleanedParts := make([]string, 0, len(parts))
				for _, p := range parts {
					cp := stripLeadingEmojiAndSymbols(p)
					if cp == "" {
						continue
					}
					if _, _, ok := matchStoringField(cp, &report); !ok {
						allLabeled = false
						break
					}
					cleanedParts = append(cleanedParts, cp)
				}
				if allLabeled && len(cleanedParts) > 1 {
					expandedLines = append(expandedLines, cleanedParts...)
					continue
				}
			}
		}
		expandedLines = append(expandedLines, cleanedLine)
	}

	for _, line := range expandedLines {
		if reStoringTemplateTitle.MatchString(line) || reStoringSeparator.MatchString(line) {
			lastField = ""
			continue
		}

		// Lewati baris judul header (INFO STORING / INFO SETORING / impo storing)
		if reStoringHeader.MatchString(line) {
			rest := strings.TrimSpace(reStoringHeader.ReplaceAllString(line, ""))
			if rest == "" {
				lastField = ""
				continue
			}
			// Contoh: "INFO STORING UNIT CILEGON" -> fallback unit bila Type unit tidak ada;
			// "Info storing Mitsubisi canter" -> tambahkan ke unitParts.
			if strings.HasPrefix(strings.ToLower(rest), "unit ") {
				if fallbackUnit == "" {
					fallbackUnit = normalizeStoringUnit(strings.TrimSpace(rest[4:]))
				}
			} else if v := normalizeStoringUnit(rest); v != "" {
				unitParts = appendUniqueString(unitParts, v)
				report.Unit = strings.Join(unitParts, " / ")
			}
			lastField = ""
			continue
		}

		// Cek apakah baris adalah kelas kendaraan berdiri sendiri (misal "CDD B")
		if reStoringVehClass.MatchString(line) {
			if fallbackUnit == "" {
				fallbackUnit = strings.ToUpper(collapseSpaces(line))
			}
			lastField = ""
			continue
		}

		field, val, matched := matchStoringField(line, &report)
		if matched {
			lastField = field
			val = trimStoringValue(val)
			switch field {
			case "tgl":
				if t, ok := parseStoringDate(val, refTime); ok {
					parsedDate = &t
				}
			case "unit":
				if v := normalizeStoringUnit(val); v != "" {
					unitParts = appendUniqueString(unitParts, v)
					report.Unit = strings.Join(unitParts, " / ")
				}
			case "planner":
				if v := normalizeStoringPlanner(val); v != "" {
					report.Planner = v
				}
			case "nama":
				namePart := val
				if mp := reStoringNamaWithPhone.FindStringSubmatch(val); mp != nil {
					namePart = strings.TrimSpace(mp[1])
					if report.Hp == "" {
						if ph := normalizeStoringPhone(mp[2]); ph != "" {
							report.Hp = ph
						}
					}
				}
				if v := normalizeTitleCase(namePart); v != "" {
					report.Nama = v
				}
			case "hp":
				phone, trailing := extractPhoneAndTrailing(val)
				if phone != "" {
					report.Hp = phone
				}
				if trailing != "" {
					if report.Kebutuhan == "" && reStoringNeedHint.MatchString(trailing) {
						cleanedNeed := collapseSpaces(reStoringNeedPrefix.ReplaceAllString(trailing, ""))
						if cleanedNeed != "" {
							report.Kebutuhan = cleanedNeed
						} else {
							report.Kebutuhan = trailing
						}
					} else {
						appendKendala(&report, trailing)
					}
				}
			case "nopol_or_bak", "nopol":
				nopol, nobak := parseNopolAndNobak(val)
				if nopol != "" {
					report.Nopol = nopol
				}
				if nobak != "" {
					report.Nobak = nobak
				}
			case "nobak":
				if v := cleanAlphaNumSpace(val); v != "" {
					report.Nobak = strings.ToUpper(v)
				}
			case "odometer":
				if v := normalizeStoringOdometer(val); v != "" {
					report.Odometer = v
				}
			case "muatan":
				if v := normalizeStoringMuatan(val); v != "" {
					report.Muatan = v
				}
			case "kendala":
				if v := collapseSpaces(val); v != "" {
					appendKendala(&report, v)
				}
			case "kendala_extra":
				if v := collapseSpaces(val); v != "" {
					appendKendala(&report, v)
					lastField = "kendala"
				}
			case "kebutuhan":
				if v := collapseSpaces(val); v != "" {
					report.Kebutuhan = v
				}
			case "lokasi":
				if v := collapseSpaces(val); v != "" {
					report.Lokasi = v
				}
			case "foto":
				// Hanya update jika tidak ada foto lampiran baru pada pesan ini
				if !hasPhoto {
					lv := strings.ToLower(strings.TrimSpace(val))
					if strings.HasPrefix(lv, "ada") || strings.HasPrefix(lv, "ya") {
						report.Foto = "Ada"
					} else if strings.HasPrefix(lv, "tidak") || strings.HasPrefix(lv, "tdk") || strings.HasPrefix(lv, "no") {
						report.Foto = "Tidak"
					}
				}
			case "sender":
				// Baris metadata Sender dari template balasan bot diabaikan (tidak masuk ke kendala)
			}
			continue
		}

		// Tangani baris tanpa label:
		// 1. Cek apakah berisi nomor HP (>= 11 digit)
		if report.Hp == "" {
			if phone, trailing := extractPhoneMinDigitsWithTrailing(line, 11); phone != "" {
				report.Hp = phone
				if trailing != "" {
					if report.Kebutuhan == "" && reStoringNeedHint.MatchString(trailing) {
						cleanedNeed := collapseSpaces(reStoringNeedPrefix.ReplaceAllString(trailing, ""))
						if cleanedNeed != "" {
							report.Kebutuhan = cleanedNeed
						} else {
							report.Kebutuhan = trailing
						}
					} else {
						appendKendala(&report, trailing)
					}
				}
				lastField = "hp"
				continue
			}
		}

		// 2. Cek apakah baris adalah tanggal tanpa label (misal "Senin 15 desember" atau "Rabu 16 Des 2026")
		if parsedDate == nil {
			if t, ok := parseStoringDate(line, refTime); ok {
				parsedDate = &t
				lastField = ""
				continue
			}
		}

		// 3. Tangani baris tanpa label lokasi / kebutuhan / lanjutan multi-baris
		normLine := collapseSpaces(line)
		if report.Lokasi == "" && reStoringLokasi.MatchString(normLine) {
			report.Lokasi = normLine
			lastField = "lokasi"
			continue
		}
		if lastField == "kendala" && report.Kebutuhan == "" && reStoringButuh.MatchString(normLine) {
			report.Kebutuhan = normLine
			lastField = "kebutuhan"
			continue
		}
		if lastField == "kebutuhan" && report.Lokasi == "" {
			report.Lokasi = normLine
			lastField = "lokasi"
			continue
		}
		if lastField == "kendala" && report.Kendala != "" {
			report.Kendala = collapseSpaces(report.Kendala + " " + normLine)
			continue
		}
		if lastField == "kebutuhan" && report.Kebutuhan != "" {
			report.Kebutuhan = collapseSpaces(report.Kebutuhan + " " + normLine)
			continue
		}
		if lastField == "lokasi" && report.Lokasi != "" {
			report.Lokasi = collapseSpaces(report.Lokasi + " " + normLine)
			continue
		}

		// 4. Informasi tidak dikenal lainnya masuk ke kendala
		appendKendala(&report, normLine)
	}

	if report.Unit == "" && fallbackUnit != "" {
		report.Unit = fallbackUnit
	}

	if parsedDate == nil {
		t := time.Date(refTime.Year(), refTime.Month(), refTime.Day(), 0, 0, 0, 0, refTime.Location())
		parsedDate = &t
	}
	report.Tgl = parsedDate

	// Pastikan semua kolom aman terhadap batas panjang varchar di tabel storing_autowa
	report.Nama = truncateRunes(report.Nama, 100)
	report.Hp = truncateRunes(report.Hp, 25)
	report.Nopol = truncateRunes(report.Nopol, 25)
	report.Nobak = truncateRunes(report.Nobak, 25)
	report.Odometer = truncateRunes(report.Odometer, 25)
	report.Muatan = truncateRunes(report.Muatan, 10)
	report.Kendala = truncateRunes(report.Kendala, 255)
	report.Kebutuhan = truncateRunes(report.Kebutuhan, 255)
	report.Lokasi = truncateRunes(report.Lokasi, 100)
	report.Foto = truncateRunes(report.Foto, 10)
	report.Unit = truncateRunes(report.Unit, 100)
	report.Planner = truncateRunes(report.Planner, 100)
	if report.Maps == "" {
		if mapsURL := ExtractGoogleMapsURL(cleaned); mapsURL != "" {
			report.Maps = mapsURL
			if report.Lokasi != "" {
				locWithoutURL := collapseSpaces(reStoringMapsURL.ReplaceAllString(report.Lokasi, ""))
				report.Lokasi = truncateRunes(locWithoutURL, 100)
			}
		}
	}
	report.Maps = truncateRunes(report.Maps, 255)

	var missing []string
	if report.Nopol == "" && report.Nobak == "" {
		missing = append(missing, "Nopol / No Bak")
	}
	if report.Hp == "" {
		missing = append(missing, "No HP")
	}

	return StoringParseResult{
		Report:        report,
		MissingFields: missing,
	}
}

type storingLabelRule struct {
	field   string
	pattern *regexp.Regexp
}

var storingLabelRules = []storingLabelRule{
	{field: "tgl", pattern: regexp.MustCompile(`(?i)^(?:tanggal|tgl)\b[.\s]*[:=;\-]?\s*(.*)$`)},
	{field: "unit", pattern: regexp.MustCompile(`(?i)^(?:typ(?:e)?\s+unit|tipe\s+unit|jenis\s+unit|unit)\b[.\s]*[:=;\-]?\s*(.*)$`)},
	{field: "planner", pattern: regexp.MustCompile(`(?i)^(?:nama\s+)?(?:pl[ae]n+er)\b[.\s]*[:=;\-]?\s*(.*)$`)},
	{field: "nama", pattern: regexp.MustCompile(`(?i)^(?:nama\s*(?:sopir|supir|driver)|sopir|supir|driver|nama)\b[.\s]*[:=;\-]?\s*(.*)$`)},
	{field: "hp", pattern: regexp.MustCompile(`(?i)^(?:no\.?\s*(?:hp|tlp|tlpn|telp|telepon|telfon|wa)|hp|tlp|tlpn|telp|telepon|telfon)(?:\s*(?:sopir|supir|driver))?\b[.\s]*[:=;\-]?\s*(.*)$`)},
	{field: "nopol_or_bak", pattern: regexp.MustCompile(`(?i)^(?:no\.?\s*pol(?:isi)?|nopol)\s*\/\s*(?:no(?:mor)?\.?\s*bak|nobak)\b[.\s]*[:=;\-]?\s*(.*)$`)},
	{field: "nobak", pattern: regexp.MustCompile(`(?i)^(?:no(?:mor)?\.?\s*bak|nobak)\b[.\s]*[:=;\-]?\s*(.*)$`)},
	{field: "nopol", pattern: regexp.MustCompile(`(?i)^(?:no\.?\s*pol(?:isi)?|nopol|nopo|plat(?:\s*no(?:mor)?)?)\b[.\s]*[:=;\-]?\s*(.*)$`)},
	{field: "odometer", pattern: regexp.MustCompile(`(?i)^(?:odo\s*(?:meter|mtr)|odometer|odo)\b[.\s]*[:=;\-]?\s*(.*)$`)},
	{field: "muatan", pattern: regexp.MustCompile(`(?i)^(?:kosong[,/\-\s]*isi|isi[,/\-\s]*kosong|status\s+muatan|muatan)\b[.\s]*[:=;\-]?\s*(.*)$`)},
	{field: "kendala", pattern: regexp.MustCompile(`(?i)^(?:kendala|keluhan|masalah|kerusakan|trouble|storing)\b[.\s]*[:=;\-]?\s*(.*)$`)},
	{field: "kebutuhan", pattern: regexp.MustCompile(`(?i)^(?:kebutuhan|keperluan|dibutuhkan|butuh|permintaan|request|(?:(?:yang|yg)\s+)?perlu\s*di\s*bawa)\b[.\s]*[:=;\-]?\s*(.*)$`)},
	{field: "lokasi", pattern: regexp.MustCompile(`(?i)^(?:lokasi|alamat|tempat)\b[.\s]*[:=;\-]?\s*(.*)$`)},
	{field: "foto", pattern: regexp.MustCompile(`(?i)^(?:foto)\b[.\s]*[:=;\-]?\s*(.*)$`)},
	{field: "sender", pattern: regexp.MustCompile(`(?i)^(?:wa\s*sender|sender|pengirim)\b[.\s]*[:=;\-]?\s*(.*)$`)},
}

var (
	reStoringPosisi  = regexp.MustCompile(`(?i)^posisi\b\s*[:=;\-]?\s*(.*)$`)
	reStoringNoPlate = regexp.MustCompile(`(?i)^no\.?\b\s*[:=;\-]?\s*([A-Z]{1,2}\s*\d{1,4}\s*[A-Z]{1,3})\s*$`)
	reStoringNoPhone = regexp.MustCompile(`(?i)^no\.?\b\s*[:=;\-]?\s*(\+?\d[\d\s\-]{9,}\d)\s*$`)
)

func matchStoringField(line string, current *StoringReport) (string, string, bool) {
	for _, rule := range storingLabelRules {
		if m := rule.pattern.FindStringSubmatch(line); m != nil {
			return rule.field, trimStoringValue(m[1]), true
		}
	}

	if m := reStoringPosisi.FindStringSubmatch(line); m != nil {
		val := trimStoringValue(m[1])
		lower := strings.ToLower(val)
		if strings.Contains(lower, "isi") || strings.Contains(lower, "kosong") || strings.Contains(lower, "muat") {
			return "muatan", val, true
		}
		// Jika Lokasi sudah terisi eksplisit dan baris Posisi menjelaskan kondisi kendaraan (bukan lokasi),
		// jangan menimpa lokasi — gabungkan ke kendala.
		if current != nil && current.Lokasi != "" && !reStoringLokasi.MatchString(val) {
			return "kendala_extra", "Posisi " + val, true
		}
		return "lokasi", val, true
	}

	if m := reStoringNoPlate.FindStringSubmatch(line); m != nil {
		return "nopol", trimStoringValue(m[1]), true
	}

	if m := reStoringNoPhone.FindStringSubmatch(line); m != nil {
		return "hp", trimStoringValue(m[1]), true
	}

	return "", "", false
}

var (
	reStoringNonAlphaNum  = regexp.MustCompile(`[^a-zA-Z0-9]+`)
	reStoringBakPrefix    = regexp.MustCompile(`(?i)\b(?:no(?:mor)?|bak)\b`)
	reStoringNeedHint     = regexp.MustCompile(`(?i)\b(?:perlu\s*di\s*bawa|di\s*perlukan|diperlukan|kebutuhan|keperluan|dibutuhkan|butuh)\b`)
	reStoringNeedPrefix   = regexp.MustCompile(`(?i)^(?:yg|yang)?\s*(?:perlu\s*di\s*bawa|di\s*perlukan|diperlukan|kebutuhan|keperluan|dibutuhkan|butuh)\s*[:=\-]?\s*`)
)

func stripLeadingEmojiAndSymbols(s string) string {
	cleaned := cleanInvisibleChars(s)
	return strings.TrimLeftFunc(cleaned, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '#'
	})
}

func trimStoringValue(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, ":=;*/ ")
	s = strings.TrimRight(s, ":=; ")
	return strings.TrimSpace(s)
}

func cleanAlphaNumSpace(s string) string {
	return collapseSpaces(reStoringNonAlphaNum.ReplaceAllString(s, " "))
}

func parseNopolAndNobak(raw string) (string, string) {
	cleaned := cleanAlphaNumSpace(raw)
	if cleaned == "" {
		return "", ""
	}
	if loc := reStoringPlateIn.FindStringSubmatchIndex(cleaned); loc != nil {
		p1 := strings.ToUpper(cleaned[loc[2]:loc[3]])
		p2 := cleaned[loc[4]:loc[5]]
		p3 := strings.ToUpper(cleaned[loc[6]:loc[7]])
		nopol := fmt.Sprintf("%s %s %s", p1, p2, p3)
		rem := strings.TrimSpace(cleaned[:loc[0]] + " " + cleaned[loc[1]:])
		rem = collapseSpaces(reStoringBakPrefix.ReplaceAllString(rem, ""))
		return nopol, strings.ToUpper(rem)
	}
	rem := collapseSpaces(reStoringBakPrefix.ReplaceAllString(cleaned, ""))
	return "", strings.ToUpper(rem)
}

func appendKendala(report *StoringReport, text string) {
	text = collapseSpaces(text)
	if report == nil || text == "" {
		return
	}
	if report.Kendala != "" {
		report.Kendala = collapseSpaces(report.Kendala + " | " + text)
	} else {
		report.Kendala = text
	}
}

func appendUniqueString(list []string, val string) []string {
	for _, item := range list {
		if strings.EqualFold(item, val) {
			return list
		}
	}
	return append(list, val)
}

func extractPhoneAndTrailing(s string) (string, string) {
	if loc := reStoringPhoneSeq.FindStringIndex(s); loc != nil {
		phone := normalizeStoringPhone(s[loc[0]:loc[1]])
		trailing := collapseSpaces(s[:loc[0]] + " " + s[loc[1]:])
		return phone, trailing
	}
	return normalizeStoringPhone(s), ""
}

func extractPhoneMinDigitsWithTrailing(s string, minDigits int) (string, string) {
	reNonDigit := regexp.MustCompile(`\D+`)
	for _, loc := range reStoringPhoneSeq.FindAllStringIndex(s, -1) {
		digits := reNonDigit.ReplaceAllString(s[loc[0]:loc[1]], "")
		if len(digits) >= minDigits {
			phone := normalizeStoringPhone(digits)
			trailing := collapseSpaces(s[:loc[0]] + " " + s[loc[1]:])
			return phone, trailing
		}
	}
	return "", ""
}

func parseStoringDate(raw string, refTime time.Time) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}

	// Hapus awalan nama hari Indonesia jika ada (misal "Senin 15 desember", "Rabu 16 Des 2026")
	raw = strings.TrimSpace(reStoringDayPrefix.ReplaceAllString(raw, ""))

	// Coba parser tanggal lengkap dari solar_parser terlebih dahulu (misal "11-12-2026", "16/12/2026", "16 Des 2026")
	if t, err := parseDate(raw); err == nil {
		return t, true
	}

	// Fallback untuk tanggal tanpa tahun (misal "11 Des", "15 desember")
	monthMap := map[string]time.Month{
		"jan": time.January, "januari": time.January,
		"feb": time.February, "februari": time.February,
		"mar": time.March, "maret": time.March,
		"apr": time.April, "april": time.April,
		"mei": time.May, "may": time.May,
		"jun": time.June, "juni": time.June,
		"jul": time.July, "juli": time.July,
		"agu": time.August, "agustus": time.August, "aug": time.August,
		"sep": time.September, "september": time.September,
		"okt": time.October, "oktober": time.October, "oct": time.October,
		"nov": time.November, "november": time.November,
		"des": time.December, "desember": time.December, "dec": time.December,
	}

	if m := reStoringDateDM.FindStringSubmatch(raw); m != nil {
		day, _ := strconv.Atoi(m[1])
		year := refTime.Year()
		if m[3] != "" {
			year = normalizeYear(m[3])
		}
		if month, ok := monthMap[strings.ToLower(m[2])]; ok && day >= 1 && day <= 31 {
			return time.Date(year, month, day, 0, 0, 0, 0, refTime.Location()), true
		}
	}

	return time.Time{}, false
}

func collapseSpaces(s string) string {
	return strings.TrimSpace(reStoringSpaces.ReplaceAllString(s, " "))
}

func truncateRunes(s string, maxLen int) string {
	if maxLen <= 0 || utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	runes := []rune(s)
	return strings.TrimSpace(string(runes[:maxLen]))
}

func normalizeTitleCase(s string) string {
	s = collapseSpaces(s)
	if s == "" {
		return ""
	}
	words := strings.Fields(s)
	for i, w := range words {
		runes := []rune(strings.ToLower(w))
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
			words[i] = string(runes)
		}
	}
	return strings.Join(words, " ")
}

func normalizeStoringUnit(s string) string {
	return strings.ToUpper(collapseSpaces(s))
}

func normalizeStoringPlanner(s string) string {
	s = collapseSpaces(s)
	if s == "" {
		return ""
	}
	words := strings.Fields(s)
	for i, w := range words {
		lower := strings.ToLower(strings.TrimSuffix(w, "."))
		if lower == "pk" || lower == "bpk" {
			words[i] = "Pak"
			continue
		}
		runes := []rune(strings.ToLower(w))
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
			words[i] = string(runes)
		}
	}
	return strings.Join(words, " ")
}

func normalizeStoringPhone(s string) string {
	reDigits := regexp.MustCompile(`\D+`)
	digits := reDigits.ReplaceAllString(s, "")
	if digits == "" {
		return ""
	}
	if strings.HasPrefix(digits, "62") {
		digits = "0" + digits[2:]
	}
	return digits
}

func normalizeStoringNopol(s string) string {
	s = collapseSpaces(strings.ToUpper(s))
	if s == "" {
		return ""
	}
	if m := reStoringPlateVal.FindStringSubmatch(s); m != nil {
		parts := []string{m[1], m[2]}
		if m[3] != "" {
			parts = append(parts, m[3])
		}
		return strings.Join(parts, " ")
	}
	return s
}

func normalizeStoringOdometer(s string) string {
	s = collapseSpaces(s)
	if s == "" || s == "-" {
		return ""
	}
	// Hapus pemisah ribuan titik/koma dan satuan "km" bila berupa angka murni
	cleaned := strings.TrimSpace(regexp.MustCompile(`(?i)\s*km$`).ReplaceAllString(s, ""))
	noSep := strings.NewReplacer(".", "", ",", "", " ", "").Replace(cleaned)
	if regexp.MustCompile(`^\d+$`).MatchString(noSep) {
		return noSep
	}
	return cleaned
}

func normalizeStoringMuatan(s string) string {
	lower := strings.ToLower(collapseSpaces(s))
	if lower == "" {
		return ""
	}
	if strings.Contains(lower, "kosong") || strings.Contains(lower, "ksg") {
		return "Kosong"
	}
	if strings.Contains(lower, "isi") || strings.Contains(lower, "muat") {
		return "Isi"
	}
	return normalizeTitleCase(s)
}

// ExtractGoogleMapsURL mengekstrak URL Google Maps pertama yang ditemukan dalam teks.
func ExtractGoogleMapsURL(text string) string {
	m := reStoringMapsURL.FindString(text)
	if m == "" {
		return ""
	}
	return truncateRunes(strings.TrimRight(m, ".,;)"), 255)
}

// NormalizeWaSender menormalisasi nomor/ID pengirim WA untuk disimpan ke kolom wa_sender.
func NormalizeWaSender(sender string) string {
	raw, p0, _ := CleanPhone(sender)
	if raw == "" {
		return truncateRunes(strings.TrimSpace(sender), 50)
	}
	if !IsLID(raw) && p0 != "" {
		return truncateRunes(p0, 50)
	}
	return truncateRunes(raw, 50)
}

// FindRecentStoringBySender mencari record storing_autowa terbaru milik pengirim dalam jendela waktu tertentu.
func FindRecentStoringBySender(db *gorm.DB, waSender string, window time.Duration) (int, string, bool, bool) {
	if db == nil || strings.TrimSpace(waSender) == "" {
		return 0, "", false, false
	}
	var row struct {
		ID    int    `gorm:"column:id"`
		Nopol string `gorm:"column:nopol"`
		Nobak string `gorm:"column:nobak"`
		Maps  string `gorm:"column:maps"`
	}
	cutoff := time.Now().Add(-window)
	err := db.Table("storing_autowa").
		Select("id, COALESCE(nopol, '') AS nopol, COALESCE(nobak, '') AS nobak, COALESCE(maps, '') AS maps").
		Where("wa_sender = ? AND created >= ?", waSender, cutoff).
		Order("id DESC").
		Limit(1).
		Scan(&row).Error
	if err != nil || row.ID <= 0 {
		return 0, "", false, false
	}
	label := row.Nopol
	if label == "" && row.Nobak != "" {
		label = "No Bak: " + row.Nobak
	}
	hasMaps := strings.TrimSpace(row.Maps) != ""
	return row.ID, label, hasMaps, true
}

// FindDuplicateStoring mengecek apakah sudah ada laporan dengan nopol atau nobak yang sama di storing_autowa dalam rentang window terakhir.
func FindDuplicateStoring(db *gorm.DB, nopol, nobak string, window time.Duration) (int, string, string, time.Time, bool) {
	compactNopol := strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(nopol)), " ", "")
	compactNobak := strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(nobak)), " ", "")
	if db == nil || (compactNopol == "" && compactNobak == "") {
		return 0, "", "", time.Time{}, false
	}

	var conds []string
	var args []interface{}
	if compactNopol != "" {
		conds = append(conds, "REPLACE(UPPER(COALESCE(nopol, '')), ' ', '') = ?")
		args = append(args, compactNopol)
	}
	if compactNobak != "" {
		conds = append(conds, "REPLACE(UPPER(COALESCE(nobak, '')), ' ', '') = ?")
		args = append(args, compactNobak)
	}

	cutoff := time.Now().Add(-window)
	query := fmt.Sprintf("(%s) AND created >= ?", strings.Join(conds, " OR "))
	args = append(args, cutoff)

	var row struct {
		ID      int       `gorm:"column:id"`
		Nopol   string    `gorm:"column:nopol"`
		Nobak   string    `gorm:"column:nobak"`
		Created time.Time `gorm:"column:created"`
	}
	err := db.Table("storing_autowa").
		Select("id, COALESCE(nopol, '') AS nopol, COALESCE(nobak, '') AS nobak, created").
		Where(query, args...).
		Order("id DESC").
		Limit(1).
		Scan(&row).Error
	if err != nil || row.ID <= 0 {
		return 0, "", "", time.Time{}, false
	}

	if compactNopol != "" && strings.ReplaceAll(strings.ToUpper(row.Nopol), " ", "") == compactNopol {
		return row.ID, "Nopol", row.Nopol, row.Created, true
	}
	return row.ID, "No Bak", row.Nobak, row.Created, true
}

// FormatStoringDuplicate memformat pesan balasan ketika terdeteksi laporan nopol/nobak yang sama dalam 1 jam terakhir.
func FormatStoringDuplicate(kind, value string, createdAt time.Time) string {
	jam := createdAt.In(time.Local).Format("15:04")
	tag := value
	if kind == "No Bak" {
		tag = "No Bak: " + value
	}
	return fmt.Sprintf("⚠️ *Laporan storing duplikat [%s]*\n==============================\nSudah ada laporan yang sama untuk %s *%s* pada jam *%s*.\n\nData tidak disimpan ulang.", tag, kind, value, jam)
}

// SaveStoringReport menyimpan hasil parse storing ke tabel storing_autowa.
func SaveStoringReport(db *gorm.DB, report *StoringReport) error {
	if db == nil {
		return fmt.Errorf("database tidak terhubung")
	}
	return db.Create(report).Error
}

// UpdateStoringMaps memperbarui kolom maps pada baris storing_autowa hanya jika kolom maps masih kosong.
// Mengembalikan true jika baris ter-update, atau false jika maps sudah terisi sebelumnya.
func UpdateStoringMaps(db *gorm.DB, recordID int, mapsURL string) (bool, error) {
	if db == nil {
		return false, fmt.Errorf("database tidak terhubung")
	}
	if recordID <= 0 {
		return false, fmt.Errorf("id record storing tidak valid")
	}
	res := db.Table("storing_autowa").
		Where("id = ? AND (maps IS NULL OR TRIM(maps) = '')", recordID).
		Update("maps", truncateRunes(strings.TrimSpace(mapsURL), 255))
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// FormatStoringResult memformat balasan WhatsApp sesuai hasil validasi dan penyimpanan.
func FormatStoringResult(res StoringParseResult, saveErr error) string {
	if len(res.MissingFields) > 0 {
		unitTag := ""
		if res.Report.Nopol != "" {
			unitTag = fmt.Sprintf(" [%s]", res.Report.Nopol)
		} else if res.Report.Nobak != "" {
			unitTag = fmt.Sprintf(" [No Bak: %s]", res.Report.Nobak)
		}
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("⚠️ *Data storing terindikasi tidak lengkap%s*\n", unitTag))
		sb.WriteString("==============================\n")
		sb.WriteString("Kolom wajib yang belum terbaca:\n")
		for _, f := range res.MissingFields {
			sb.WriteString(fmt.Sprintf("• %s\n", f))
		}
		sb.WriteString("\nMohon lengkapi data di atas dan kirim ulang.")
		return sb.String()
	}

	if saveErr != nil {
		return fmt.Sprintf("❌ *Gagal menyimpan data storing*\n%v", saveErr)
	}

	r := res.Report
	tglStr := "-"
	if r.Tgl != nil {
		tglStr = r.Tgl.Format("02/01/2006")
	}

	var sb strings.Builder
	sb.WriteString("✅ *Data storing diterima*\n")
	sb.WriteString("==============================\n")
	sb.WriteString(fmt.Sprintf("📅 Tgl: %s\n", tglStr))
	if r.Unit != "" && r.Nopol != "" {
		sb.WriteString(fmt.Sprintf("🚛 Unit: %s | Nopol: %s\n", r.Unit, r.Nopol))
	} else if r.Nopol != "" {
		sb.WriteString(fmt.Sprintf("🚛 Nopol: %s\n", r.Nopol))
	} else if r.Unit != "" {
		sb.WriteString(fmt.Sprintf("🚛 Unit: %s\n", r.Unit))
	}
	if r.Nobak != "" {
		sb.WriteString(fmt.Sprintf("🔢 No Bak: %s\n", r.Nobak))
	}
	if r.Odometer != "" {
		sb.WriteString(fmt.Sprintf("⏱️ Odometer: %s\n", r.Odometer))
	}
	if r.Nama != "" {
		sb.WriteString(fmt.Sprintf("👤 Sopir: %s (%s)\n", r.Nama, r.Hp))
	} else {
		sb.WriteString(fmt.Sprintf("📞 No HP: %s\n", r.Hp))
	}
	if r.Planner != "" {
		sb.WriteString(fmt.Sprintf("📋 Planner: %s\n", r.Planner))
	}
	if r.Muatan != "" {
		sb.WriteString(fmt.Sprintf("📦 Muatan: %s\n", r.Muatan))
	}
	if r.Kendala != "" {
		sb.WriteString(fmt.Sprintf("🔧 Kendala: %s\n", r.Kendala))
	}
	if r.Kebutuhan != "" {
		sb.WriteString(fmt.Sprintf("🛠️ Kebutuhan: %s\n", r.Kebutuhan))
	}
	if r.Lokasi != "" {
		sb.WriteString(fmt.Sprintf("📍 Lokasi: %s\n", r.Lokasi))
	}
	if r.Maps != "" {
		sb.WriteString(fmt.Sprintf("🗺️ Maps: %s\n", r.Maps))
	}
	sb.WriteString(fmt.Sprintf("📷 Foto: %s", r.Foto))
	if r.WaSender != "" {
		sb.WriteString(fmt.Sprintf("\n📨 Sender: %s", r.WaSender))
	}

	return sb.String()
}

type storingTrackEntry struct {
	RecordID    int
	Label       string
	MapsUpdated bool
	CreatedAt   time.Time
}

type pendingStoringLocation struct {
	MapsURL   string
	CreatedAt time.Time
}

func storingSenderMapKey(chatJID types.JID, senderKey string) string {
	return chatJID.String() + "|" + senderKey
}

func storingUnitLabel(r StoringReport) string {
	if r.Nopol != "" {
		return r.Nopol
	}
	if r.Nobak != "" {
		return "No Bak: " + r.Nobak
	}
	return ""
}

func (b *WhatsAppBot) findStoringTrackEntry(chatJID types.JID, senderKey, quotedMsgID string) *storingTrackEntry {
	if quotedMsgID != "" {
		if raw, ok := b.storingMsgMap.Load(quotedMsgID); ok {
			if e, ok := raw.(*storingTrackEntry); ok && time.Since(e.CreatedAt) <= 2*time.Hour {
				return e
			}
		}
	}
	sKey := storingSenderMapKey(chatJID, senderKey)
	if raw, ok := b.storingSenderMap.Load(sKey); ok {
		if e, ok := raw.(*storingTrackEntry); ok && time.Since(e.CreatedAt) <= 30*time.Minute {
			return e
		}
	}
	waSender := NormalizeWaSender(senderKey)
	if id, label, hasMaps, found := FindRecentStoringBySender(b.dbCsv, waSender, 30*time.Minute); found {
		entry := &storingTrackEntry{
			RecordID:    id,
			Label:       label,
			MapsUpdated: hasMaps,
			CreatedAt:   time.Now(),
		}
		b.storingSenderMap.Store(sKey, entry)
		return entry
	}
	return nil
}

// handleStoringReport memproses pesan laporan mobil storing yang masuk dari WhatsApp.
func (b *WhatsAppBot) handleStoringReport(chatJID types.JID, msgID, senderKey, body string, hasPhoto bool, waTimestamp *time.Time) (string, *storingTrackEntry) {
	if b.dbCsv == nil {
		return "❌ Database tidak terhubung.", nil
	}

	targetGroup := GetTargetStoringGroup(b.dbCsv)
	isPrivate := chatJID.Server != types.GroupServer
	if !isPrivate && targetGroup != "" && chatJID.String() != targetGroup {
		fmt.Printf("[WhatsApp Storing] Laporan diabaikan karena bukan dari grup storing resmi (Chat: %s, Target: %s)\n",
			chatJID.String(), targetGroup)
		return "", nil
	}

	res := ParseStoringWA(body, hasPhoto, waTimestamp)
	if len(res.MissingFields) > 0 {
		return b.storingReplyIfAllowed(FormatStoringResult(res, nil)), nil
	}
	if res.Report.Nopol != "" || res.Report.Nobak != "" {
		if dupID, dupKind, dupVal, dupCreated, isDup := FindDuplicateStoring(b.dbCsv, res.Report.Nopol, res.Report.Nobak, 1*time.Hour); isDup {
			fmt.Printf("[WhatsApp Storing] Duplikat %s %s ditolak (sudah ada ID %d pada %s)\n",
				dupKind, dupVal, dupID, dupCreated.Format("15:04:05"))
			return b.storingReplyIfAllowed(FormatStoringDuplicate(dupKind, dupVal, dupCreated)), nil
		}
	}
	res.Report.WaSender = NormalizeWaSender(senderKey)

	// Jika pengirim sebelumnya baru mengirim Share Location terlebih dahulu, pasangkan ke laporan ini
	sKey := storingSenderMapKey(chatJID, senderKey)
	if res.Report.Maps == "" {
		if rawPending, ok := b.pendingStoringLocMap.LoadAndDelete(sKey); ok {
			if pending, ok := rawPending.(pendingStoringLocation); ok && time.Since(pending.CreatedAt) <= 15*time.Minute {
				res.Report.Maps = truncateRunes(pending.MapsURL, 255)
			}
		}
	}

	err := SaveStoringReport(b.dbCsv, &res.Report)
	if err != nil {
		fmt.Printf("[WhatsApp Storing] Gagal simpan ke storing_autowa: %v\n", err)
		return b.storingReplyIfAllowed(FormatStoringResult(res, err)), nil
	}

	fmt.Printf("[Storing Report] ID: %d | Nopol: %s | Unit: %s | Lokasi: %s | Maps: %s | Foto: %s\n",
		res.Report.ID, res.Report.Nopol, res.Report.Unit, res.Report.Lokasi, res.Report.Maps, res.Report.Foto)

	entry := &storingTrackEntry{
		RecordID:    res.Report.ID,
		Label:       storingUnitLabel(res.Report),
		MapsUpdated: res.Report.Maps != "",
		CreatedAt:   time.Now(),
	}
	b.storingSenderMap.Store(sKey, entry)
	if msgID != "" {
		b.storingMsgMap.Store(msgID, entry)
	}

	reply := b.storingReplyIfAllowed(FormatStoringResult(res, nil))
	// Jika laporan berasal dari WA pribadi & berhasil disimpan, kirimkan juga konfirmasinya ke grup storing resmi
	if isPrivate && reply != "" {
		if targetGroup == "" {
			fmt.Printf("[WhatsApp Storing] Laporan pribadi ID %d tidak diteruskan karena wa_storing_group_id kosong di wa_config\n", res.Report.ID)
		} else if groupJID, parseErr := types.ParseJID(targetGroup); parseErr == nil {
			groupReplyID := b.replyTextWithID(groupJID, reply)
			if groupReplyID != "" {
				b.storingMsgMap.Store(groupReplyID, entry)
				fmt.Printf("[WhatsApp Storing] Konfirmasi laporan pribadi ID %d diteruskan ke grup %s (msgID=%s)\n", res.Report.ID, targetGroup, groupReplyID)
			} else {
				fmt.Printf("[WhatsApp Storing] Gagal meneruskan konfirmasi laporan pribadi ID %d ke grup %s (replyTextWithID kosong)\n", res.Report.ID, targetGroup)
			}
		} else {
			fmt.Printf("[WhatsApp Storing] Gagal parse JID grup storing %q: %v\n", targetGroup, parseErr)
		}
	}

	return reply, entry
}

// handleStoringLocation memproses Share Location / Share Live Location susulan untuk melengkapi kolom maps di storing_autowa jika masih kosong.
func (b *WhatsAppBot) handleStoringLocation(chatJID types.JID, senderKey, quotedMsgID, mapsURL string) string {
	if b.dbCsv == nil || strings.TrimSpace(mapsURL) == "" {
		return ""
	}

	targetGroup := GetTargetStoringGroup(b.dbCsv)
	isPrivate := chatJID.Server != types.GroupServer
	if !isPrivate && targetGroup != "" && chatJID.String() != targetGroup {
		return ""
	}

	entry := b.findStoringTrackEntry(chatJID, senderKey, quotedMsgID)
	sKey := storingSenderMapKey(chatJID, senderKey)

	// Jika belum ada laporan storing yang cocok:
	// hanya simpan posisi pertama sebagai pending jika berada di grup storing resmi.
	if entry == nil {
		if targetGroup != "" && chatJID.String() == targetGroup {
			if rawPending, ok := b.pendingStoringLocMap.Load(sKey); ok {
				if pending, ok := rawPending.(pendingStoringLocation); ok && time.Since(pending.CreatedAt) <= 15*time.Minute {
					return ""
				}
			}
			b.pendingStoringLocMap.Store(sKey, pendingStoringLocation{
				MapsURL:   truncateRunes(mapsURL, 255),
				CreatedAt: time.Now(),
			})
		}
		return ""
	}

	// Hanya isi kolom maps jika masih kosong; jika sudah terisi (termasuk update live location berikutnya), abaikan tanpa respon.
	if entry.MapsUpdated {
		return ""
	}
	updated, err := UpdateStoringMaps(b.dbCsv, entry.RecordID, mapsURL)
	if err != nil {
		fmt.Printf("[WhatsApp Storing] Gagal update maps ID %d: %v\n", entry.RecordID, err)
		return ""
	}
	entry.MapsUpdated = true
	if !updated {
		return ""
	}
	fmt.Printf("[Storing Maps] ID: %d (%s) -> %s\n", entry.RecordID, entry.Label, mapsURL)

	tag := ""
	if entry.Label != "" {
		tag = fmt.Sprintf(" [%s]", entry.Label)
	}
	waSender := NormalizeWaSender(senderKey)
	msg := fmt.Sprintf("📍 *Lokasi Maps diterima%s*\n🔗 %s", tag, mapsURL)
	if waSender != "" {
		msg += fmt.Sprintf("\n📨 Sender: %s", waSender)
	}
	reply := b.storingReplyIfAllowed(msg)
	if isPrivate && reply != "" && targetGroup != "" {
		if groupJID, parseErr := types.ParseJID(targetGroup); parseErr == nil {
			b.replyTextWithID(groupJID, reply)
			fmt.Printf("[WhatsApp Storing] Lokasi Maps pribadi ID %d diteruskan ke grup %s\n", entry.RecordID, targetGroup)
		} else {
			fmt.Printf("[WhatsApp Storing] Gagal parse JID grup storing %q: %v\n", targetGroup, parseErr)
		}
	}
	return reply
}
