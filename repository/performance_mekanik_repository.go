package repository

import (
	"asm/models"
	"fmt"
	"math"
	"sort"
	"strings"

	"gorm.io/gorm"
)

type PerformanceMekanikRepository interface {
	GetSummary(tglAwal, tglAkhir, area string) ([]models.PerformanceMekanikRow, error)
	GetDetail(site, mekanik, tglAwal, tglAkhir string) ([]models.PerformanceMekanikDetailItem, error)
	GetExportRows(tglAwal, tglAkhir, area string) ([]models.PerformanceMekanikExportRow, error)
}

type performanceMekanikRepository struct {
	db   *gorm.DB
	dbHo *gorm.DB
}

func NewPerformanceMekanikRepository(db *gorm.DB, dbHo *gorm.DB) PerformanceMekanikRepository {
	return &performanceMekanikRepository{db: db, dbHo: dbHo}
}

func (r *performanceMekanikRepository) GetSummary(tglAwal, tglAkhir, area string) ([]models.PerformanceMekanikRow, error) {
	if r.dbHo == nil {
		return nil, fmt.Errorf("database workshop (DB_HO) tidak terhubung")
	}
	if r.db == nil {
		return nil, fmt.Errorf("database lokal (DB_CSV) tidak terhubung")
	}

	type masterMekanikRow struct {
		Site       string `gorm:"column:site"`
		Leader     string `gorm:"column:leader"`
		Nama       string `gorm:"column:nama"`
		JnsBengkel string `gorm:"column:jnsbengkel"`
	}
	var masters []masterMekanikRow
	if err := r.db.Raw(`SELECT site, leader, nama, jnsbengkel FROM mekanik ORDER BY site, jnsbengkel, leader, nama`).Scan(&masters).Error; err != nil {
		return nil, err
	}

	type workAggRow struct {
		Site           string `gorm:"column:site"`
		Mekanik        string `gorm:"column:mekanik"`
		TotalPekerjaan int    `gorm:"column:totalPekerjaan"`
		Lewat          int    `gorm:"column:lewat"`
		Sesuai         int    `gorm:"column:sesuai"`
		Belum          int    `gorm:"column:belum"`
	}
	workQuery := `
		SELECT site, mekanik
			, SUM(dt) AS totalPekerjaan
			, SUM(lewat) AS lewat
			, SUM(sesuai) AS sesuai
			, SUM(belum) AS belum
		FROM (
			SELECT IFNULL(st.name, '-') AS site
				, IFNULL(u.name, '-') AS mekanik
				, 1 AS dt
				, CASE WHEN TIMESTAMPDIFF(MINUTE, sod.startedAt, sod.finishedAt) > sod.estimated_time THEN 1 ELSE 0 END AS lewat
				, CASE WHEN TIMESTAMPDIFF(MINUTE, sod.startedAt, sod.finishedAt) <= sod.estimated_time THEN 1 ELSE 0 END AS sesuai
				, CASE WHEN sod.estimated_time IS NULL OR sod.finishedAt IS NULL THEN 1 ELSE 0 END AS belum
			FROM workshop.service_orders so
			LEFT JOIN workshop.service_order_details sod ON so.id = sod.serviceOrderId
			LEFT JOIN workshop.users u ON sod.mechanicId = u.id
			LEFT JOIN workshop.sites st ON so.siteId = st.id
			WHERE so.deletedAt IS NULL AND sod.deletedAt IS NULL AND so.status_value <> 'Canceled'
				AND (
					DATE(sod.startedAt) BETWEEN ? AND ?
					OR (DATE(sod.finishedAt) IS NULL AND DATE(sod.startedAt) <= ?)
					OR DATE(sod.finishedAt) BETWEEN ? AND ?
				)
		) AS dt
		GROUP BY site, mekanik
	`

	var workRows []workAggRow
	if err := r.dbHo.Raw(workQuery, tglAwal, tglAkhir, tglAkhir, tglAwal, tglAkhir).Scan(&workRows).Error; err != nil {
		return nil, err
	}

	workByName := make(map[string][]workAggRow, len(workRows))
	for _, w := range workRows {
		key := strings.ToLower(strings.TrimSpace(w.Mekanik))
		workByName[key] = append(workByName[key], w)
	}

	trimmedArea := strings.TrimSpace(area)
	filterByArea := trimmedArea != "" && !strings.EqualFold(trimmedArea, "ALL")
	targetArea := strings.ToLower(trimmedArea)

	rows := make([]models.PerformanceMekanikRow, 0, len(masters))
	for _, m := range masters {
		key := strings.ToLower(strings.TrimSpace(m.Nama))
		mSiteMatch := strings.ToLower(strings.TrimSpace(m.Site)) == targetArea

		matchedWorks := workByName[key]
		dtSiteMatch := false
		var totalPekerjaan, lewat, sesuai, belum int
		for _, w := range matchedWorks {
			if strings.ToLower(strings.TrimSpace(w.Site)) == targetArea {
				dtSiteMatch = true
			}
			totalPekerjaan += w.TotalPekerjaan
			lewat += w.Lewat
			sesuai += w.Sesuai
			belum += w.Belum
		}

		if filterByArea && !mSiteMatch && !dtSiteMatch {
			continue
		}

		var persenSelesai float64
		if totalPekerjaan > 0 {
			persenSelesai = math.Round((float64(lewat+sesuai)*100.0/float64(totalPekerjaan))*100) / 100
		}

		rows = append(rows, models.PerformanceMekanikRow{
			Site:           m.Site,
			Leader:         m.Leader,
			Mekanik:        m.Nama,
			Divisi:         m.JnsBengkel,
			TotalPekerjaan: totalPekerjaan,
			Lewat:          lewat,
			Sesuai:         sesuai,
			Belum:          belum,
			PersenSelesai:  persenSelesai,
		})
	}

	// ORDER BY m.site, m.leader, m.jnsbengkel, m.nama
	sort.Slice(rows, func(i, j int) bool {
		si := strings.ToLower(strings.TrimSpace(rows[i].Site))
		sj := strings.ToLower(strings.TrimSpace(rows[j].Site))
		if si != sj {
			return si < sj
		}
		li := strings.ToLower(strings.TrimSpace(rows[i].Leader))
		lj := strings.ToLower(strings.TrimSpace(rows[j].Leader))
		if li != lj {
			return li < lj
		}
		di := strings.ToLower(strings.TrimSpace(rows[i].Divisi))
		dj := strings.ToLower(strings.TrimSpace(rows[j].Divisi))
		if di != dj {
			return di < dj
		}
		return strings.ToLower(strings.TrimSpace(rows[i].Mekanik)) < strings.ToLower(strings.TrimSpace(rows[j].Mekanik))
	})

	return rows, nil
}

