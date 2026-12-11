package repository

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"asm/models"

	"gorm.io/gorm"
)

type BanStoringRepository interface {
	GetAll(site, search string) ([]models.BanStoringCardItem, error)
	GetOptions() (*models.BanStoringOptionsResponse, error)
	SiteExists(site string) (bool, error)
	GetLogs(banStoringID uint64) ([]models.BanStoringLog, error)
	Create(req *models.BanStoringCreateRequest, actorName string) (*models.BanStoring, error)
	Mutasi(id uint64, req *models.BanStoringUpdateRequest, actorName string) (*models.BanStoring, error)
}

type banStoringRepository struct {
	db *gorm.DB
}

func NewBanStoringRepository(db *gorm.DB) BanStoringRepository {
	return &banStoringRepository{db: db}
}

func (r *banStoringRepository) GetAll(site, search string) ([]models.BanStoringCardItem, error) {
	items := make([]models.BanStoringCardItem, 0)

	query := `
		SELECT
			bs.id,
			COALESCE(bs.site, '') AS site,
			bs.sn,
			bs.sku,
			COALESCE(sk.sku, '') AS sku_name,
			bs.ukuran_jenis_ban,
			COALESCE(uk.ukuran, '') AS ukuran_name,
			bs.velg,
			COALESCE(vl.velg, '') AS velg_name,
			bs.source_type,
			bs.source_ref,
			bs.current_location_type,
			bs.current_location_ref,
			bs.statuss,
			bs.active_nopol,
			bs.active_borrowed_at,
			bs.scrap_reason,
			COALESCE((
				SELECT l.action_type
				FROM ban_storing_logs l
				WHERE l.ban_storing_id = bs.id
				ORDER BY l.id DESC
				LIMIT 1
			), '') AS last_action_type,
			bs.created_at,
			bs.updated_at
		FROM ban_storing bs
		LEFT JOIN ban_storing_sku sk ON sk.id = bs.sku
		LEFT JOIN ban_storing_ukuran uk ON uk.id = bs.ukuran_jenis_ban
		LEFT JOIN ban_storing_velg vl ON vl.id = bs.velg
		WHERE 1=1
	`

	var args []interface{}
	trimmedSite := strings.TrimSpace(site)
	isSpecificSite := trimmedSite != "" && strings.ToUpper(trimmedSite) != "ALL"
	if isSpecificSite {
		query += ` AND (
			UPPER(TRIM(COALESCE(bs.site, ''))) = UPPER(?)
			OR (
				bs.statuss = 'AVAILABLE'
				AND UPPER(TRIM(COALESCE(bs.current_location_type, ''))) = 'SITE_LAIN'
				AND UPPER(TRIM(COALESCE(bs.current_location_ref, ''))) = UPPER(?)
			)
		)`
		args = append(args, trimmedSite, trimmedSite)

	}

	trimmedSearch := strings.TrimSpace(search)
	if trimmedSearch != "" {
		likePattern := "%" + trimmedSearch + "%"
		query += ` AND (
			bs.sn LIKE ?
			OR COALESCE(sk.sku, '') LIKE ?
			OR COALESCE(uk.ukuran, '') LIKE ?
			OR COALESCE(vl.velg, '') LIKE ?
			OR COALESCE(bs.active_nopol, '') LIKE ?
			OR COALESCE(bs.current_location_ref, '') LIKE ?
		)`
		args = append(args, likePattern, likePattern, likePattern, likePattern, likePattern, likePattern)
	}

	query += `
		ORDER BY
			FIELD(bs.statuss, 'AVAILABLE', 'ON_STORING', 'USED', 'UNAVAILABLE'),
			bs.active_borrowed_at IS NULL ASC,
			bs.active_borrowed_at ASC,
			bs.updated_at DESC,
			bs.id DESC
	`

	if err := r.db.Raw(query, args...).Scan(&items).Error; err != nil {
		return nil, err
	}

	now := time.Now()
	todayDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)

	for i := range items {
		if items[i].ActiveBorrowedAt != nil {
			b := items[i].ActiveBorrowedAt.In(time.Local)
			borrowedDate := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.Local)
			days := int(todayDate.Sub(borrowedDate).Hours() / 24)
			if days < 0 {
				days = 0
			}
			items[i].BorrowedDays = days
			items[i].HasBorrowedDays = true

			if strings.EqualFold(items[i].Statuss, "USED") {
				items[i].ActiveBorrowedAtFmt = items[i].ActiveBorrowedAt.Format("02-Jan-06")
			} else {
				items[i].ActiveBorrowedAtFmt = items[i].ActiveBorrowedAt.Format("02-Jan-06 15:04")
			}
		}
		if strings.EqualFold(items[i].Statuss, "AVAILABLE") &&
			(strings.EqualFold(items[i].LastActionType, "OUT_PINDAH_SITE") || strings.EqualFold(items[i].CurrentLocationType, "SITE_LAIN")) {
			items[i].IsPindahSite = true
		}
		if isSpecificSite && !strings.EqualFold(strings.TrimSpace(items[i].Site), trimmedSite) {
			items[i].IsReadOnly = true
		}
	}

	statusRank := func(s string) int {
		switch strings.ToUpper(s) {
		case "AVAILABLE":
			return 0
		case "ON_STORING":
			return 1
		case "USED":
			return 2
		case "UNAVAILABLE":
			return 3
		default:
			return 4
		}
	}

	sort.SliceStable(items, func(i, j int) bool {
		ri, rj := statusRank(items[i].Statuss), statusRank(items[j].Statuss)
		if ri != rj {
			return ri < rj
		}
		if ri == 0 && items[i].IsPindahSite != items[j].IsPindahSite {
			return !items[i].IsPindahSite
		}
		return false
	})

	return items, nil
}

