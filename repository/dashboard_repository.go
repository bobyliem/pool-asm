package repository

import (
	"asm/models"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

type CsvDashboardRepository interface {
	GetVisitorSummary() (*models.DashboardVisitorSummary, error)
	GetAreas() ([]string, error)
	GetCategoryDashboardData(area string) (*models.CsvDashboardDataResponse, error)
	GetMechanicSiteCards(tglAwal, tglAkhir string) ([]models.CsvMechanicSiteCard, error)
	GetMechanicSiteDetail(site, tglAwal, tglAkhir string) ([]models.CsvMechanicSiteDetailItem, error)
	GetMechanicSiteJobs(site, mekanik, tglAwal, tglAkhir string) ([]models.MekanikProgressItem, error)
}

type csvDashboardRepository struct {
	db   *gorm.DB
	dbHo *gorm.DB
}

func NewCsvDashboardRepository(db *gorm.DB, dbHo *gorm.DB) CsvDashboardRepository {
	return &csvDashboardRepository{db: db, dbHo: dbHo}
}

func (r *csvDashboardRepository) GetVisitorSummary() (*models.DashboardVisitorSummary, error) {
	summary := &models.DashboardVisitorSummary{
		TotalUnitInPool:   0,
		PreviousPoolUnit:  0,
		Masuk:             0,
		Keluar:            0,
		StatusBreakdown:   make(map[string]models.StatusDetail),
		VehicleByType:     []models.CategoryCount{},
		VehicleByCategory: []models.CategoryCount{},
	}
	return summary, nil
}

func (r *csvDashboardRepository) GetAreas() ([]string, error) {
	var areas []string
	query := "SELECT DISTINCT(site) FROM imp_service_order WHERE site IS NOT NULL AND site <> '' ORDER BY site"
	err := r.db.Raw(query).Scan(&areas).Error
	return areas, err
}

func (r *csvDashboardRepository) GetCategoryDashboardData(area string) (*models.CsvDashboardDataResponse, error) {
	areas, err := r.GetAreas()
	if err != nil {
		areas = []string{}
	}

	purposes := []string{"Perbaikan", "Asuransi", "Storing", "Standby", "Bongkar Muat", "Tunggu DO"}
	counts := make(map[string]int)
	categories := make(map[string][]models.CsvVisitorCategoryItem)
	stats := make(map[string]models.CsvCategoryStat)

	for _, p := range purposes {
		counts[p] = 0
		categories[p] = make([]models.CsvVisitorCategoryItem, 0)
		stats[p] = models.CsvCategoryStat{Purpose: p}
	}

	// Query Summary Stats (Last Day & Today per Kategori dari imp_visitor + override category SPK)
	queryStats := `
		SELECT purpose
			, SUM(last_in) AS last_in
			, SUM(last_out) AS last_out
			, SUM(last_idle) AS last_idle
			, SUM(today_in) AS today_in
			, SUM(today_out) AS today_out
			, SUM(today_idle) AS today_idle
		FROM(
			SELECT CASE
					WHEN v.purpose = 'Standby' AND wo.note = 'Selesai' THEN v.purpose
					ELSE IFNULL(wo.category, v.purpose)
				END AS purpose
				, CASE WHEN DATE(v.entrydate) <> CURDATE() THEN 1 ELSE 0 END AS last_in
				, CASE WHEN DATE(v.entrydate) <> CURDATE() AND LENGTH(v.exitdate) > 0 THEN 1 ELSE 0 END AS last_out
				, CASE WHEN DATE(v.entrydate) <> CURDATE() AND LENGTH(v.exitdate) = 0 THEN 1 ELSE 0 END AS last_idle
				, CASE WHEN DATE(v.entrydate) = CURDATE() THEN 1 ELSE 0 END AS today_in
				, CASE WHEN DATE(v.entrydate) = CURDATE() AND LENGTH(v.exitdate) > 0 THEN 1 ELSE 0 END AS today_out
				, CASE WHEN DATE(v.entrydate) = CURDATE() AND LENGTH(v.exitdate) = 0 THEN 1 ELSE 0 END AS today_idle
			FROM imp_visitor v
			LEFT JOIN(
				SELECT visitor_id
					, CASE
						WHEN SUM(IFNULL(progress, 0)) <> SUM(IFNULL(tkerja, 0)) THEN 'OnProgress'
						WHEN SUM(IFNULL(progress, 0)) = SUM(IFNULL(tkerja, 0)) THEN 'Selesai'
					END AS note
					, MAX(NULLIF(category, '')) AS category
				FROM(
					SELECT visitor_id
						, 1 AS tkerja
						, CASE WHEN LENGTH(IFNULL(completed_at, '')) = 0 THEN 0 ELSE 1 END AS progress
						, category
					FROM imp_service_order
				) AS so_dt
				GROUP BY visitor_id
			) AS wo ON v.visitor_id = wo.visitor_id
			WHERE (DATE(v.entrydate) = CURDATE() OR LENGTH(v.exitdate) = 0 OR DATE(v.exitdate) = CURDATE())
				AND (? = '' OR ? = 'ALL' OR ? = 'Semua Area' OR v.sitename = ?)
				AND v.purpose IN ('Perbaikan', 'Asuransi', 'Standby', 'Bongkar Muat', 'Tunggu DO')
		) AS dt
		GROUP BY purpose
	`
	var statItems []models.CsvCategoryStat
	if err := r.db.Raw(queryStats, area, area, area, area).Scan(&statItems).Error; err == nil {
		for _, s := range statItems {
			s.TotalIdle = s.LastIdle + s.TodayIdle
			stats[s.Purpose] = s
		}
	}

	query := `
		SELECT v.sitename, CONCAT(v.nopol, ' [', IFNULL(v.tipe, ''), ']') AS nopol, IFNULL(v.tipe, '') AS tipe, v.cust_code
			, DATE(v.entrydate)AS tgl_masuk, v.nopol AS no_pol
			, CASE
				WHEN v.driver = v.curr_driver THEN v.driver
				ELSE CONCAT('*', v.driver, ' -> ', v.curr_driver)
			END AS driver
			, v.category
			, DATE_FORMAT(v.entrydate, '%d-%b-%y %H:%i') AS tglmasuk
			, IFNULL(v.information, '') AS information
			, CASE 
				WHEN LENGTH(v.exitdate) > 0 AND v.purpose = 'Bongkar Muat' THEN
					CASE 
						WHEN LOWER(IFNULL(v.information,'')) LIKE '%bongkar%' OR LOWER(IFNULL(v.information,'')) LIKE '%bomgkar%' OR LOWER(IFNULL(v.information,'')) LIKE '%bonhkar%' THEN 'Selesai Bongkar'
						WHEN LOWER(IFNULL(v.information,'')) LIKE '%muat%' OR LOWER(IFNULL(v.information,'')) LIKE '%muqt%' THEN 'Selesai Muat'
						ELSE 'Selesai Bongkar Muat'
					END
				WHEN LENGTH(v.exitdate) > 0 THEN 'Selesai'
				ELSE IFNULL(wo.note, 'Antrian')
			END AS note
			, CASE 
				WHEN DATEDIFF(CURDATE(), DATE(v.entrydate)) > 0 AND LENGTH(v.exitdate) = 0 AND IFNULL(wo.note, '') <> 'Selesai' THEN CONCAT('[', DATEDIFF(CURDATE(), DATE(v.entrydate)), ' day/s late]')
				WHEN LENGTH(v.exitdate) > 0 AND v.purpose = 'Bongkar Muat' THEN
					CASE 
						WHEN LOWER(IFNULL(v.information,'')) LIKE '%bongkar%' OR LOWER(IFNULL(v.information,'')) LIKE '%bomgkar%' OR LOWER(IFNULL(v.information,'')) LIKE '%bonhkar%' THEN 'Selesai Bongkar'
						WHEN LOWER(IFNULL(v.information,'')) LIKE '%muat%' OR LOWER(IFNULL(v.information,'')) LIKE '%muqt%' THEN 'Selesai Muat'
						ELSE 'Selesai Bongkar Muat'
					END
				WHEN LENGTH(v.exitdate) > 0 THEN 'Selesai'
				ELSE IFNULL(wo.note, 'Antrian')
			END AS notelate
			, CASE WHEN LENGTH(v.exitdate) > 0 THEN '' ELSE IFNULL(wo.catt, '') END AS catt
			, DATE_FORMAT(v.exitdate, '%d-%b-%y %H:%i')AS exitdate
			, CASE
				WHEN v.purpose = 'Standby' AND wo.note = 'Selesai' THEN v.purpose
				ELSE IFNULL(wo.category, v.purpose)
			END AS purpose
			, CASE WHEN DATE(v.entrydate) <> CURDATE() THEN 1 ELSE 0 END AS is_not_today
		FROM imp_visitor v
		LEFT JOIN(
			SELECT visitor_id, MAX(last_notes) AS catt, SUM(IFNULL(completed_at,0)) AS krj, SUM(IFNULL(tkerja,0)) AS tkerja
				, CASE 
					WHEN SUM(IFNULL(progress, 0)) <> SUM(IFNULL(tkerja, 0)) THEN 'OnProgress'
					WHEN SUM(IFNULL(progress, 0)) = SUM(IFNULL(tkerja, 0)) THEN 'Selesai'
				END AS note
				, MAX(NULLIF(category, '')) AS category
			FROM(
				SELECT visitor_id, released_at, completed_at, 1 AS tkerja
					, CASE WHEN LENGTH(IFNULL(completed_at,'')) = 0 THEN 0 ELSE 1 END AS progress
					, last_notes
					, category
				FROM imp_service_order
			) AS dt
			GROUP BY visitor_id
		) AS wo ON v.visitor_id = wo.visitor_id
		WHERE (DATE(v.entrydate) = CURDATE() OR LENGTH(v.exitdate) = 0 OR DATE(v.exitdate) = CURDATE())
			AND (? = '' OR ? = 'ALL' OR ? = 'Semua Area' OR v.sitename = ?)
			AND v.purpose IN ('Perbaikan', 'Asuransi', 'Standby', 'Bongkar Muat', 'Tunggu DO')
		ORDER BY DATE(v.exitdate), wo.note, DATE(v.entrydate) ASC
	`

	var items []models.CsvVisitorCategoryItem
	if err := r.db.Raw(query, area, area, area, area).Scan(&items).Error; err != nil {
		return nil, err
	}

	for _, item := range items {
		p := item.Purpose
		counts[p]++
		categories[p] = append(categories[p], item)
	}

	// Query Khusus Kategori Storing: langsung dari workshop.service_orders (dbHo), fallback ke imp_service_order (dbCsv) jika dbHo nil
	var storingItems []models.CsvVisitorCategoryItem
	var storingErr error
	if r.dbHo != nil {
		queryStoringHo := `
			SELECT IFNULL(s.name, '-') AS sitename
				, IFNULL(v.plate_number, '-') AS nopol
				, IFNULL(v.plate_number, '-') AS no_pol
				, IFNULL(v.type_value, '') AS tipe
				, IFNULL(c.code, '-') AS cust_code
				, '-' AS driver
				, 'Storing' AS category
				, IFNULL(DATE_FORMAT(so.createdAt, '%d-%b-%y %H:%i'), '-') AS tglmasuk
				, IFNULL(DATE_FORMAT(so.createdAt, '%Y-%m-%d'), '') AS tgl_masuk
				, '' AS information
				, CASE
					WHEN so.status_value = 'Menunggu Release' OR so.status_value = 'Menunggu Penugasan' THEN 'Antrian'
					WHEN so.status_value = 'Dalam Pengerjaan' THEN 'OnProgress'
					WHEN so.status_value = 'Completed' THEN 'Selesai'
					ELSE ''
				END AS note
				, CASE
					WHEN so.completedAt IS NOT NULL THEN 'Selesai'
					WHEN DATE(so.createdAt) <> CURDATE() THEN CONCAT('[', DATEDIFF(CURDATE(), DATE(so.createdAt)), ' day/s late]')
					ELSE ''
				END AS notelate
				, IFNULL(note.notes, '') AS catt
				, DATE_FORMAT(so.completedAt, '%d-%b-%y %H:%i') AS exitdate
				, 'Storing' AS purpose
				, CASE WHEN DATE(so.createdAt) = CURDATE() THEN 0 ELSE 1 END AS is_not_today
			FROM workshop.service_orders so
			LEFT JOIN workshop.vehicles v ON so.vehicleId = v.id
			LEFT JOIN workshop.sites s ON so.siteId = s.id
			LEFT JOIN workshop.customers c ON so.customerId = c.id
			LEFT JOIN (
				SELECT a.serviceOrderId, MAX(a.notes) AS notes
				FROM (
					SELECT serviceOrderId, MAX(createdAt) AS tgl
					FROM workshop.service_order_notes
					GROUP BY serviceOrderId
				) AS dt
				LEFT JOIN workshop.service_order_notes a ON dt.serviceOrderId = a.serviceOrderId AND dt.tgl = a.createdAt
				GROUP BY a.serviceOrderId
			) AS note ON so.id = note.serviceOrderId
			WHERE 1
				AND so.category_value = 'Storing'
				AND (? = '' OR ? = 'ALL' OR ? = 'Semua Area' OR s.name = ?)
				AND so.deletedAt IS NULL
				AND ((
					so.status_value <> 'Canceled'
					AND (
						DATE(so.releasedAt) = CURDATE()
						OR (DATE(so.completedAt) IS NULL AND DATE(so.releasedAt) <= CURDATE())
						OR DATE(so.completedAt) = CURDATE()
					)
				) OR (
					so.status_value = 'Menunggu Release'
				))
			ORDER BY so.status_value DESC, so.createdAt DESC
		`
		storingErr = r.dbHo.Raw(queryStoringHo, area, area, area, area).Scan(&storingItems).Error
	} else {
		queryStoringCsv := `
			SELECT sitename, nopol, nopol AS no_pol, tipe, cust_code, driver, category
				, DATE_FORMAT(released_at_raw, '%d-%b-%y %H:%i') AS tglmasuk
				, DATE_FORMAT(released_at_raw, '%Y-%m-%d') AS tgl_masuk
				, '' AS information
				, CASE WHEN SUM(tkerja) <> SUM(fkerja) THEN 'OnProgress' ELSE 'Finished' END AS note
				, CASE 
					WHEN DATEDIFF(CURDATE(), DATE(released_at_raw)) > 0 AND LENGTH(IFNULL(exitdate_raw,'')) = 0 THEN CONCAT('[', DATEDIFF(CURDATE(), DATE(released_at_raw)), ' day/s late]')
					WHEN LENGTH(IFNULL(exitdate_raw,'')) > 0 THEN 'Selesai'
					ELSE IFNULL(MAX(last_notes), 'Antrian')
				END AS notelate
				, CASE 
					WHEN LENGTH(IFNULL(exitdate_raw,'')) > 0 THEN '' 
					ELSE IFNULL(MAX(last_notes), '') 
				END AS catt
				, DATE_FORMAT(exitdate_raw, '%d-%b-%y %H:%i') AS exitdate
				, 'Storing' AS purpose, CASE WHEN DATE(released_at_raw) <> CURDATE() THEN 1 ELSE 0 END AS is_not_today
			FROM(
				SELECT service_order AS spk, site AS sitename, plate_number AS nopol, customer_code AS cust_code
					, '-' AS driver, category, released_at AS released_at_raw
					, IFNULL(NULLIF(vehicle_type, ''), 'CDD') AS tipe
					, 1 AS tkerja, CASE WHEN LENGTH(IFNULL(completed_at,'')) > 0 THEN 1 ELSE 0 END AS fkerja
					, last_notes, completed_at AS exitdate_raw, 'Storing' AS purpose
				FROM imp_service_order
				WHERE statue <> 'Canceled'
					AND (
						DATE(released_at) = CURDATE()
						OR LENGTH(IFNULL(DATE(completed_at),'')) < 1
					)
					AND LENGTH(IFNULL(visitor_id,'')) = 0
					AND category = 'Storing'
					AND (? = '' OR ? = 'ALL' OR ? = 'Semua Area' OR site = ?)
				ORDER BY released_at DESC
			) AS dt
			GROUP BY spk, nopol, sitename, cust_code, driver, category, released_at_raw, exitdate_raw, tipe
			ORDER BY DATE(exitdate_raw), note, released_at_raw ASC
		`
		storingErr = r.db.Raw(queryStoringCsv, area, area, area, area).Scan(&storingItems).Error
	}
	if storingErr == nil {
		for _, item := range storingItems {
			counts["Storing"]++
			categories["Storing"] = append(categories["Storing"], item)

			storingStat := stats["Storing"]
			if item.IsNotToday == 1 {
				storingStat.LastIn++
				if item.Exitdate != nil && *item.Exitdate != "" {
					storingStat.LastOut++
				} else {
					storingStat.LastIdle++
				}
			} else {
				storingStat.TodayIn++
				if item.Exitdate != nil && *item.Exitdate != "" {
					storingStat.TodayOut++
				} else {
					storingStat.TodayIdle++
				}
			}
			storingStat.TotalIdle = storingStat.LastIdle + storingStat.TodayIdle
			stats["Storing"] = storingStat
		}
	}

	// Query Last Update Data dari log_imp
	var lastUpdate string
	_ = r.db.Raw(`SELECT DATE_FORMAT(MAX(finished), '%d-%b-%Y %H:%i:%s') AS last_update FROM log_imp`).Scan(&lastUpdate).Error

	return &models.CsvDashboardDataResponse{
		Areas:      areas,
		Counts:     counts,
		Stats:      stats,
		Categories: categories,
		LastUpdate: lastUpdate,
	}, nil
}

const mechanicStatusRawOrdersSubquery = `
	SELECT s.name AS site, so.number AS spk
		, v.plate_number AS nopol, so.category_value AS purpose
		, so.releasedAt AS bukaSpk, so.completedAt AS closeSpk
		, sv.code AS sku, sv.name AS serviceName, sod.qty, sod.notes
		, u.name AS mekanik
		, sod.startedAt AS mulai
		, sod.estimated_time AS estWkt, sod.startedAt + INTERVAL sod.estimated_time MINUTE AS deadline
		, sod.finishedAt AS selesai
		, CASE
			WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt <= sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '7.Selesai-TepatWaktu'
			WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt > sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '6.Selesai-OverTime'
			WHEN u.name IS NULL THEN '1.BelumAssign'
			WHEN sod.finishedAt IS NULL AND NOW() <= sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '5.OnProgress-OnSchedule'
			WHEN sod.finishedAt IS NULL AND NOW() > sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '4.OnProgress-OverTime'
			WHEN sod.startedAt IS NULL AND NOW() <= so.releasedAt + INTERVAL 2 HOUR THEN '3.NotStarted-Queue'
			WHEN sod.startedAt IS NULL AND NOW() > so.releasedAt + INTERVAL 2 HOUR THEN '2.NotStarted-OverTime'
		END AS noteMekanik
		, CASE
			WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt <= sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN 9
			WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt > sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN 9
			WHEN u.name IS NULL THEN 1
			WHEN sod.finishedAt IS NULL AND NOW() <= sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN 3
			WHEN sod.finishedAt IS NULL AND NOW() > sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN 3
			WHEN sod.startedAt IS NULL AND NOW() <= so.releasedAt + INTERVAL 2 HOUR THEN 2
			WHEN sod.startedAt IS NULL AND NOW() > so.releasedAt + INTERVAL 2 HOUR THEN 2
		END AS urut
	FROM workshop.service_order_details sod
	LEFT JOIN workshop.service_orders so ON sod.serviceOrderId = so.id
	LEFT JOIN workshop.services sv ON sod.serviceId = sv.id
	LEFT JOIN workshop.sites s ON so.siteId = s.id
	LEFT JOIN workshop.vehicles v ON so.vehicleId = v.id
	LEFT JOIN workshop.users u ON sod.mechanicId = u.id
	WHERE so.deletedAt IS NULL AND sod.deletedAt IS NULL AND so.status_value <> 'Canceled'
		AND (
			DATE(sod.startedAt) BETWEEN ? AND ?
			OR (DATE(sod.finishedAt) IS NULL AND DATE(sod.startedAt) <= ?)
			OR DATE(sod.finishedAt) BETWEEN ? AND ?
		)
	ORDER BY s.id, noteMekanik
`

var mechanicStatusBaseSubquery = fmt.Sprintf(`
	SELECT site, mekanik, urut
		, CASE WHEN urut = 1 THEN 1 ELSE 0 END AS blmAssign
		, CASE WHEN urut = 2 THEN 1 ELSE 0 END AS blmMulai
		, CASE WHEN urut = 3 THEN 1 ELSE 0 END AS sdgKerja
		, CASE WHEN urut = 9 THEN 1 ELSE 0 END AS selesai
	FROM (%s) AS dt
`, mechanicStatusRawOrdersSubquery)

func (r *csvDashboardRepository) GetMechanicSiteCards(tglAwal, tglAkhir string) ([]models.CsvMechanicSiteCard, error) {
	if r.dbHo == nil {
		return nil, fmt.Errorf("database workshop (DB_HO) tidak terhubung")
	}
	if r.db == nil {
		return nil, fmt.Errorf("database lokal (DB_CSV) tidak terhubung")
	}

	today := time.Now().Format("2006-01-02")
	if tglAwal == "" {
		tglAwal = today
	}
	if tglAkhir == "" {
		tglAkhir = today
	}

	type masterMekanikRow struct {
		Site       string `gorm:"column:site"`
		Leader     string `gorm:"column:leader"`
		Nama       string `gorm:"column:nama"`
		JnsBengkel string `gorm:"column:jnsbengkel"`
	}
	var masters []masterMekanikRow
	if err := r.db.Raw(`SELECT site, leader, nama, jnsbengkel FROM mekanik ORDER BY site, jnsbengkel, nama`).Scan(&masters).Error; err != nil {
		return nil, err
	}

	type workAggRow struct {
		Site     string `gorm:"column:site"`
		Mekanik  string `gorm:"column:mekanik"`
		BlmMulai int    `gorm:"column:blmMulai"`
		SdgKerja int    `gorm:"column:sdgKerja"`
		Selesai  int    `gorm:"column:selesai"`
	}
	workQuery := fmt.Sprintf(`
		SELECT site, mekanik
			, SUM(blmMulai) AS blmMulai
			, SUM(sdgKerja) AS sdgKerja
			, SUM(selesai) AS selesai
		FROM (%s) AS dt
		WHERE mekanik IS NOT NULL
		GROUP BY site, mekanik
	`, mechanicStatusBaseSubquery)

	var workRows []workAggRow
	if err := r.dbHo.Raw(workQuery, tglAwal, tglAkhir, tglAkhir, tglAwal, tglAkhir).Scan(&workRows).Error; err != nil {
		return nil, err
	}

	workByName := make(map[string][]workAggRow, len(workRows))
	siteSet := make(map[string]string) // lower -> display
	for _, m := range masters {
		s := strings.TrimSpace(m.Site)
		if s != "" {
			key := strings.ToLower(s)
			if _, ok := siteSet[key]; !ok {
				siteSet[key] = s
			}
		}
	}
	for _, w := range workRows {
		nKey := strings.ToLower(strings.TrimSpace(w.Mekanik))
		workByName[nKey] = append(workByName[nKey], w)
	}

	siteKeys := make([]string, 0, len(siteSet))
	for k := range siteSet {
		siteKeys = append(siteKeys, k)
	}
	sort.Strings(siteKeys)

	result := make([]models.CsvMechanicSiteCard, 0, len(siteKeys))
	for _, targetSite := range siteKeys {
		card := models.CsvMechanicSiteCard{Site: siteSet[targetSite]}
		for _, m := range masters {
			nKey := strings.ToLower(strings.TrimSpace(m.Nama))
			mSiteMatch := strings.ToLower(strings.TrimSpace(m.Site)) == targetSite

			matchedWorks := workByName[nKey]
			dtSiteMatch := false
			var blmMulai, sdgKerja int
			for _, w := range matchedWorks {
				if strings.ToLower(strings.TrimSpace(w.Site)) == targetSite {
					dtSiteMatch = true
				}
				blmMulai += w.BlmMulai
				sdgKerja += w.SdgKerja
			}
			if !mSiteMatch && !dtSiteMatch {
				continue
			}
			if blmMulai+sdgKerja > 0 {
				card.Bekerja++
			} else {
				card.Kosong++
			}
		}
		result = append(result, card)
	}
	return result, nil
}

func (r *csvDashboardRepository) GetMechanicSiteDetail(site, tglAwal, tglAkhir string) ([]models.CsvMechanicSiteDetailItem, error) {
	if r.dbHo == nil {
		return nil, fmt.Errorf("database workshop (DB_HO) tidak terhubung")
	}
	if r.db == nil {
		return nil, fmt.Errorf("database lokal (DB_CSV) tidak terhubung")
	}

	today := time.Now().Format("2006-01-02")
	if tglAwal == "" {
		tglAwal = today
	}
	if tglAkhir == "" {
		tglAkhir = today
	}

	type masterMekanikRow struct {
		Site       string `gorm:"column:site"`
		Leader     string `gorm:"column:leader"`
		Nama       string `gorm:"column:nama"`
		JnsBengkel string `gorm:"column:jnsbengkel"`
	}
	var masters []masterMekanikRow
	if err := r.db.Raw(`SELECT site, leader, nama, jnsbengkel FROM mekanik ORDER BY site, jnsbengkel, nama`).Scan(&masters).Error; err != nil {
		return nil, err
	}

	type workAggRow struct {
		Site     string `gorm:"column:site"`
		Mekanik  string `gorm:"column:mekanik"`
		BlmMulai int    `gorm:"column:blmMulai"`
		SdgKerja int    `gorm:"column:sdgKerja"`
		Selesai  int    `gorm:"column:selesai"`
	}
	workQuery := fmt.Sprintf(`
		SELECT site, mekanik
			, SUM(blmMulai) AS blmMulai
			, SUM(sdgKerja) AS sdgKerja
			, SUM(selesai) AS selesai
		FROM (%s) AS dt
		WHERE mekanik IS NOT NULL
		GROUP BY site, mekanik
	`, mechanicStatusBaseSubquery)

	var workRows []workAggRow
	if err := r.dbHo.Raw(workQuery, tglAwal, tglAkhir, tglAkhir, tglAwal, tglAkhir).Scan(&workRows).Error; err != nil {
		return nil, err
	}

	workByName := make(map[string][]workAggRow, len(workRows))
	for _, w := range workRows {
		key := strings.ToLower(strings.TrimSpace(w.Mekanik))
		workByName[key] = append(workByName[key], w)
	}

	targetSite := strings.ToLower(strings.TrimSpace(site))
	items := make([]models.CsvMechanicSiteDetailItem, 0, len(masters))
	for _, m := range masters {
		key := strings.ToLower(strings.TrimSpace(m.Nama))
		mSiteMatch := strings.ToLower(strings.TrimSpace(m.Site)) == targetSite

		matchedWorks := workByName[key]
		dtSiteMatch := false
		var blmMulai, sdgKerja, selesai int
		for _, w := range matchedWorks {
			if strings.ToLower(strings.TrimSpace(w.Site)) == targetSite {
				dtSiteMatch = true
			}
			blmMulai += w.BlmMulai
			sdgKerja += w.SdgKerja
			selesai += w.Selesai
		}

		if !mSiteMatch && !dtSiteMatch {
			continue
		}

		statusKerja := "Kosong"
		if blmMulai+sdgKerja > 0 {
			statusKerja = "Bekerja"
		}

		displaySite := m.Site
		if strings.TrimSpace(displaySite) == "" {
			displaySite = site
		}

		items = append(items, models.CsvMechanicSiteDetailItem{
			Site:        displaySite,
			Leader:      m.Leader,
			Mekanik:     m.Nama,
			JnsBengkel:  m.JnsBengkel,
			BlmMulai:    blmMulai,
			SdgKerja:    sdgKerja,
			Selesai:     selesai,
			StatusKerja: statusKerja,
		})
	}

	// ORDER BY statusKerja DESC, leader ASC, jnsbengkel ASC, mekanik ASC
	sort.Slice(items, func(i, j int) bool {
		if items[i].StatusKerja != items[j].StatusKerja {
			return items[i].StatusKerja > items[j].StatusKerja
		}
		li := strings.ToLower(strings.TrimSpace(items[i].Leader))
		lj := strings.ToLower(strings.TrimSpace(items[j].Leader))
		if li != lj {
			return li < lj
		}
		ji := strings.ToLower(strings.TrimSpace(items[i].JnsBengkel))
		jj := strings.ToLower(strings.TrimSpace(items[j].JnsBengkel))
		if ji != jj {
			return ji < jj
		}
		return strings.ToLower(strings.TrimSpace(items[i].Mekanik)) < strings.ToLower(strings.TrimSpace(items[j].Mekanik))
	})

	return items, nil
}

func (r *csvDashboardRepository) GetMechanicSiteJobs(site, mekanik, tglAwal, tglAkhir string) ([]models.MekanikProgressItem, error) {
	if r.dbHo == nil {
		return nil, fmt.Errorf("database workshop (DB_HO) tidak terhubung")
	}

	today := time.Now().Format("2006-01-02")
	if tglAwal == "" {
		tglAwal = today
	}
	if tglAkhir == "" {
		tglAkhir = today
	}

	query := `
		SELECT IFNULL(site, '-') AS site
			, IFNULL(spk, '-') AS spk
			, IFNULL(nopol, '-') AS nopol
			, IFNULL(purpose, '-') AS purpose
			, IFNULL(DATE_FORMAT(bukaSpk, '%d-%b-%y %H:%i'), '-') AS bukaSpk
			, IFNULL(DATE_FORMAT(closeSpk, '%d-%b-%y %H:%i'), '-') AS closeSpk
			, IFNULL(sku, '-') AS sku
			, CASE
				WHEN sku = 'OTHER0017' AND LENGTH(TRIM(IFNULL(notes, ''))) > 0 THEN notes
				ELSE IFNULL(serviceName, '-')
			END AS serviceName
			, IFNULL(qty, 0) AS qty
			, IFNULL(notes, '') AS notes
			, IFNULL(mekanik, '-') AS mekanik
			, IFNULL(DATE_FORMAT(mulai, '%d-%b-%y %H:%i'), '-') AS mulai
			, estWkt
			, IFNULL(DATE_FORMAT(deadline, '%d-%b-%y %H:%i'), '-') AS deadline
			, IFNULL(DATE_FORMAT(selesai, '%d-%b-%y %H:%i'), '-') AS selesai
			, IFNULL(noteMekanik, '-') AS noteMekanik
			, IFNULL(urut, 0) AS urut
		FROM (
			SELECT s.name AS site, so.number AS spk
				, v.plate_number AS nopol, so.category_value AS purpose
				, so.releasedAt AS bukaSpk, so.completedAt AS closeSpk
				, sv.code AS sku, sv.name AS serviceName, sod.qty, sod.notes
				, u.name AS mekanik
				, sod.startedAt AS mulai
				, sod.estimated_time AS estWkt, sod.startedAt + INTERVAL sod.estimated_time MINUTE AS deadline
				, sod.finishedAt AS selesai
				, CASE
					WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt <= sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '7.Selesai-TepatWaktu'
					WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt > sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '6.Selesai-OverTime'
					WHEN u.name IS NULL THEN '1.BelumAssign'
					WHEN sod.finishedAt IS NULL AND NOW() <= sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '5.OnProgress-OnSchedule'
					WHEN sod.finishedAt IS NULL AND NOW() > sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '4.OnProgress-OverTime'
					WHEN sod.startedAt IS NULL AND NOW() <= so.releasedAt + INTERVAL 2 HOUR THEN '3.NotStarted-Queue'
					WHEN sod.startedAt IS NULL AND NOW() > so.releasedAt + INTERVAL 2 HOUR THEN '2.NotStarted-OverTime'
				END AS noteMekanik
				, CASE
					WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt <= sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN 9
					WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt > sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN 9
					WHEN u.name IS NULL THEN 1
					WHEN sod.finishedAt IS NULL AND NOW() <= sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN 3
					WHEN sod.finishedAt IS NULL AND NOW() > sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN 3
					WHEN sod.startedAt IS NULL AND NOW() <= so.releasedAt + INTERVAL 2 HOUR THEN 2
					WHEN sod.startedAt IS NULL AND NOW() > so.releasedAt + INTERVAL 2 HOUR THEN 2
				END AS urut
			FROM workshop.service_order_details sod
			LEFT JOIN workshop.service_orders so ON sod.serviceOrderId = so.id
			LEFT JOIN workshop.services sv ON sod.serviceId = sv.id
			LEFT JOIN workshop.sites s ON so.siteId = s.id
			LEFT JOIN workshop.vehicles v ON so.vehicleId = v.id
			LEFT JOIN workshop.users u ON sod.mechanicId = u.id
			WHERE so.deletedAt IS NULL AND sod.deletedAt IS NULL AND so.status_value <> 'Canceled'
				AND (
					DATE(sod.startedAt) BETWEEN ? AND ?
					OR (DATE(sod.finishedAt) IS NULL AND DATE(sod.startedAt) <= ?)
					OR DATE(sod.finishedAt) BETWEEN ? AND ?
				)
			ORDER BY s.id, noteMekanik
		) AS dt
		WHERE site = ? AND mekanik = ?
		ORDER BY urut ASC, noteMekanik ASC, bukaSpk DESC
	`

	var items []models.MekanikProgressItem
	if err := r.dbHo.Raw(query, tglAwal, tglAkhir, tglAkhir, tglAwal, tglAkhir, site, mekanik).Scan(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}
