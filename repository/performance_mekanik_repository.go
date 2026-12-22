package repository

import (
	"asm/models"
	"fmt"

	"gorm.io/gorm"
)

type PerformanceMekanikRepository interface {
	GetSummary(tglAwal, tglAkhir, area string) ([]models.PerformanceMekanikRow, error)
	GetDetail(site, mekanik, tglAwal, tglAkhir string) ([]models.PerformanceMekanikDetailItem, error)
}

type performanceMekanikRepository struct {
	dbHo *gorm.DB
}

func NewPerformanceMekanikRepository(dbHo *gorm.DB) PerformanceMekanikRepository {
	return &performanceMekanikRepository{dbHo: dbHo}
}

func (r *performanceMekanikRepository) GetSummary(tglAwal, tglAkhir, area string) ([]models.PerformanceMekanikRow, error) {
	if r.dbHo == nil {
		return nil, fmt.Errorf("database workshop (DB_HO) tidak terhubung")
	}

	var rows []models.PerformanceMekanikRow
	query := `
		SELECT site, mekanik
			, SUM(dt) AS totalPekerjaan
			, SUM(lewat) AS lewat
			, SUM(sesuai) AS sesuai
			, SUM(belum) AS belum
			, IFNULL(ROUND((SUM(lewat)+SUM(sesuai))*100/NULLIF(SUM(dt), 0), 2), 0) AS persenSelesai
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
		WHERE (? = '' OR ? = 'ALL' OR site = ?)
		GROUP BY site, mekanik
		ORDER BY site, mekanik
	`

	if err := r.dbHo.Raw(query, tglAwal, tglAkhir, tglAkhir, tglAwal, tglAkhir, area, area, area).Scan(&rows).Error; err != nil {
		return nil, err
	}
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
