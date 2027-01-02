package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"asm/models"
	"asm/repository"
)

// ErrInvalidWarehouseParam menandakan input parameter query tidak valid (400).
var ErrInvalidWarehouseParam = errors.New("invalid warehouse parameter")

// WarehouseStockService menyediakan logika bisnis untuk Stock Card dan Summary Stock.
type WarehouseStockService interface {
	GetStockSites() ([]string, error)
	SearchSkus(site, query string, limit int) ([]models.WarehouseSkuOption, error)
	GetStockCard(site, sku, tglAwal, tglAkhir string) (*models.StockCardResponse, error)
	GetSummaryStock(area, tglAwal, tglAkhir string) (*models.SummaryStockResponse, error)
}

type warehouseStockService struct {
	repo repository.WarehouseStockRepository
}

// NewWarehouseStockService membuat service Stock Card & Summary Stock.
func NewWarehouseStockService(repo repository.WarehouseStockRepository) WarehouseStockService {
	return &warehouseStockService{repo: repo}
}

func (s *warehouseStockService) GetStockSites() ([]string, error) {
	sites, err := s.repo.GetStockSites()
	if err != nil {
		return nil, err
	}
	if sites == nil {
		sites = []string{}
	}
	return sites, nil
}

func (s *warehouseStockService) SearchSkus(site, query string, limit int) ([]models.WarehouseSkuOption, error) {
	items, err := s.repo.SearchSkus(site, query, limit)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []models.WarehouseSkuOption{}
	}
	return items, nil
}

func (s *warehouseStockService) GetStockCard(site, sku, tglAwal, tglAkhir string) (*models.StockCardResponse, error) {
	site = strings.TrimSpace(site)
	sku = strings.TrimSpace(sku)
	if site == "" || sku == "" {
		return nil, fmt.Errorf("%w: site dan sku wajib diisi", ErrInvalidWarehouseParam)
	}

	startDate, endDate, err := normalizeWarehouseDateRange(tglAwal, tglAkhir)
	if err != nil {
		return nil, err
	}

	items, err := s.repo.GetStockCard(site, sku, startDate, endDate)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []models.StockCardItem{}
	}

	summary := models.StockCardSummary{
		TotalRows: len(items),
	}
	if len(items) > 0 {
		summary.StokAwalPeriode = items[0].StokAwal
		summary.StokAkhirPeriode = items[len(items)-1].StokAkhir
	}
	for _, it := range items {
		summary.TotalIn += derefWarehouseFloat(it.StokIn)
		summary.TotalOut += derefWarehouseFloat(it.StokOut)
	}

	return &models.StockCardResponse{
		Status:     "success",
		Site:       site,
		Sku:        sku,
		TglAwal:    startDate,
		TglAkhir:   endDate,
		Summary:    summary,
		Data:       items,
		LastUpdate: formatWarehouseWIBNow(),
	}, nil
}

func (s *warehouseStockService) GetSummaryStock(area, tglAwal, tglAkhir string) (*models.SummaryStockResponse, error) {
	area = strings.TrimSpace(area)
	if area == "" {
		area = "ALL"
	}

	startDate, endDate, err := normalizeWarehouseDateRange(tglAwal, tglAkhir)
	if err != nil {
		return nil, err
	}

	items, err := s.repo.GetSummaryStock(area, startDate, endDate)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []models.SummaryStockItem{}
	}

	summary := models.SummaryStockCardTotals{
		TotalItems: len(items),
	}
	for _, it := range items {
		summary.TotalStokAwalRp += derefWarehouseFloat(it.StokAwal) * it.Price
		summary.TotalInRp += derefWarehouseFloat(it.StokIn) * it.Price
		summary.TotalOutRp += derefWarehouseFloat(it.StokOut) * it.Price
		summary.TotalStokAkhirRp += derefWarehouseFloat(it.StokAkhir) * it.Price
		if it.Price == 0 {
			summary.MissingPriceCount++
		}
	}

	return &models.SummaryStockResponse{
		Status:     "success",
		Area:       area,
		TglAwal:    startDate,
		TglAkhir:   endDate,
		Summary:    summary,
		Data:       items,
		LastUpdate: formatWarehouseWIBNow(),
	}, nil
}

func normalizeWarehouseDateRange(tglAwal, tglAkhir string) (string, string, error) {
	now := time.Now()
	defaultStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
	defaultEnd := now.Format("2006-01-02")

	startStr := strings.TrimSpace(tglAwal)
	if startStr == "" {
		startStr = defaultStart
	}
	endStr := strings.TrimSpace(tglAkhir)
	if endStr == "" {
		endStr = defaultEnd
	}

	startParsed, err := parseWarehouseDate(startStr)
	if err != nil {
		return "", "", fmt.Errorf("%w: format tgl_awal tidak valid (%s)", ErrInvalidWarehouseParam, startStr)
	}
	endParsed, err := parseWarehouseDate(endStr)
	if err != nil {
		return "", "", fmt.Errorf("%w: format tgl_akhir tidak valid (%s)", ErrInvalidWarehouseParam, endStr)
	}
	if startParsed.After(endParsed) {
		return "", "", fmt.Errorf("%w: tgl_awal tidak boleh lebih besar dari tgl_akhir", ErrInvalidWarehouseParam)
	}

	return startParsed.Format("2006-01-02"), endParsed.Format("2006-01-02"), nil
}

func parseWarehouseDate(val string) (time.Time, error) {
	layouts := []string{"2006-01-02", "02-Jan-2006", "2-Jan-2006"}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, val); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date: %s", val)
}

func derefWarehouseFloat(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func formatWarehouseWIBNow() string {
	now := time.Now()
	indonesianMonths := []string{
		"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des",
	}
	return fmt.Sprintf("%02d %s %d %02d:%02d:%02d WIB",
		now.Day(), indonesianMonths[int(now.Month())], now.Year(),
		now.Hour(), now.Minute(), now.Second())
}