func (r *banStoringRepository) SiteExists(site string) (bool, error) {
	var cnt int64
	err := r.db.Model(&models.BanStoringSite{}).
		Where("LOWER(TRIM(COALESCE(site, ''))) = LOWER(?)", strings.TrimSpace(site)).
		Count(&cnt).Error
	return cnt > 0, err
}

func (r *banStoringRepository) GetOptions() (*models.BanStoringOptionsResponse, error) {
	var siteRows []models.BanStoringSite
	if err := r.db.Where("site IS NOT NULL AND TRIM(site) != ''").Order("id ASC").Find(&siteRows).Error; err != nil {
		return nil, err
	}
	sites := make([]string, 0, len(siteRows))
	for _, s := range siteRows {
		sites = append(sites, strings.TrimSpace(s.Site))
	}
	var skus []models.BanStoringSku
	if err := r.db.Order("sku ASC, id ASC").Find(&skus).Error; err != nil {
		return nil, err
	}

	var ukurans []models.BanStoringUkuran
	if err := r.db.Order("id ASC").Find(&ukurans).Error; err != nil {
		return nil, err
	}

	var velgs []models.BanStoringVelg
	if err := r.db.Order("id ASC").Find(&velgs).Error; err != nil {
		return nil, err
	}

	return &models.BanStoringOptionsResponse{
		Sites:       sites,
		Skus:        skus,
		Ukurans:     ukurans,
		Velgs:       velgs,
		SourceTypes: []string{"GUDANG", "SITE_LAIN", "UNIT_STORING", "UNIT_TERPAKAI"},
		ActionTypes: []string{"IN_GUDANG", "OUT_PINDAH_SITE", "OUT_UNIT_STORING", "OUT_DIPAKAI", "BUANG_UNAVAILABLE"},
	}, nil
}

func (r *banStoringRepository) GetLogs(banStoringID uint64) ([]models.BanStoringLog, error) {
	var logs []models.BanStoringLog
	err := r.db.Where("ban_storing_id = ?", banStoringID).
		Order("created_at DESC, id DESC").
		Find(&logs).Error
	if err != nil {
		return nil, err
	}
	return logs, nil
}

