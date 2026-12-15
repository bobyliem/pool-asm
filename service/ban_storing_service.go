package service

import (
	"fmt"
	"strings"
	"time"

	"asm/models"
	"asm/repository"
)

type BanStoringService interface {
	GetAll(site, search string) ([]models.BanStoringCardItem, error)
	GetOptions() (*models.BanStoringOptionsResponse, error)
	GetLogs(banStoringID uint64) ([]models.BanStoringLog, error)
	GetSummary(tglAwal, tglAkhir, site string) ([]models.BanStoringSummaryItem, error)
	GetSummaryDetail(tglAwal, tglAkhir, site, ukuran string) ([]models.BanStoringSummaryDetailItem, error)
	Create(req *models.BanStoringCreateRequest, actorName string) (*models.BanStoring, error)
	Mutasi(id uint64, req *models.BanStoringUpdateRequest, actorName string) (*models.BanStoring, error)
}

type banStoringService struct {
	repo repository.BanStoringRepository
}

func NewBanStoringService(repo repository.BanStoringRepository) BanStoringService {
	return &banStoringService{repo: repo}
}

var allowedLocationTypes = map[string]bool{
	"GUDANG":        true,
	"SITE_LAIN":     true,
	"UNIT_STORING":  true,
	"UNIT_TERPAKAI": true,
}

var allowedUpdateActions = map[string]bool{
	"IN_GUDANG":         true,
	"OUT_PINDAH_SITE":   true,
	"OUT_UNIT_STORING":  true,
	"OUT_DIPAKAI":       true,
	"BUANG_UNAVAILABLE": true,
}

func (s *banStoringService) GetAll(site, search string) ([]models.BanStoringCardItem, error) {
	return s.repo.GetAll(site, search)
}

func (s *banStoringService) GetOptions() (*models.BanStoringOptionsResponse, error) {
	return s.repo.GetOptions()
}

func (s *banStoringService) GetLogs(banStoringID uint64) ([]models.BanStoringLog, error) {
	return s.repo.GetLogs(banStoringID)
}

func normalizeSummaryDate(raw string, fallback time.Time) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback.Format("2006-01-02"), nil
	}
	for _, layout := range []string{"2006-01-02", "02-Jan-2006", "2-Jan-2006"} {
		if t, err := time.ParseInLocation(layout, trimmed, time.Local); err == nil {
			return t.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("format tanggal tidak valid: %s (gunakan YYYY-MM-DD atau DD-Mon-YYYY)", trimmed)
}

func (s *banStoringService) GetSummary(tglAwal, tglAkhir, site string) ([]models.BanStoringSummaryItem, error) {
	now := time.Now()
	awal, err := normalizeSummaryDate(tglAwal, now)
	if err != nil {
		return nil, err
	}
	akhir, err := normalizeSummaryDate(tglAkhir, now)
	if err != nil {
		return nil, err
	}
	return s.repo.GetSummary(awal, akhir, strings.TrimSpace(site))
}

func (s *banStoringService) GetSummaryDetail(tglAwal, tglAkhir, site, ukuran string) ([]models.BanStoringSummaryDetailItem, error) {
	now := time.Now()
	awal, err := normalizeSummaryDate(tglAwal, now)
	if err != nil {
		return nil, err
	}
	akhir, err := normalizeSummaryDate(tglAkhir, now)
	if err != nil {
		return nil, err
	}
	site = strings.TrimSpace(site)
	ukuran = strings.TrimSpace(ukuran)
	if site == "" || ukuran == "" {
		return nil, fmt.Errorf("site dan ukuran wajib diisi")
	}
	return s.repo.GetSummaryDetail(awal, akhir, site, ukuran)
}

func (s *banStoringService) Create(req *models.BanStoringCreateRequest, actorName string) (*models.BanStoring, error) {
	req.Site = strings.TrimSpace(req.Site)
	exists, err := s.repo.SiteExists(req.Site)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("Site tidak valid atau belum terdaftar di ban_storing_site: %s", req.Site)
	}
	req.SourceType = strings.TrimSpace(req.SourceType)
	if !allowedLocationTypes[req.SourceType] {
		return nil, fmt.Errorf("Source tidak valid: %s", req.SourceType)
	}
	return s.repo.Create(req, actorName)
}

func (s *banStoringService) Mutasi(id uint64, req *models.BanStoringUpdateRequest, actorName string) (*models.BanStoring, error) {
	req.ActionType = strings.TrimSpace(req.ActionType)
	if !allowedUpdateActions[req.ActionType] {
		return nil, fmt.Errorf("Jenis update tidak valid: %s", req.ActionType)
	}
	req.TargetType = strings.TrimSpace(req.TargetType)
	if !allowedLocationTypes[req.TargetType] {
		return nil, fmt.Errorf("Tipe tujuan tidak valid: %s", req.TargetType)
	}
	return s.repo.Mutasi(id, req, actorName)
}
