package service

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"asm/models"

	"github.com/xuri/excelize/v2"
)

var (
	statusColumns = []string{
		"2.BlmMulai⚠",
		"3.BlmMulai📋",
		"4.Kerja⚠",
		"5.Kerja✓",
		"6.Selesai⚠",
		"7.Selesai✓",
	}
	invalidSheetCharsRe = regexp.MustCompile(`[\\/?*\[\]:]`)
)

type leaderSheetGroup struct {
	Site     string
	Leader   string
	Kategori string
	Rows     []models.PerformanceMekanikExportRow
}

func sanitizeSheetName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = "Tanpa Leader"
	}
	s = invalidSheetCharsRe.ReplaceAllString(s, " ")
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		s = "Sheet"
	}
	return truncateRunes(s, 31)
}

func truncateRunes(s string, maxLen int) string {
	if utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	runes := []rune(s)
	return strings.TrimSpace(string(runes[:maxLen]))
}

func uniqueSheetName(base string, used map[string]bool) string {
	candidate := sanitizeSheetName(base)
	key := strings.ToLower(candidate)
	if !used[key] {
		used[key] = true
		return candidate
	}
	for i := 2; i < 1000; i++ {
		suffix := fmt.Sprintf(" %d", i)
		c := truncateRunes(candidate, 31-len(suffix)) + suffix
		k := strings.ToLower(c)
		if !used[k] {
			used[k] = true
			return c
		}
	}
	return candidate
}

func quoteSheetName(name string) string {
	escaped := strings.ReplaceAll(name, "'", "''")
	return "'" + escaped + "'"
}

func buildPerformanceMekanikExcel(rows []models.PerformanceMekanikExportRow, tglAwal, tglAkhir, area string) ([]byte, string, error) {
	return buildPerformanceMekanikExcelWithMode(rows, tglAwal, tglAkhir, area, "")
}