func (r *banStoringRepository) Create(req *models.BanStoringCreateRequest, actorName string) (*models.BanStoring, error) {
	sn := strings.TrimSpace(req.Sn)
	if sn == "" {
		return nil, errors.New("SN wajib diisi")
	}

	site := strings.TrimSpace(req.Site)
	if site == "" {
		site = "Cicangkal"
	}

	sourceRef := strings.TrimSpace(req.SourceRef)
	if sourceRef == "" {
		return nil, errors.New("Source Ref wajib diisi")
	}

	if actorName == "" {
		actorName = "System"
	}

	var createdItem models.BanStoring

	err := r.db.Transaction(func(tx *gorm.DB) error {
		// Validasi SN unik (case-insensitive)
		var dupCount int64
		if err := tx.Model(&models.BanStoring{}).
			Where("LOWER(TRIM(sn)) = LOWER(?)", sn).
			Count(&dupCount).Error; err != nil {
			return err
		}
		if dupCount > 0 {
			return fmt.Errorf("SN '%s' sudah terdaftar di database Ban Storing", sn)
		}

		// Validasi master SKU, Ukuran, Velg
		var skuCnt, ukCnt, vlCnt int64
		if err := tx.Model(&models.BanStoringSku{}).Where("id = ?", req.Sku).Count(&skuCnt).Error; err != nil {
			return err
		}
		if skuCnt == 0 {
			return errors.New("SKU tidak ditemukan pada master data")
		}
		if err := tx.Model(&models.BanStoringUkuran{}).Where("id = ?", req.UkuranJenisBan).Count(&ukCnt).Error; err != nil {
			return err
		}
		if ukCnt == 0 {
			return errors.New("Ukuran ban tidak ditemukan pada master data")
		}
		if err := tx.Model(&models.BanStoringVelg{}).Where("id = ?", req.Velg).Count(&vlCnt).Error; err != nil {
			return err
		}
		if vlCnt == 0 {
			return errors.New("Velg tidak ditemukan pada master data")
		}

		now := time.Now()
		createdItem = models.BanStoring{
			Site:                site,
			Sn:                  sn,
			Sku:                 req.Sku,
			UkuranJenisBan:      req.UkuranJenisBan,
			Velg:                req.Velg,
			SourceType:          req.SourceType,
			SourceRef:           sourceRef,
			CurrentLocationType: "GUDANG",
			CurrentLocationRef:  "GUDANG",
			Statuss:             "AVAILABLE",
			CreatedAt:           now,
			UpdatedAt:           now,
		}

		if err := tx.Create(&createdItem).Error; err != nil {
			return err
		}

		toLoc := "GUDANG: GUDANG"
		var notesPtr *string
		if trimmedNotes := strings.TrimSpace(req.Notes); trimmedNotes != "" {
			notesPtr = &trimmedNotes
		}

		logEntry := models.BanStoringLog{
			BanStoringID: createdItem.ID,
			Sn:           createdItem.Sn,
			ActionType:   "CREATE_MASUK",
			FromLocation: nil,
			ToLocation:   &toLoc,
			Notes:        notesPtr,
			ActorName:    actorName,
			CreatedAt:    now,
		}

		return tx.Create(&logEntry).Error
	})

	if err != nil {
		return nil, err
	}

	return &createdItem, nil
}

func parseFlexibleDateTime(val string) (*time.Time, error) {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return nil, nil
	}

	layouts := []string{
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	}

	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, trimmed, time.Local); err == nil {
			return &t, nil
		}
	}

	return nil, fmt.Errorf("format tanggal tidak valid: %s", trimmed)
}

func strPtrIfNonEmpty(s string) *string {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	return &t
}

