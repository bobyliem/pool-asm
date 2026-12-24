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
		SELECT site, mekanik, spk, nopol, nobak, sku
			, CASE
				WHEN sku = 'OTHER0017' AND LENGTH(TRIM(IFNULL(notes, ''))) > 0 THEN notes
				ELSE prd
			END AS prd
			, IFNULL(DATE_FORMAT(mulai, '%d-%b-%Y %H:%i'), '-') AS mulai
			, IFNULL(DATE_FORMAT(selesai, '%d-%b-%Y %H:%i'), '-') AS selesai
			, estimasi
			, CASE
				WHEN selesai IS NULL THEN NULL
				WHEN krj-off < 0 THEN estimasi
				ELSE krj-off
			END AS durasiKrj
			, CASE
				WHEN estimasi IS NULL THEN 'BelumEstimasi'
				WHEN krj-off < 0 THEN 'SesuaiEstimasi'
				WHEN estimasi >= (krj-off) THEN 'SesuaiEstimasi'
				WHEN estimasi < (krj-off) THEN 'LewatEstimasi'
				ELSE 'BelumSelesai'
			END AS status_estimasi
		FROM (
			SELECT IFNULL(st.name, '-') AS site
				, IFNULL(u.name, '-') AS mekanik
				, IFNULL(v.plate_number, '-') AS nopol
				, IFNULL(v.body_number, '-') AS nobak
				, IFNULL(s.code, '-') AS sku
				, IFNULL(s.name, '-') AS prd
				, sod.startedAt AS mulai
				, sod.finishedAt AS selesai
				, sod.estimated_time AS estimasi
				, TIMESTAMPDIFF(MINUTE, sod.startedAt, sod.finishedAt) AS krj
				, CASE
					WHEN DAY(sod.startedAt) <> DAY(sod.finishedAt) AND HOUR(sod.finishedAt) >= 13 THEN TIMESTAMPDIFF(DAY, sod.startedAt, sod.finishedAt)*15*60
					WHEN DAY(sod.startedAt) <> DAY(sod.finishedAt) AND HOUR(sod.finishedAt) >= 7 THEN TIMESTAMPDIFF(DAY, sod.startedAt, sod.finishedAt)*14*60
					WHEN DAY(sod.startedAt) = DAY(sod.finishedAt) AND HOUR(sod.startedAt) <= 12 AND HOUR(sod.finishedAt) >= 13 THEN 60
					ELSE 0
				END AS off
				, sod.notes
				, IFNULL(so.number, '-') AS spk
			FROM workshop.service_orders so
			LEFT JOIN workshop.service_order_details sod ON so.id = sod.serviceOrderId
			LEFT JOIN workshop.services s ON sod.serviceId = s.id
			LEFT JOIN workshop.vehicles v ON so.vehicleId = v.id
			LEFT JOIN workshop.users u ON sod.mechanicId = u.id
			LEFT JOIN workshop.sites st ON so.siteId = st.id
			WHERE so.deletedAt IS NULL AND sod.deletedAt IS NULL AND so.status_value <> 'Canceled'
				AND (
					DATE(sod.startedAt) BETWEEN ? AND ?
					OR (DATE(sod.finishedAt) IS NULL AND DATE(sod.startedAt) <= ?)
					OR DATE(sod.finishedAt) BETWEEN ? AND ?
				)
		) AS dt
		WHERE 1
			AND (? = '' OR ? = 'ALL' OR site = ?)
			AND (? = '' OR ? = 'ALL' OR mekanik = ?)
		ORDER BY site, mekanik, nopol, dt.mulai DESC
	`

	if err := r.dbHo.Raw(query, tglAwal, tglAkhir, tglAkhir, tglAwal, tglAkhir, site, site, site, mekanik, mekanik, mekanik).Scan(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}
