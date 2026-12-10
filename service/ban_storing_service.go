package service

import (
	"fmt"
	"strings"

	"asm/models"
	"asm/repository"
)

type BanStoringService interface {
	GetAll(site, search string) ([]models.BanStoringCardItem, error)
	GetOptions() (*models.BanStoringOptionsResponse, error)
	GetLogs(banStoringID uint64) ([]models.BanStoringLog, error)
	Create(req *models.BanStoringCreateRequest, actorName string) (*models.BanStoring, error)
	Mutasi(id uint64, req *models.BanStoringUpdateRequest, actorName string) (*models.BanStoring, error)
}

type banStoringService struct {
	repo repository.BanStoringRepository
}

func NewBanStoringService(repo repository.BanStoringRepository) BanStoringService {
	return &banStoringService{repo: repo}
}

var allowedSites = map[string]bool{
	"Cicangkal": true,
	"Cilegon":   true,
	"Lampung":   true,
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

func (s *banStoringService) Create(req *models.BanStoringCreateRequest, actorName string) (*models.BanStoring, error) {
	req.Site = strings.TrimSpace(req.Site)
	if !allowedSites[req.Site] {
		return nil, fmt.Errorf("Site tidak valid: %s (harus Cicangkal, Cilegon, atau Lampung)", req.Site)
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
