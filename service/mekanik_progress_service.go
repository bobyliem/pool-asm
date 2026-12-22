package service

import (
	"asm/models"
	"asm/repository"
)

type MekanikProgressService interface {
	GetFilterOptions() (*models.MekanikProgressFilterOptions, error)
	GetData(area, purpose, tglAwal, tglAkhir string) ([]models.MekanikProgressItem, error)
}

type mekanikProgressService struct {
	repo repository.MekanikProgressRepository
}

func NewMekanikProgressService(repo repository.MekanikProgressRepository) MekanikProgressService {
	return &mekanikProgressService{repo: repo}
}

func (s *mekanikProgressService) GetFilterOptions() (*models.MekanikProgressFilterOptions, error) {
	return s.repo.GetFilterOptions()
}

func (s *mekanikProgressService) GetData(area, purpose, tglAwal, tglAkhir string) ([]models.MekanikProgressItem, error) {
	return s.repo.GetData(area, purpose, tglAwal, tglAkhir)
}
