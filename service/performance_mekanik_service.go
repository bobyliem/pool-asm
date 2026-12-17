package service

import (
	"asm/models"
	"asm/repository"
)

type PerformanceMekanikService interface {
	GetSummary(tglAwal, tglAkhir, area string) ([]models.PerformanceMekanikRow, error)
	GetDetail(site, mekanik, tglAwal, tglAkhir string) ([]models.PerformanceMekanikDetailItem, error)
}

type performanceMekanikService struct {
	repo repository.PerformanceMekanikRepository
}

func NewPerformanceMekanikService(repo repository.PerformanceMekanikRepository) PerformanceMekanikService {
	return &performanceMekanikService{repo: repo}
}

func (s *performanceMekanikService) GetSummary(tglAwal, tglAkhir, area string) ([]models.PerformanceMekanikRow, error) {
	return s.repo.GetSummary(tglAwal, tglAkhir, area)
}

func (s *performanceMekanikService) GetDetail(site, mekanik, tglAwal, tglAkhir string) ([]models.PerformanceMekanikDetailItem, error) {
	return s.repo.GetDetail(site, mekanik, tglAwal, tglAkhir)
}
