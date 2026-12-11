package service

import (
	"testing"

	"asm/models"
)

type mockBanStoringRepo struct {
	createdReq *models.BanStoringCreateRequest
	mutasiReq  *models.BanStoringUpdateRequest
}

func (m *mockBanStoringRepo) GetAll(site, search string) ([]models.BanStoringCardItem, error) {
	return nil, nil
}
func (m *mockBanStoringRepo) GetOptions() (*models.BanStoringOptionsResponse, error) {
	return &models.BanStoringOptionsResponse{}, nil
}
func (m *mockBanStoringRepo) SiteExists(site string) (bool, error) {
	return site == "Cicangkal" || site == "Cilegon" || site == "Lampung", nil
}
func (m *mockBanStoringRepo) GetLogs(banStoringID uint64) ([]models.BanStoringLog, error) {
	return nil, nil
}
func (m *mockBanStoringRepo) Create(req *models.BanStoringCreateRequest, actorName string) (*models.BanStoring, error) {
	m.createdReq = req
	return &models.BanStoring{ID: 1, Site: req.Site, Sn: req.Sn, Statuss: "AVAILABLE"}, nil
}
func (m *mockBanStoringRepo) Mutasi(id uint64, req *models.BanStoringUpdateRequest, actorName string) (*models.BanStoring, error) {
	m.mutasiReq = req
	return &models.BanStoring{ID: id, Statuss: "AVAILABLE"}, nil
}

func TestBanStoringServiceValidation(t *testing.T) {
	repo := &mockBanStoringRepo{}
	svc := NewBanStoringService(repo)

	// Invalid site should fail
	_, err := svc.Create(&models.BanStoringCreateRequest{
		Site:           "Jakarta",
		Sku:            1,
		Sn:             "SN999",
		UkuranJenisBan: 1,
		Velg:           1,
		SourceType:     "GUDANG",
		SourceRef:      "Gudang Utama",
	}, "tester")
	if err == nil {
		t.Fatal("expected error for invalid site")
	}

	// Valid create should pass
	created, err := svc.Create(&models.BanStoringCreateRequest{
		Site:           "Cicangkal",
		Sku:            1,
		Sn:             "SN999",
		UkuranJenisBan: 1,
		Velg:           1,
		SourceType:     "GUDANG",
		SourceRef:      "Gudang Utama",
	}, "tester")
	if err != nil {
		t.Fatalf("unexpected error on valid create: %v", err)
	}
	if created.Statuss != "AVAILABLE" {
		t.Fatalf("expected AVAILABLE, got %s", created.Statuss)
	}

	// CREATE_MASUK should be rejected in Mutasi
	_, err = svc.Mutasi(1, &models.BanStoringUpdateRequest{
		ActionType: "CREATE_MASUK",
		TargetType: "GUDANG",
		TargetRef:  "Gudang",
	}, "tester")
	if err == nil {
		t.Fatal("expected error when using CREATE_MASUK in Mutasi")
	}

	// OUT_PINDAH_SITE should pass validation
	_, err = svc.Mutasi(1, &models.BanStoringUpdateRequest{
		ActionType: "OUT_PINDAH_SITE",
		TargetType: "SITE_LAIN",
		TargetRef:  "Site Cilegon",
	}, "tester")
	if err != nil {
		t.Fatalf("unexpected error on OUT_PINDAH_SITE: %v", err)
	}
}