func buildPerformanceMekanikExcelWithMode(rows []models.PerformanceMekanikExportRow, tglAwal, tglAkhir, area, mode string) ([]byte, string, error) {
	isPrior := strings.EqualFold(strings.TrimSpace(mode), "prior")
	if isPrior {
		filtered := make([]models.PerformanceMekanikExportRow, 0, len(rows))
		for _, r := range rows {
			if (r.NoteMekanik == "6.Selesai⚠" || r.NoteMekanik == "7.Selesai✓") &&
				!strings.EqualFold(strings.TrimSpace(r.Purpose), "Storing") {
				filtered = append(filtered, r)
			}
		}
		sort.SliceStable(filtered, func(i, j int) bool {
			a, b := filtered[i], filtered[j]
			if si, sj := strings.ToLower(a.Site), strings.ToLower(b.Site); si != sj {
				return si < sj
			}
			if a.NoteMekanik != b.NoteMekanik {
				return a.NoteMekanik < b.NoteMekanik
			}
			if ji, jj := strings.ToLower(a.JnsBengkel), strings.ToLower(b.JnsBengkel); ji != jj {
				return ji < jj
			}
			if li, lj := strings.ToLower(a.Leader), strings.ToLower(b.Leader); li != lj {
				return li < lj
			}
			if mi, mj := strings.ToLower(a.Mekanik), strings.ToLower(b.Mekanik); mi != mj {
				return mi < mj
			}
			return a.MulaiRaw > b.MulaiRaw
		})
		rows = filtered
	}
	if len(rows) == 0 {
		return nil, "", fmt.Errorf("tidak ada data pekerjaan untuk diexport")
	}

	// Hitung berapa site berbeda per nama leader (untuk menentukan apakah perlu prefix site di nama sheet)
	leaderSites := make(map[string]map[string]bool)
	for _, r := range rows {
		lk := strings.ToLower(strings.TrimSpace(r.Leader))
		if leaderSites[lk] == nil {
			leaderSites[lk] = make(map[string]bool)
		}
		leaderSites[lk][strings.TrimSpace(r.Site)] = true
	}

	// Group rows per (site, leader) menjaga urutan site/leader
	groupMap := make(map[string]*leaderSheetGroup)
	groupOrder := make([]string, 0)
	for _, r := range rows {
		site := strings.TrimSpace(r.Site)
		if site == "" {
			site = "-"
		}
		leader := strings.TrimSpace(r.Leader)
		if leader == "" {
			leader = "Tanpa Leader"
		}
		gk := strings.ToLower(site) + "||" + strings.ToLower(leader)
		g, exists := groupMap[gk]
		if !exists {
			g = &leaderSheetGroup{Site: site, Leader: leader}
			groupMap[gk] = g
			groupOrder = append(groupOrder, gk)
		}
		g.Rows = append(g.Rows, r)
	}

	groups := make([]*leaderSheetGroup, 0, len(groupOrder))
	for _, gk := range groupOrder {
		g := groupMap[gk]
		katSet := make(map[string]bool)
		for _, r := range g.Rows {
			k := strings.TrimSpace(r.JnsBengkel)
			if k != "" {
				katSet[k] = true
			}
		}
		kats := make([]string, 0, len(katSet))
		for k := range katSet {
			kats = append(kats, k)
		}
		sort.Strings(kats)
		if len(kats) > 0 {
			g.Kategori = strings.Join(kats, ", ")
		} else {
			g.Kategori = "-"
		}
		groups = append(groups, g)
	}

	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	// Styles
	titleStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 13, Color: "FFFFFF", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"3C5F90"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 1},
	})
	subtitleStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9.5, Color: "1E3A5F", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D9E2F8"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 1},
	})
	kpiLabelStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 8.5, Color: "475569", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"F8FAFC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "bottom"},
		Border: []excelize.Border{
			{Type: "top", Color: "CBD5E1", Style: 1},
			{Type: "left", Color: "CBD5E1", Style: 1},
			{Type: "right", Color: "CBD5E1", Style: 1},
		},
	})
	kpiValueIntStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 15, Color: "0F172A", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"F8FAFC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		NumFmt:    3, // #,##0
		Border: []excelize.Border{
			{Type: "bottom", Color: "3C5F90", Style: 2},
			{Type: "left", Color: "CBD5E1", Style: 1},
			{Type: "right", Color: "CBD5E1", Style: 1},
		},
	})
	kpiValuePctStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 15, Color: "0F172A", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"F8FAFC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		CustomNumFmt: stringPtr("0.0%"),
		Border: []excelize.Border{
			{Type: "bottom", Color: "3C5F90", Style: 2},
			{Type: "left", Color: "CBD5E1", Style: 1},
			{Type: "right", Color: "CBD5E1", Style: 1},
		},
	})
	sectionStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "3C5F90", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9.5, Color: "FFFFFF", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"3C5F90"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Border: []excelize.Border{
			{Type: "top", Color: "2C4A73", Style: 1},
			{Type: "bottom", Color: "2C4A73", Style: 1},
			{Type: "left", Color: "2C4A73", Style: 1},
			{Type: "right", Color: "2C4A73", Style: 1},
		},
	})
	headerLeftStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9.5, Color: "FFFFFF", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"3C5F90"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 1},
		Border: []excelize.Border{
			{Type: "top", Color: "2C4A73", Style: 1},
			{Type: "bottom", Color: "2C4A73", Style: 1},
			{Type: "left", Color: "2C4A73", Style: 1},
			{Type: "right", Color: "2C4A73", Style: 1},
		},
	})
	thinBottom := []excelize.Border{{Type: "bottom", Color: "E2E8F0", Style: 1}}
	totalBorder := []excelize.Border{
		{Type: "top", Color: "94A3B8", Style: 1},
		{Type: "bottom", Color: "3C5F90", Style: 2},
	}

	sumTextStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 9.5, Color: "1E293B", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 1},
		Border:    thinBottom,
	})
	sumNumStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 9.5, Color: "1E293B", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		NumFmt:    3,
		Border:    thinBottom,
	})
	sumPctStyle, _ := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true, Size: 9.5, Color: "1E293B", Family: "Calibri"},
		Alignment:    &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		CustomNumFmt: stringPtr("0.0%"),
		Border:       thinBottom,
	})
	totTextStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9.5, Color: "0F172A", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"ECECF4"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 1},
		Border:    totalBorder,
	})
	totNumStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9.5, Color: "0F172A", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"ECECF4"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		NumFmt:    3,
		Border:    totalBorder,
	})
	totPctStyle, _ := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true, Size: 9.5, Color: "0F172A", Family: "Calibri"},
		Fill:         excelize.Fill{Type: "pattern", Color: []string{"ECECF4"}, Pattern: 1},
		Alignment:    &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		CustomNumFmt: stringPtr("0.0%"),
		Border:       totalBorder,
	})

	detailLeftStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 9, Color: "1E293B", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", WrapText: true},
		Border:    thinBottom,
	})
	detailLeftAltStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 9, Color: "1E293B", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"F8FAFC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", WrapText: true},
		Border:    thinBottom,
	})
	detailCenterStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 9, Color: "1E293B", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBottom,
	})
	detailCenterAltStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 9, Color: "1E293B", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"F8FAFC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBottom,
	})

	makeStatusStyle := func(bg, fg string) int {
		st, _ := f.NewStyle(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Size: 9, Color: fg, Family: "Calibri"},
			Fill:      excelize.Fill{Type: "pattern", Color: []string{bg}, Pattern: 1},
			Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
			Border:    thinBottom,
		})
		return st
	}
	statusStyles := map[string]int{
		"7.Selesai✓":   makeStatusStyle("DCFCE7", "166534"),
		"6.Selesai⚠":   makeStatusStyle("FEE2E2", "991B1B"),
		"5.Kerja✓":     makeStatusStyle("DBEAFE", "1E40AF"),
		"4.Kerja⚠":     makeStatusStyle("FEF3C7", "92400E"),
		"3.BlmMulai📋": makeStatusStyle("F1F5F9", "334155"),
		"2.BlmMulai⚠":  makeStatusStyle("FFEDD5", "9A3412"),
	}

	usedSheetNames := make(map[string]bool)
	defaultSheet := f.GetSheetName(0)

	for _, g := range groups {
		baseName := g.Leader
		if len(leaderSites[strings.ToLower(g.Leader)]) > 1 {
			baseName = g.Site + " - " + g.Leader
		}
		sheetName := uniqueSheetName(baseName, usedSheetNames)
		if _, err := f.NewSheet(sheetName); err != nil {
			return nil, "", err
		}

		// Matikan gridlines
		showGrid := false
		_ = f.SetSheetView(sheetName, 0, &excelize.ViewOptions{ShowGridLines: &showGrid})

		// Lebar kolom & kolom akhir sesuai mode
		detailLastCol := "J"
		detailStatusCol := "H"
		widths := map[string]float64{
			"A": 2.5,
			"B": 21,
			"C": 14,
			"D": 15,
			"E": 17,
			"F": 17,
			"G": 17,
			"H": 14.5,
			"I": 30,
			"J": 28,
		}
		if isPrior {
			detailLastCol = "K"
			detailStatusCol = "I"
			widths = map[string]float64{
				"A": 2.5,
				"B": 21,
				"C": 14,
				"D": 15,
				"E": 17,
				"F": 17,
				"G": 11,
				"H": 11,
				"I": 14.5,
				"J": 30,
				"K": 28,
			}
		}
		for col, w := range widths {
			_ = f.SetColWidth(sheetName, col, col, w)
		}

		// Banner Title & Subtitle
		periodLabel := fmt.Sprintf("%s - %s", formatPeriodDate(tglAwal), formatPeriodDate(tglAkhir))
		_ = f.MergeCell(sheetName, "B2", detailLastCol+"2")
		_ = f.SetCellValue(sheetName, "B2", fmt.Sprintf("LAPORAN KINERJA MEKANIK [%s] - %s", periodLabel, g.Leader))
		_ = f.SetCellStyle(sheetName, "B2", detailLastCol+"2", titleStyle)
		_ = f.SetRowHeight(sheetName, 2, 28)

		_ = f.MergeCell(sheetName, "B3", detailLastCol+"3")
		_ = f.SetCellValue(sheetName, "B3", fmt.Sprintf("Cabang: %s  |  Kategori: %s", g.Site, g.Kategori))
		_ = f.SetCellStyle(sheetName, "B3", detailLastCol+"3", subtitleStyle)
		_ = f.SetRowHeight(sheetName, 3, 20)
		_ = f.SetRowHeight(sheetName, 4, 10)

		// Kumpulkan daftar unik mekanik (urut alfabet)
		mechSet := make(map[string]bool)
		mechanics := make([]string, 0)
		for _, r := range g.Rows {
			name := strings.TrimSpace(r.Mekanik)
			if name == "" {
				continue
			}
			k := strings.ToLower(name)
			if !mechSet[k] {
				mechSet[k] = true
				mechanics = append(mechanics, name)
			}
		}
		sort.Slice(mechanics, func(i, j int) bool {
			return strings.ToLower(mechanics[i]) < strings.ToLower(mechanics[j])
		})

		sumHeaderRow := 9
		sumFirstRow := 10
		sumLastRow := sumFirstRow + len(mechanics) - 1
		if len(mechanics) == 0 {
			sumLastRow = sumFirstRow
		}
		totalRow := sumLastRow + 1

		detailTitleRow := totalRow + 2
		detailHeaderRow := detailTitleRow + 1
		detailFirstRow := detailHeaderRow + 1
		detailLastRow := detailFirstRow + len(g.Rows) - 1
		if len(g.Rows) == 0 {
			detailLastRow = detailFirstRow
		}

		// Kolom status pada Ringkasan Kinerja Mekanik
		activeStatusCols := statusColumns
		if isPrior {
			activeStatusCols = []string{"6.Selesai⚠", "7.Selesai✓"}
		}
		lastStatusColIdx := 2 + len(activeStatusCols)
		lastStatusCol, _ := excelize.ColumnNumberToName(lastStatusColIdx)
		lateCol, _ := excelize.ColumnNumberToName(lastStatusColIdx - 1)
		onTimeCol, _ := excelize.ColumnNumberToName(lastStatusColIdx)
		totalCol, _ := excelize.ColumnNumberToName(lastStatusColIdx + 1)
		pctCol, _ := excelize.ColumnNumberToName(lastStatusColIdx + 2)

		// KPI Cards (Rows 5-6)
		kpiDefs := []struct {
			startCol, endCol string
			label            string
			formula          string
			valStyle         int
		}{
			{"B", "C", "Total Pekerjaan", fmt.Sprintf("%s%d", totalCol, totalRow), kpiValueIntStyle},
			{"D", "E", "Selesai Tepat Waktu", fmt.Sprintf("%s%d", onTimeCol, totalRow), kpiValueIntStyle},
			{"F", "G", "Selesai Terlambat", fmt.Sprintf("%s%d", lateCol, totalRow), kpiValueIntStyle},
			{"H", detailLastCol, "Tingkat Ketepatan Waktu", fmt.Sprintf("%s%d", pctCol, totalRow), kpiValuePctStyle},
		}
		_ = f.SetRowHeight(sheetName, 5, 18)
		_ = f.SetRowHeight(sheetName, 6, 26)
		for _, k := range kpiDefs {
			_ = f.MergeCell(sheetName, k.startCol+"5", k.endCol+"5")
			_ = f.MergeCell(sheetName, k.startCol+"6", k.endCol+"6")
			_ = f.SetCellValue(sheetName, k.startCol+"5", k.label)
			_ = f.SetCellFormula(sheetName, k.startCol+"6", "="+k.formula)
			_ = f.SetCellStyle(sheetName, k.startCol+"5", k.endCol+"5", kpiLabelStyle)
			_ = f.SetCellStyle(sheetName, k.startCol+"6", k.endCol+"6", k.valStyle)
		}
		_ = f.SetRowHeight(sheetName, 7, 10)

		// Ringkasan Kinerja Mekanik
		_ = f.SetCellValue(sheetName, "B8", "RINGKASAN KINERJA MEKANIK")
		_ = f.SetCellStyle(sheetName, "B8", pctCol+"8", sectionStyle)
		_ = f.SetRowHeight(sheetName, 8, 20)

		_ = f.SetCellValue(sheetName, fmt.Sprintf("B%d", sumHeaderRow), "Nama Mekanik")
		_ = f.SetCellStyle(sheetName, fmt.Sprintf("B%d", sumHeaderRow), fmt.Sprintf("B%d", sumHeaderRow), headerLeftStyle)
		for i, sc := range activeStatusCols {
			col, _ := excelize.ColumnNumberToName(3 + i)
			cell := fmt.Sprintf("%s%d", col, sumHeaderRow)
			_ = f.SetCellValue(sheetName, cell, sc)
			_ = f.SetCellStyle(sheetName, cell, cell, headerStyle)
		}
		_ = f.SetCellValue(sheetName, fmt.Sprintf("%s%d", totalCol, sumHeaderRow), "Total")
		_ = f.SetCellStyle(sheetName, fmt.Sprintf("%s%d", totalCol, sumHeaderRow), fmt.Sprintf("%s%d", totalCol, sumHeaderRow), headerStyle)
		_ = f.SetCellValue(sheetName, fmt.Sprintf("%s%d", pctCol, sumHeaderRow), "% Tepat Waktu")
		_ = f.SetCellStyle(sheetName, fmt.Sprintf("%s%d", pctCol, sumHeaderRow), fmt.Sprintf("%s%d", pctCol, sumHeaderRow), headerStyle)
		_ = f.SetRowHeight(sheetName, sumHeaderRow, 22)

		// Rows per mekanik
		for idx, mech := range mechanics {
			r := sumFirstRow + idx
			_ = f.SetCellValue(sheetName, fmt.Sprintf("B%d", r), mech)
			_ = f.SetCellStyle(sheetName, fmt.Sprintf("B%d", r), fmt.Sprintf("B%d", r), sumTextStyle)
			for i := range activeStatusCols {
				col, _ := excelize.ColumnNumberToName(3 + i)
				formula := fmt.Sprintf(`COUNTIFS($B$%d:$B$%d,$B%d,$%s$%d:$%s$%d,%s$%d)`,
					detailFirstRow, detailLastRow, r,
					detailStatusCol, detailFirstRow, detailStatusCol, detailLastRow, col, sumHeaderRow,
				)
				cell := fmt.Sprintf("%s%d", col, r)
				_ = f.SetCellFormula(sheetName, cell, formula)
				_ = f.SetCellStyle(sheetName, cell, cell, sumNumStyle)
			}
			_ = f.SetCellFormula(sheetName, fmt.Sprintf("%s%d", totalCol, r), fmt.Sprintf("SUM(C%d:%s%d)", r, lastStatusCol, r))
			_ = f.SetCellStyle(sheetName, fmt.Sprintf("%s%d", totalCol, r), fmt.Sprintf("%s%d", totalCol, r), sumNumStyle)
			// Rumus disepakati: 7.Selesai✓ / (6.Selesai⚠ + 7.Selesai✓)
			_ = f.SetCellFormula(sheetName, fmt.Sprintf("%s%d", pctCol, r), fmt.Sprintf("IFERROR(%s%d/(%s%d+%s%d),0)", onTimeCol, r, lateCol, r, onTimeCol, r))
			_ = f.SetCellStyle(sheetName, fmt.Sprintf("%s%d", pctCol, r), fmt.Sprintf("%s%d", pctCol, r), sumPctStyle)
			_ = f.SetRowHeight(sheetName, r, 19)
		}

		// Total Row
		_ = f.SetCellValue(sheetName, fmt.Sprintf("B%d", totalRow), "Total")
		_ = f.SetCellStyle(sheetName, fmt.Sprintf("B%d", totalRow), fmt.Sprintf("B%d", totalRow), totTextStyle)
		for i := 0; i < len(activeStatusCols)+1; i++ {
			col, _ := excelize.ColumnNumberToName(3 + i)
			cell := fmt.Sprintf("%s%d", col, totalRow)
			_ = f.SetCellFormula(sheetName, cell, fmt.Sprintf("SUM(%s%d:%s%d)", col, sumFirstRow, col, sumLastRow))
			_ = f.SetCellStyle(sheetName, cell, cell, totNumStyle)
		}
		_ = f.SetCellFormula(sheetName, fmt.Sprintf("%s%d", pctCol, totalRow), fmt.Sprintf("IFERROR(%s%d/(%s%d+%s%d),0)", onTimeCol, totalRow, lateCol, totalRow, onTimeCol, totalRow))
		_ = f.SetCellStyle(sheetName, fmt.Sprintf("%s%d", pctCol, totalRow), fmt.Sprintf("%s%d", pctCol, totalRow), totPctStyle)
		_ = f.SetRowHeight(sheetName, totalRow, 21)
		_ = f.SetRowHeight(sheetName, totalRow+1, 10)

		// Log Detail Pekerjaan Mekanik
		_ = f.SetCellValue(sheetName, fmt.Sprintf("B%d", detailTitleRow), "LOG DETAIL PEKERJAAN MEKANIK")
		_ = f.SetCellStyle(sheetName, fmt.Sprintf("B%d", detailTitleRow), fmt.Sprintf("%s%d", detailLastCol, detailTitleRow), sectionStyle)
		_ = f.SetRowHeight(sheetName, detailTitleRow, 20)

		detailHeaders := []string{"Mekanik", "Purpose", "Nopol", "Mulai", "Tenggat Waktu", "Selesai", "Status", "Servis", "Catatan"}
		if isPrior {
			detailHeaders = []string{"Mekanik", "Purpose", "Nopol", "Mulai", "Selesai", "WktKrj", "Estimasi", "Status", "Servis", "Catatan"}
		}
		for i, h := range detailHeaders {
			col, _ := excelize.ColumnNumberToName(2 + i)
			cell := fmt.Sprintf("%s%d", col, detailHeaderRow)
			_ = f.SetCellValue(sheetName, cell, h)
			if i == 0 || i == len(detailHeaders)-2 || i == len(detailHeaders)-1 {
				_ = f.SetCellStyle(sheetName, cell, cell, headerLeftStyle)
			} else {
				_ = f.SetCellStyle(sheetName, cell, cell, headerStyle)
			}
		}
		_ = f.SetRowHeight(sheetName, detailHeaderRow, 22)

		for idx, item := range g.Rows {
			r := detailFirstRow + idx
			lStyle, cStyle := detailLeftStyle, detailCenterStyle
			if idx%2 == 1 {
				lStyle, cStyle = detailLeftAltStyle, detailCenterAltStyle
			}
			_ = f.SetCellValue(sheetName, fmt.Sprintf("B%d", r), item.Mekanik)
			_ = f.SetCellStyle(sheetName, fmt.Sprintf("B%d", r), fmt.Sprintf("B%d", r), lStyle)

			_ = f.SetCellValue(sheetName, fmt.Sprintf("C%d", r), item.Purpose)
			_ = f.SetCellStyle(sheetName, fmt.Sprintf("C%d", r), fmt.Sprintf("C%d", r), cStyle)

			_ = f.SetCellValue(sheetName, fmt.Sprintf("D%d", r), item.Nopol)
			_ = f.SetCellStyle(sheetName, fmt.Sprintf("D%d", r), fmt.Sprintf("D%d", r), cStyle)

			_ = f.SetCellValue(sheetName, fmt.Sprintf("E%d", r), item.Mulai)
			_ = f.SetCellStyle(sheetName, fmt.Sprintf("E%d", r), fmt.Sprintf("E%d", r), cStyle)

			if isPrior {
				_ = f.SetCellValue(sheetName, fmt.Sprintf("F%d", r), item.Selesai)
				_ = f.SetCellStyle(sheetName, fmt.Sprintf("F%d", r), fmt.Sprintf("F%d", r), cStyle)

				if item.WktKrj != nil {
					_ = f.SetCellValue(sheetName, fmt.Sprintf("G%d", r), *item.WktKrj)
				} else {
					_ = f.SetCellValue(sheetName, fmt.Sprintf("G%d", r), "")
				}
				_ = f.SetCellStyle(sheetName, fmt.Sprintf("G%d", r), fmt.Sprintf("G%d", r), cStyle)

				if item.Estimasi != nil {
					_ = f.SetCellValue(sheetName, fmt.Sprintf("H%d", r), *item.Estimasi)
				} else {
					_ = f.SetCellValue(sheetName, fmt.Sprintf("H%d", r), "")
				}
				_ = f.SetCellStyle(sheetName, fmt.Sprintf("H%d", r), fmt.Sprintf("H%d", r), cStyle)

				_ = f.SetCellValue(sheetName, fmt.Sprintf("I%d", r), item.NoteMekanik)
				if st, ok := statusStyles[item.NoteMekanik]; ok {
					_ = f.SetCellStyle(sheetName, fmt.Sprintf("I%d", r), fmt.Sprintf("I%d", r), st)
				} else {
					_ = f.SetCellStyle(sheetName, fmt.Sprintf("I%d", r), fmt.Sprintf("I%d", r), cStyle)
				}

				_ = f.SetCellValue(sheetName, fmt.Sprintf("J%d", r), item.Servis)
				_ = f.SetCellStyle(sheetName, fmt.Sprintf("J%d", r), fmt.Sprintf("J%d", r), lStyle)

				_ = f.SetCellValue(sheetName, fmt.Sprintf("K%d", r), item.Notes)
				_ = f.SetCellStyle(sheetName, fmt.Sprintf("K%d", r), fmt.Sprintf("K%d", r), lStyle)
			} else {
				_ = f.SetCellValue(sheetName, fmt.Sprintf("F%d", r), item.TenggatWkt)
				_ = f.SetCellStyle(sheetName, fmt.Sprintf("F%d", r), fmt.Sprintf("F%d", r), cStyle)

				_ = f.SetCellValue(sheetName, fmt.Sprintf("G%d", r), item.Selesai)
				_ = f.SetCellStyle(sheetName, fmt.Sprintf("G%d", r), fmt.Sprintf("G%d", r), cStyle)

				_ = f.SetCellValue(sheetName, fmt.Sprintf("H%d", r), item.NoteMekanik)
				if st, ok := statusStyles[item.NoteMekanik]; ok {
					_ = f.SetCellStyle(sheetName, fmt.Sprintf("H%d", r), fmt.Sprintf("H%d", r), st)
				} else {
					_ = f.SetCellStyle(sheetName, fmt.Sprintf("H%d", r), fmt.Sprintf("H%d", r), cStyle)
				}

				_ = f.SetCellValue(sheetName, fmt.Sprintf("I%d", r), item.Servis)
				_ = f.SetCellStyle(sheetName, fmt.Sprintf("I%d", r), fmt.Sprintf("I%d", r), lStyle)

				_ = f.SetCellValue(sheetName, fmt.Sprintf("J%d", r), item.Notes)
				_ = f.SetCellStyle(sheetName, fmt.Sprintf("J%d", r), fmt.Sprintf("J%d", r), lStyle)
			}

			_ = f.SetRowHeight(sheetName, r, 20)
		}

		// Print / Page Setup: Fit All Columns on 1 Page (Landscape A4)
		fitToPage := true
		_ = f.SetSheetProps(sheetName, &excelize.SheetPropsOptions{
			FitToPage: &fitToPage,
		})
		orientation := "landscape"
		paperA4 := 9
		fitWidth := 1
		fitHeight := 0
		_ = f.SetPageLayout(sheetName, &excelize.PageLayoutOptions{
			Size:        &paperA4,
			Orientation: &orientation,
			FitToWidth:  &fitWidth,
			FitToHeight: &fitHeight,
		})
		marginLR := 0.25
		marginTB := 0.35
		marginHF := 0.2
		centerH := true
		_ = f.SetPageMargins(sheetName, &excelize.PageLayoutMarginsOptions{
			Left:         &marginLR,
			Right:        &marginLR,
			Top:          &marginTB,
			Bottom:       &marginTB,
			Header:       &marginHF,
			Footer:       &marginHF,
			Horizontally: &centerH,
		})
		_ = f.SetDefinedName(&excelize.DefinedName{
			Name:     "_xlnm.Print_Area",
			RefersTo: fmt.Sprintf("%s!$B$2:$%s$%d", quoteSheetName(sheetName), detailLastCol, detailLastRow),
			Scope:    sheetName,
		})
	}

	if defaultSheet != "" && len(groups) > 0 {
		_ = f.DeleteSheet(defaultSheet)
	}
	f.SetActiveSheet(0)

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, "", err
	}

	areaSuffix := ""
	trimmedArea := strings.TrimSpace(area)
	if trimmedArea != "" && !strings.EqualFold(trimmedArea, "ALL") {
		safeArea := regexp.MustCompile(`[^a-zA-Z0-9_-]`).ReplaceAllString(trimmedArea, "_")
		areaSuffix = "_" + safeArea
	}
	modeSuffix := ""
	if isPrior {
		modeSuffix = "_Prior"
	}
	filename := fmt.Sprintf("Performance_Mekanik%s%s_%s_sd_%s.xlsx", modeSuffix, areaSuffix, tglAwal, tglAkhir)
	return buf.Bytes(), filename, nil
}

func stringPtr(s string) *string {
	return &s
}

func formatPeriodDate(dateStr string) string {
	s := strings.TrimSpace(dateStr)
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return t.Format("02 Jan 2006")
		}
	}
	return s
}