func (r *performanceMekanikRepository) GetDetail(site, mekanik, tglAwal, tglAkhir string) ([]models.PerformanceMekanikDetailItem, error) {
	if r.dbHo == nil {
		return nil, fmt.Errorf("database workshop (DB_HO) tidak terhubung")
	}

	var items []models.PerformanceMekanikDetailItem
	query := `
		SELECT dt.site, dt.mekanik, dt.spk, dt.purpose, dt.nopol, dt.nobak, dt.sku
			, dt.servis AS prd
			, dt.notes
			, IFNULL(DATE_FORMAT(dt.mulai, '%d-%b-%y %H:%i'), '-') AS mulai
			, IFNULL(DATE_FORMAT(dt.deadline, '%d-%b-%y %H:%i'), '-') AS tenggatWkt
			, IFNULL(DATE_FORMAT(dt.selesai, '%d-%b-%y %H:%i'), '-') AS selesai
			, dt.estWkt AS estimasi
			, CASE
				WHEN dt.selesai IS NULL THEN NULL
				ELSE TIMESTAMPDIFF(MINUTE, dt.mulai, dt.selesai)
			END AS durasiKrj
			, IFNULL(dt.noteMekanik, '-') AS noteMekanik
			, IFNULL(dt.noteMekanik, '-') AS status_estimasi
		FROM (
			SELECT IFNULL(st.name, '-') AS site
				, IFNULL(u.name, '-') AS mekanik
				, IFNULL(so.number, '-') AS spk
				, IFNULL(so.category_value, '-') AS purpose
				, IFNULL(v.plate_number, '-') AS nopol
				, IFNULL(v.body_number, '-') AS nobak
				, IFNULL(s.code, '-') AS sku
				, IFNULL(s.name, '-') AS servis
				, IFNULL(sod.notes, '') AS notes
				, sod.startedAt AS mulai
				, sod.estimated_time AS estWkt
				, sod.startedAt + INTERVAL sod.estimated_time MINUTE AS deadline
				, sod.finishedAt AS selesai
				, CASE
					WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt <= sod.startedAt + INTERVAL (sod.estimated_time + 1) MINUTE THEN '7.Selesai✓'
					WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt > sod.startedAt + INTERVAL (sod.estimated_time + 1) MINUTE THEN '6.Selesai⚠'
					WHEN u.name IS NULL THEN '1.BelumSet'
					WHEN sod.finishedAt IS NULL AND NOW() <= sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '5.Kerja✓'
					WHEN sod.finishedAt IS NULL AND NOW() > sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '4.Kerja⚠'
					WHEN sod.startedAt IS NULL AND NOW() <= so.releasedAt + INTERVAL 2 HOUR THEN '3.BlmMulai📋'
					WHEN sod.startedAt IS NULL AND NOW() > so.releasedAt + INTERVAL 2 HOUR THEN '2.BlmMulai⚠'
				END AS noteMekanik
				, CASE WHEN so.category_value = 'Storing' THEN 1 ELSE 0 END AS urut
			FROM workshop.service_order_details sod
			LEFT JOIN workshop.service_orders so ON sod.serviceOrderId = so.id
			LEFT JOIN workshop.sites st ON so.siteId = st.id
			LEFT JOIN workshop.vehicles v ON so.vehicleId = v.id
			LEFT JOIN workshop.users u ON sod.mechanicId = u.id
			LEFT JOIN workshop.services s ON sod.serviceId = s.id
			WHERE so.deletedAt IS NULL AND sod.deletedAt IS NULL AND so.status_value <> 'Canceled'
				AND (
					DATE(sod.startedAt) BETWEEN ? AND ?
					OR (DATE(sod.finishedAt) IS NULL AND DATE(sod.startedAt) <= ?)
					OR DATE(sod.finishedAt) BETWEEN ? AND ?
				)
		) AS dt
		WHERE 1
			AND (? = '' OR ? = 'ALL' OR dt.site = ?)
			AND (? = '' OR ? = 'ALL' OR dt.mekanik = ?)
			AND IFNULL(dt.noteMekanik, '') <> '1.BelumSet'
		ORDER BY dt.mulai DESC
	`

	if err := r.dbHo.Raw(query, tglAwal, tglAkhir, tglAwal, tglAwal, tglAkhir, site, site, site, mekanik, mekanik, mekanik).Scan(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *performanceMekanikRepository) GetExportRows(tglAwal, tglAkhir, area string) ([]models.PerformanceMekanikExportRow, error) {
	if r.dbHo == nil {
		return nil, fmt.Errorf("database workshop (DB_HO) tidak terhubung")
	}
	if r.db == nil {
		return nil, fmt.Errorf("database lokal (DB_CSV) tidak terhubung")
	}

	type masterMekanikMeta struct {
		Nama       string `gorm:"column:nama"`
		JnsBengkel string `gorm:"column:jnsbengkel"`
		Leader     string `gorm:"column:leader"`
	}
	var masters []masterMekanikMeta
	if err := r.db.Raw(`SELECT nama, jnsbengkel, leader FROM mekanik`).Scan(&masters).Error; err != nil {
		return nil, err
	}

	metaByName := make(map[string]masterMekanikMeta, len(masters))
	for _, m := range masters {
		key := strings.ToLower(strings.TrimSpace(m.Nama))
		if key != "" {
			metaByName[key] = m
		}
	}

	trimmedArea := strings.TrimSpace(area)
	if trimmedArea == "" {
		trimmedArea = "ALL"
	}

	query := `
		SELECT dt.site, dt.mekanik, dt.purpose, dt.nopol, dt.noteMekanik
			, IFNULL(DATE_FORMAT(dt.mulai, '%d-%b-%y %H:%i'), '') AS mulai
			, IFNULL(DATE_FORMAT(dt.mulai, '%Y-%m-%d %H:%i:%s'), '') AS mulaiRaw
			, IFNULL(DATE_FORMAT(dt.deadline, '%d-%b-%y %H:%i'), '') AS tenggatWkt
			, IFNULL(DATE_FORMAT(dt.selesai, '%d-%b-%y %H:%i'), '') AS selesai
			, TIMESTAMPDIFF(MINUTE, dt.mulai, dt.selesai) AS wktKrj
			, dt.estWkt AS estimasi
			, dt.servis, dt.notes, dt.urut
		FROM (
			SELECT s.name AS site, so.number AS spk
				, IFNULL(so.category_value, '') AS purpose
				, IFNULL(v.plate_number, '') AS nopol
				, so.releasedAt AS bukaSpk, so.completedAt AS closeSpk
				, IFNULL(u.name, '') AS mekanik
				, sod.startedAt AS mulai
				, sod.estimated_time AS estWkt
				, sod.startedAt + INTERVAL sod.estimated_time MINUTE AS deadline
				, sod.finishedAt AS selesai
				, CASE
					WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt <= sod.startedAt + INTERVAL (sod.estimated_time + 1) MINUTE THEN '7.Selesai✓'
					WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt > sod.startedAt + INTERVAL (sod.estimated_time + 1) MINUTE THEN '6.Selesai⚠'
					WHEN u.name IS NULL THEN '1.BelumSet'
					WHEN sod.finishedAt IS NULL AND NOW() <= sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '5.Kerja✓'
					WHEN sod.finishedAt IS NULL AND NOW() > sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '4.Kerja⚠'
					WHEN sod.startedAt IS NULL AND NOW() <= so.releasedAt + INTERVAL 2 HOUR THEN '3.BlmMulai📋'
					WHEN sod.startedAt IS NULL AND NOW() > so.releasedAt + INTERVAL 2 HOUR THEN '2.BlmMulai⚠'
				END AS noteMekanik
				, IFNULL(ss.name, '') AS servis
				, IFNULL(sod.notes, '') AS notes
				, CASE WHEN so.category_value = 'Storing' THEN 1 ELSE 0 END AS urut
			FROM workshop.service_order_details sod
			LEFT JOIN workshop.service_orders so ON sod.serviceOrderId = so.id
			LEFT JOIN workshop.sites s ON so.siteId = s.id
			LEFT JOIN workshop.vehicles v ON so.vehicleId = v.id
			LEFT JOIN workshop.users u ON sod.mechanicId = u.id
			LEFT JOIN workshop.services ss ON sod.serviceId = ss.id
			WHERE so.deletedAt IS NULL AND sod.deletedAt IS NULL AND so.status_value <> 'Canceled'
				AND (DATE(sod.startedAt) BETWEEN ? AND ? OR sod.finishedAt IS NULL)
			ORDER BY s.id, noteMekanik
		) AS dt
		WHERE 1
			AND (? = 'ALL' OR dt.site = ?)
			AND IFNULL(dt.noteMekanik, '') <> '1.BelumSet'
		-- GROUP BY dt.site, dt.mekanik, purpose, nopol, noteMekanik
	`

	var rawRows []models.PerformanceMekanikExportRow
	if err := r.dbHo.Raw(query, tglAwal, tglAkhir, trimmedArea, trimmedArea).Scan(&rawRows).Error; err != nil {
		return nil, err
	}

	rows := make([]models.PerformanceMekanikExportRow, 0, len(rawRows))
	for _, row := range rawRows {
		if row.NoteMekanik == "1.BelumSet" {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(row.Mekanik))
		if m, ok := metaByName[key]; ok {
			row.JnsBengkel = strings.TrimSpace(m.JnsBengkel)
			row.Leader = strings.TrimSpace(m.Leader)
		}
		if row.Leader == "" {
			row.Leader = "Tanpa Leader"
		}
		rows = append(rows, row)
	}

	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if si, sj := strings.ToLower(a.Site), strings.ToLower(b.Site); si != sj {
			return si < sj
		}
		if ji, jj := strings.ToLower(a.JnsBengkel), strings.ToLower(b.JnsBengkel); ji != jj {
			return ji < jj
		}
		if li, lj := strings.ToLower(a.Leader), strings.ToLower(b.Leader); li != lj {
			return li < lj
		}
		if a.Urut != b.Urut {
			return a.Urut < b.Urut
		}
		if mi, mj := strings.ToLower(a.Mekanik), strings.ToLower(b.Mekanik); mi != mj {
			return mi < mj
		}
		return a.MulaiRaw > b.MulaiRaw
	})

	return rows, nil
}