func (r *banStoringRepository) Mutasi(id uint64, req *models.BanStoringUpdateRequest, actorName string) (*models.BanStoring, error) {
	if actorName == "" {
		actorName = "System"
	}

	targetType := strings.TrimSpace(req.TargetType)
	targetRef := strings.TrimSpace(req.TargetRef)
	if targetType == "" || targetRef == "" {
		return nil, errors.New("Tipe lokasi dan Source Ref wajib diisi")
	}

	borrowedAt, err := parseFlexibleDateTime(req.BorrowedAt)
	if err != nil {
		return nil, err
	}
	dueAt, err := parseFlexibleDateTime(req.DueAt)
	if err != nil {
		return nil, err
	}
	returnedAt, err := parseFlexibleDateTime(req.ReturnedAt)
	if err != nil {
		return nil, err
	}

	var updatedItem models.BanStoring

	err = r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ?", id).First(&updatedItem).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("data Ban Storing tidak ditemukan")
			}
			return err
		}

		now := time.Now()
		fromLoc := fmt.Sprintf("%s: %s", updatedItem.CurrentLocationType, updatedItem.CurrentLocationRef)
		toLoc := fmt.Sprintf("%s: %s", targetType, targetRef)

		nopolStr := strings.TrimSpace(req.Nopol)
		if nopolStr == "" && (req.ActionType == "OUT_UNIT_STORING" || req.ActionType == "OUT_DIPAKAI") {
			nopolStr = targetRef
		}

		var prevNopol *string
		if updatedItem.ActiveNopol != nil && strings.TrimSpace(*updatedItem.ActiveNopol) != "" {
			prevNopol = updatedItem.ActiveNopol
		}

		// Update field ban_storing sesuai jenis aksi mutasi
		updatedItem.CurrentLocationType = targetType
		updatedItem.CurrentLocationRef = targetRef
		updatedItem.UpdatedAt = now

		logEntry := models.BanStoringLog{
			BanStoringID:     updatedItem.ID,
			Sn:               updatedItem.Sn, // SN diambil dari master ban_storing
			ActionType:       req.ActionType,
			FromLocation:     &fromLoc,
			ToLocation:       &toLoc,
			ReplacedTireSn:   strPtrIfNonEmpty(req.ReplacedTireSn),
			ReplacedTireCond: strPtrIfNonEmpty(req.ReplacedTireCond),
			Notes:            strPtrIfNonEmpty(req.Notes),
			ActorName:        actorName,
			CreatedAt:        now,
		}

		switch req.ActionType {
		case "IN_GUDANG":
			updatedItem.Statuss = "AVAILABLE"
			if nopolStr != "" {
				logEntry.Nopol = &nopolStr
			} else {
				logEntry.Nopol = prevNopol
			}
			if updatedItem.ActiveBorrowedAt != nil {
				logEntry.BorrowedAt = updatedItem.ActiveBorrowedAt
			}
			if returnedAt != nil {
				logEntry.ReturnedAt = returnedAt
			} else {
				logEntry.ReturnedAt = &now
			}
			updatedItem.ActiveNopol = nil
			updatedItem.ActiveBorrowedAt = nil

		case "OUT_PINDAH_SITE":
			// ban_storing.site TIDAK berubah, status jadi AVAILABLE (card merah di UI)
			updatedItem.Statuss = "AVAILABLE"
			updatedItem.ActiveNopol = nil
			updatedItem.ActiveBorrowedAt = nil

		case "OUT_UNIT_STORING", "OUT_DIPAKAI":
			if req.ActionType == "OUT_UNIT_STORING" {
				updatedItem.Statuss = "ON_STORING"
				logEntry.DueAt = dueAt
			} else {
				updatedItem.Statuss = "USED"
			}
			if nopolStr != "" {
				updatedItem.ActiveNopol = &nopolStr
				logEntry.Nopol = &nopolStr
			} else {
				updatedItem.ActiveNopol = nil
			}
			if borrowedAt != nil {
				updatedItem.ActiveBorrowedAt = borrowedAt
				logEntry.BorrowedAt = borrowedAt
			} else {
				updatedItem.ActiveBorrowedAt = &now
				logEntry.BorrowedAt = &now
			}

		case "BUANG_UNAVAILABLE":
			updatedItem.Statuss = "UNAVAILABLE"
			updatedItem.ActiveNopol = nil
			updatedItem.ActiveBorrowedAt = nil
			scrapReason := strings.TrimSpace(req.ScrapReason)
			if scrapReason == "" {
				scrapReason = strings.TrimSpace(req.Notes)
			}
			if scrapReason != "" {
				updatedItem.ScrapReason = &scrapReason
				if logEntry.Notes == nil {
					logEntry.Notes = &scrapReason
				}
			}

		default:
			return fmt.Errorf("jenis update tidak valid: %s", req.ActionType)
		}

		if err := tx.Save(&updatedItem).Error; err != nil {
			return err
		}

		return tx.Create(&logEntry).Error
	})

	if err != nil {
		return nil, err
	}

	return &updatedItem, nil
}
