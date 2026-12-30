package service

import (
	"asm/models"
	"asm/repository"
	"strings"
	"time"
)

type DataStoringService interface {
	GetData(tglAwal, tglAkhir string) ([]models.DataStoringItem, string, string, error)
}

type dataStoringService struct {
	repo repository.DataStoringRepository
}

func NewDataStoringService(repo repository.DataStoringRepository) DataStoringService {
	return &dataStoringService{repo: repo}
}

func normalizeStoringDateParam(raw, fallback string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 10 {
		s = s[:10]
	}
	if _, err := time.Parse("2006-01-02", s); err == nil {
		return s
	}
	return fallback
}

func (s *dataStoringService) GetData(tglAwal, tglAkhir string) ([]models.DataStoringItem, string, string, error) {
	today := time.Now().Format("2006-01-02")
	awal := normalizeStoringDateParam(tglAwal, today)
	akhir := normalizeStoringDateParam(tglAkhir, awal)
	if awal > akhir {
		awal, akhir = akhir, awal
	}
	items, err := s.repo.GetData(awal, akhir)
	if err != nil {
		return nil, awal, akhir, err
	}
	return items, awal, akhir, nil
}
