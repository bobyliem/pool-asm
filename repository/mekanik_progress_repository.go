package repository

import (
	"asm/models"
	"fmt"

	"gorm.io/gorm"
)

type MekanikProgressRepository interface {
	GetFilterOptions() (*models.MekanikProgressFilterOptions, error)
	GetData(area, purpose, tglAwal, tglAkhir string) ([]models.MekanikProgressItem, error)
}

type mekanikProgressRepository struct {
	dbHo *gorm.DB
}

func NewMekanikProgressRepository(dbHo *gorm.DB) MekanikProgressRepository {
	return &mekanikProgressRepository{dbHo: dbHo}
}

func (r *mekanikProgressRepository) GetFilterOptions() (*models.MekanikProgressFilterOptions, error) {
	if r.dbHo == nil {
		return nil, fmt.Errorf("database workshop (DB_HO) tidak terhubung")
	}

	var areas []string
	if err := r.dbHo.Raw(`
		SELECT DISTINCT s.name
		FROM workshop.service_orders so
		INNER JOIN workshop.sites s ON so.siteId = s.id
		WHERE so.deletedAt IS NULL AND s.name IS NOT NULL AND s.name <> ''
		ORDER BY s.name
	`).Scan(&areas).Error; err != nil {
		return nil, err
	}

	var purposes []string
	if err := r.dbHo.Raw(`
		SELECT DISTINCT so.category_value
		FROM workshop.service_orders so
		WHERE so.deletedAt IS NULL AND so.category_value IS NOT NULL AND so.category_value <> ''
		ORDER BY so.category_value
	`).Scan(&purposes).Error; err != nil {
		return nil, err
	}

	return &models.MekanikProgressFilterOptions{
		Areas:    areas,
		Purposes: purposes,
	}, nil
}

func (r *mekanikProgressRepository) GetData(area, purpose, tglAwal, tglAkhir string) ([]models.MekanikProgressItem, error) {
	if r.dbHo == nil {
		return nil, fmt.Errorf("database workshop (DB_HO) tidak terhubung")
	}

	var items []models.MekanikProgressItem
	query := `
		SELECT IFNULL(s.name, '-') AS site
			, IFNULL(so.number, '-') AS spk
			, IFNULL(v.plate_number, '-') AS nopol
			, IFNULL(so.category_value, '-') AS purpose
			, IFNULL(DATE_FORMAT(so.releasedAt, '%d-%b-%y %H:%i'), '-') AS bukaSpk
			, IFNULL(DATE_FORMAT(so.completedAt, '%d-%b-%y %H:%i'), '-') AS closeSpk
			, IFNULL(sv.code, '-') AS sku
			, IFNULL(sv.name, '-') AS serviceName
			, IFNULL(sod.qty, 0) AS qty
			, IFNULL(sod.notes, '') AS notes
			, IFNULL(u.name, '-') AS mekanik
			, IFNULL(DATE_FORMAT(sod.startedAt, '%d-%b-%y %H:%i'), '-') AS mulai
			, sod.estimated_time AS estWkt
			, IFNULL(DATE_FORMAT(sod.startedAt + INTERVAL sod.estimated_time MINUTE, '%d-%b-%y %H:%i'), '-') AS deadline
			, IFNULL(DATE_FORMAT(sod.finishedAt, '%d-%b-%y %H:%i'), '-') AS selesai
			, IFNULL(CASE
				WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt <= sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '7.Selesai-TepatWaktu'
				WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt > sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '6.Selesai-OverTime'
				WHEN u.name IS NULL THEN '1.BelumAssign'
				WHEN sod.finishedAt IS NULL AND NOW() <= sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '5.OnProgress-OnSchedule'
				WHEN sod.finishedAt IS NULL AND NOW() > sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN '4.OnProgress-OverTime'
				WHEN sod.startedAt IS NULL AND NOW() <= so.releasedAt + INTERVAL 2 HOUR THEN '3.NotStarted-Queue'
				WHEN sod.startedAt IS NULL AND NOW() > so.releasedAt + INTERVAL 2 HOUR THEN '2.NotStarted-OverTime'
			END, '-') AS noteMekanik
			, IFNULL(CASE
				WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt <= sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN 9
				WHEN sod.finishedAt IS NOT NULL AND sod.finishedAt > sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN 9
				WHEN u.name IS NULL THEN 1
				WHEN sod.finishedAt IS NULL AND NOW() <= sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN 3
				WHEN sod.finishedAt IS NULL AND NOW() > sod.startedAt + INTERVAL sod.estimated_time MINUTE THEN 3
				WHEN sod.startedAt IS NULL AND NOW() <= so.releasedAt + INTERVAL 2 HOUR THEN 2
				WHEN sod.startedAt IS NULL AND NOW() > so.releasedAt + INTERVAL 2 HOUR THEN 2
			END, 0) AS urut
		FROM workshop.service_order_details sod
		LEFT JOIN workshop.service_orders so ON sod.serviceOrderId = so.id
		LEFT JOIN workshop.services sv ON sod.serviceId = sv.id
		LEFT JOIN workshop.sites s ON so.siteId = s.id
		LEFT JOIN workshop.vehicles v ON so.vehicleId = v.id
		LEFT JOIN workshop.users u ON sod.mechanicId = u.id
		WHERE so.deletedAt IS NULL AND sod.deletedAt IS NULL AND so.status_value <> 'Canceled'
			AND (so.completedAt IS NULL OR DATE(so.completedAt) BETWEEN ? AND ?)
			AND (? = '' OR ? = 'ALL' OR ? = 'Semua Area' OR s.name = ?)
			AND (? = '' OR ? = 'ALL' OR so.category_value = ?)
		ORDER BY s.id, noteMekanik
	`

	if err := r.dbHo.Raw(query, tglAwal, tglAkhir, area, area, area, area, purpose, purpose, purpose).Scan(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}
