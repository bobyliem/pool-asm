package repository

import (
	"asm/models"
	"strings"

	"gorm.io/gorm"
)

type DataStoringRepository interface {
	GetData(tglAwal, tglAkhir string) ([]models.DataStoringItem, error)
	UpdateMekanik(id int, mekanik string, mulai, selesai *string, updatedBy string) error
}

type dataStoringRepository struct {
	dbCsv *gorm.DB
	dbHo  *gorm.DB
}

func NewDataStoringRepository(dbCsv, dbHo *gorm.DB) DataStoringRepository {
	return &dataStoringRepository{
		dbCsv: dbCsv,
		dbHo:  dbHo,
	}
}

func (r *dataStoringRepository) GetData(tglAwal, tglAkhir string) ([]models.DataStoringItem, error) {
	items := make([]models.DataStoringItem, 0)

	err := r.dbCsv.Raw(`
		SELECT
			sa.id,
			COALESCE(DATE_FORMAT(sa.created, '%d-%b-%Y %H:%i'), '') AS tgl,
			COALESCE(sa.nama, '') AS nama,
			COALESCE(sa.hp, '') AS hp,
			COALESCE(sa.nopol, '') AS nopol,
			COALESCE(sa.nobak, '') AS nobak,
			COALESCE(sa.odometer, '') AS odometer,
			COALESCE(sa.muatan, '') AS muatan,
			COALESCE(sa.maps, '') AS maps,
			COALESCE(sa.lokasi, '') AS lokasi,
			COALESCE(sa.kendala, '') AS kendala,
			COALESCE(sa.kebutuhan, '') AS kebutuhan,
			'' AS tipe_unit,
			COALESCE(sa.unit, '') AS unit,
			COALESCE(sa.planner, '') AS planner,
			COALESCE(sa.wa_sender, '') AS wa_sender,
			COALESCE(sa.mekanik, '') AS mekanik,
			COALESCE(DATE_FORMAT(sa.mulai, '%Y-%m-%d %H:%i'), '') AS mulai,
			COALESCE(DATE_FORMAT(sa.selesai, '%Y-%m-%d %H:%i'), '') AS selesai,
			COALESCE(sa.updatedby, '') AS updatedby,
			COALESCE(DATE_FORMAT(sa.updated, '%Y-%m-%d %H:%i:%s'), '') AS updated
		FROM storing_autowa sa
		WHERE sa.tgl BETWEEN ? AND ?
		ORDER BY sa.tgl DESC, sa.id DESC
	`, tglAwal, tglAkhir).Scan(&items).Error
	if err != nil {
		return nil, err
	}

	if r.dbHo == nil || len(items) == 0 {
		return items, nil
	}

	// Kumpulkan nopol unik untuk lookup ke workshop.vehicles (dbHo)
	seen := make(map[string]bool)
	var nopols []string
	var compactNopols []string
	for _, it := range items {
		np := strings.TrimSpace(it.Nopol)
		if np == "" {
			continue
		}
		if !seen[np] {
			seen[np] = true
			nopols = append(nopols, np)
		}
		compact := strings.ReplaceAll(strings.ToUpper(np), " ", "")
		if compact != "" && !seen["c:"+compact] {
			seen["c:"+compact] = true
			compactNopols = append(compactNopols, compact)
		}
	}

	if len(nopols) == 0 {
		return items, nil
	}

	type vehicleInfo struct {
		PlateNumber string `gorm:"column:plate_number"`
		TypeValue   string `gorm:"column:type_value"`
		PlannerName string `gorm:"column:planner_name"`
	}
	var vehicles []vehicleInfo
	err = r.dbHo.Raw(`
		SELECT
			COALESCE(plate_number, '') AS plate_number,
			COALESCE(type_value, '') AS type_value,
			COALESCE(JSON_UNQUOTE(JSON_EXTRACT(data, '$.planner.name')), '') AS planner_name
		FROM vehicles
		WHERE plate_number IN ? OR REPLACE(UPPER(COALESCE(plate_number, '')), ' ', '') IN ?
	`, nopols, compactNopols).Scan(&vehicles).Error
	if err != nil {
		// Jangan gagal total jika lookup workshop.vehicles bermasalah; kembalikan data storing_autowa saja.
		return items, nil
	}

	byExact := make(map[string]vehicleInfo, len(vehicles))
	byCompact := make(map[string]vehicleInfo, len(vehicles))
	for _, v := range vehicles {
		byExact[strings.TrimSpace(v.PlateNumber)] = v
		compact := strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(v.PlateNumber)), " ", "")
		if compact != "" {
			byCompact[compact] = v
		}
	}

	for i := range items {
		np := strings.TrimSpace(items[i].Nopol)
		if np == "" {
			continue
		}
		v, ok := byExact[np]
		if !ok {
			compact := strings.ReplaceAll(strings.ToUpper(np), " ", "")
			v, ok = byCompact[compact]
		}
		if !ok {
			continue
		}
		items[i].TipeUnit = v.TypeValue
		if strings.TrimSpace(items[i].Planner) == "" {
			pn := strings.TrimSpace(v.PlannerName)
			if strings.EqualFold(pn, "null") {
				pn = ""
			}
			items[i].Planner = pn
		}
	}

	return items, nil
}

func (r *dataStoringRepository) UpdateMekanik(id int, mekanik string, mulai, selesai *string, updatedBy string) error {
	res := r.dbCsv.Exec(`
		UPDATE storing_autowa
		SET mekanik = ?, mulai = ?, selesai = ?, updatedby = ?, updated = NOW()
		WHERE id = ?
	`, mekanik, mulai, selesai, updatedBy, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		var cnt int64
		if err := r.dbCsv.Raw(`SELECT COUNT(*) FROM storing_autowa WHERE id = ?`, id).Scan(&cnt).Error; err != nil {
			return err
		}
		if cnt == 0 {
			return gorm.ErrRecordNotFound
		}
	}
	return nil
}
