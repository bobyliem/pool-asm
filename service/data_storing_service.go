package service

import (
	"asm/models"
	"asm/repository"
	"errors"
	"strings"
	"time"
)

type DataStoringService interface {
	GetData(tglAwal, tglAkhir string) ([]models.DataStoringItem, string, string, error)
	UpdateMekanik(id int, mekanik, mulai, selesai, updatedBy string) error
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

func parseStoringDateTime(raw string) (*time.Time, *string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil, nil
	}
	layouts := []string{
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			formatted := t.Format("2006-01-02 15:04:05")
			return &t, &formatted, nil
		}
	}
	return nil, nil, errors.New("format tanggal/waktu tidak valid")
}

func (s *dataStoringService) UpdateMekanik(id int, mekanik, mulai, selesai, updatedBy string) error {
	if id <= 0 {
		return errors.New("ID data storing tidak valid")
	}
	mek := strings.TrimSpace(mekanik)
	if len([]rune(mek)) > 100 {
		return errors.New("Nama mekanik maksimal 100 karakter")
	}

	mulaiTime, mulaiStr, err := parseStoringDateTime(mulai)
	if err != nil {
		return errors.New("Format tgl mulai tidak valid")
	}
	selesaiTime, selesaiStr, err := parseStoringDateTime(selesai)
	if err != nil {
		return errors.New("Format tgl akhir tidak valid")
	}
	if mulaiTime != nil && selesaiTime != nil && selesaiTime.Before(*mulaiTime) {
		return errors.New("Tgl akhir tidak boleh lebih awal dari tgl mulai")
	}

	by := strings.TrimSpace(updatedBy)
	if len([]rune(by)) > 50 {
		by = string([]rune(by)[:50])
	}
	return s.repo.UpdateMekanik(id, mek, mulaiStr, selesaiStr, by)
}
