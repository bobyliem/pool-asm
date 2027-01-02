package service

import (
	"errors"
	"testing"

	"asm/models"
)

type fakeWarehouseStockRepo struct {
	sites       []string
	skus        []models.WarehouseSkuOption
	stockCards  []models.StockCardItem
	summaryRows []models.SummaryStockItem
}

func (f *fakeWarehouseStockRepo) GetStockSites() ([]string, error) {
	return f.sites, nil
}

func (f *fakeWarehouseStockRepo) SearchSkus(site, query string, limit int) ([]models.WarehouseSkuOption, error) {
	return f.skus, nil
}

func (f *fakeWarehouseStockRepo) GetStockCard(site, sku, tglAwal, tglAkhir string) ([]models.StockCardItem, error) {
	return f.stockCards, nil
}

func (f *fakeWarehouseStockRepo) GetSummaryStock(area, tglAwal, tglAkhir string) ([]models.SummaryStockItem, error) {
	return f.summaryRows, nil
}

func floatPtr(v float64) *float64 {
	return &v
}

func TestWarehouseStockService_StockCard(t *testing.T) {
	repo := &fakeWarehouseStockRepo{
		stockCards: []models.StockCardItem{
			{Site: "Cicangkal", Sku: "FLT00048", Prd: "FILTER", StokAwal: floatPtr(-2), StokIn: floatPtr(10), StokOut: floatPtr(0), StokAkhir: floatPtr(8)},
			{Site: "Cicangkal", Sku: "FLT00048", Prd: "FILTER", StokAwal: nil, StokIn: floatPtr(0), StokOut: floatPtr(2), StokAkhir: nil},
			{Site: "Cicangkal", Sku: "FLT00048", Prd: "FILTER", StokAwal: floatPtr(4), StokIn: floatPtr(0), StokOut: floatPtr(0), StokAkhir: floatPtr(4)},
		},
	}
	svc := NewWarehouseStockService(repo)

	// Validasi parameter kosong
	if _, err := svc.GetStockCard("", "FLT00048", "2026-11-01", "2026-12-12"); !errors.Is(err, ErrInvalidWarehouseParam) {
		t.Fatalf("expected ErrInvalidWarehouseParam when site empty, got %v", err)
	}

	// Validasi range tanggal terbalik
	if _, err := svc.GetStockCard("Cicangkal", "FLT00048", "12-Dec-2026", "01-Nov-2026"); !errors.Is(err, ErrInvalidWarehouseParam) {
		t.Fatalf("expected ErrInvalidWarehouseParam when tgl_awal > tgl_akhir, got %v", err)
	}

	// Format UI 01-Nov-2026 .. 12-Dec-2026 harus diterima dan dinormalisasi ke YYYY-MM-DD
	resp, err := svc.GetStockCard("Cicangkal", "FLT00048", "01-Nov-2026", "12-Dec-2026")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.TglAwal != "2026-11-01" || resp.TglAkhir != "2026-12-12" {
		t.Fatalf("unexpected normalized dates: %s .. %s", resp.TglAwal, resp.TglAkhir)
	}
	if resp.Summary.TotalRows != 3 {
		t.Fatalf("expected 3 rows, got %d", resp.Summary.TotalRows)
	}
	if resp.Summary.StokAwalPeriode == nil || *resp.Summary.StokAwalPeriode != -2 {
		t.Fatalf("expected StokAwalPeriode -2, got %v", resp.Summary.StokAwalPeriode)
	}
	if resp.Summary.TotalIn != 10 || resp.Summary.TotalOut != 2 {
		t.Fatalf("expected TotalIn=10 TotalOut=2, got %v / %v", resp.Summary.TotalIn, resp.Summary.TotalOut)
	}
	if resp.Summary.StokAkhirPeriode == nil || *resp.Summary.StokAkhirPeriode != 4 {
		t.Fatalf("expected StokAkhirPeriode 4, got %v", resp.Summary.StokAkhirPeriode)
	}
}

func TestWarehouseStockService_SummaryStockRupiah(t *testing.T) {
	repo := &fakeWarehouseStockRepo{
		summaryRows: []models.SummaryStockItem{
			{
				Site:      "Cicangkal",
				Sku:       "SKU-A",
				StokAwal:  floatPtr(10),
				StokIn:    floatPtr(5),
				StokOut:   floatPtr(3),
				StokAkhir: floatPtr(12),
				Price:     10000,
			},
			{
				Site:      "Cicangkal",
				Sku:       "SKU-B",
				StokAwal:  nil,
				StokIn:    floatPtr(2),
				StokOut:   floatPtr(1),
				StokAkhir: floatPtr(1),
				Price:     0,
			},
		},
	}
	svc := NewWarehouseStockService(repo)

	resp, err := svc.GetSummaryStock("", "01-Dec-2026", "12-Dec-2026")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Area != "ALL" {
		t.Fatalf("expected default area ALL, got %s", resp.Area)
	}
	if resp.Summary.TotalItems != 2 {
		t.Fatalf("expected 2 items, got %d", resp.Summary.TotalItems)
	}
	if resp.Summary.TotalStokAwalRp != 100000 || resp.Summary.TotalInRp != 50000 || resp.Summary.TotalOutRp != 30000 || resp.Summary.TotalStokAkhirRp != 120000 {
		t.Fatalf("unexpected Rp totals: %+v", resp.Summary)
	}
	if resp.Summary.MissingPriceCount != 1 {
		t.Fatalf("expected MissingPriceCount=1, got %d", resp.Summary.MissingPriceCount)
	}
}
