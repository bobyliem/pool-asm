package repository

import (
	"strings"

	"asm/models"

	"gorm.io/gorm"
)

// WarehouseStockRepository mengakses tabel whs_stockcard dan workshop.products pada koneksi dbCsv.
type WarehouseStockRepository interface {
	GetStockSites() ([]string, error)
	SearchSkus(site, query string, limit int) ([]models.WarehouseSkuOption, error)
	GetStockCard(site, sku, tglAwal, tglAkhir string) ([]models.StockCardItem, error)
	GetSummaryStock(area, tglAwal, tglAkhir string) ([]models.SummaryStockItem, error)
}

type warehouseStockRepository struct {
	db *gorm.DB
}

// NewWarehouseStockRepository membuat repository Stock Card & Summary Stock berbasis dbCsv.
func NewWarehouseStockRepository(db *gorm.DB) WarehouseStockRepository {
	return &warehouseStockRepository{db: db}
}

func (r *warehouseStockRepository) GetStockSites() ([]string, error) {
	var sites []string
	query := `
		SELECT DISTINCT site
		FROM whs_stockcard
		WHERE site IS NOT NULL AND site <> ''
		ORDER BY site ASC
	`
	if err := r.db.Raw(query).Scan(&sites).Error; err != nil {
		return nil, err
	}
	return sites, nil
}

func (r *warehouseStockRepository) SearchSkus(site, query string, limit int) ([]models.WarehouseSkuOption, error) {
	site = strings.TrimSpace(site)
	query = strings.TrimSpace(query)
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	sql := `
		SELECT sku, COALESCE(MAX(prd), '') AS prd
		FROM whs_stockcard
		WHERE sku IS NOT NULL AND sku <> ''
	`
	var args []interface{}

	if site != "" && strings.ToUpper(site) != "ALL" {
		sql += " AND site = ?"
		args = append(args, site)
	}
	if query != "" {
		like := "%" + query + "%"
		sql += " AND (sku LIKE ? OR prd LIKE ?)"
		args = append(args, like, like)
	}

	sql += " GROUP BY sku ORDER BY sku ASC LIMIT ?"
	args = append(args, limit)

	var items []models.WarehouseSkuOption
	if err := r.db.Raw(sql, args...).Scan(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *warehouseStockRepository) GetStockCard(site, sku, tglAwal, tglAkhir string) ([]models.StockCardItem, error) {
	query := `
		SELECT site
			, sku
			, COALESCE(prd, '') AS prd
			, stock_end + stock_out - stock_in AS stok_awal
			, stock_in AS stok_in
			, stock_out AS stok_out
			, stock_end AS stok_akhir
			, UPPER(COALESCE(kategori, '')) AS kategori
			, COALESCE(trx_no, '') AS trx_no
			, COALESCE(reff_no, '') AS reff_no
			, COALESCE(DATE_FORMAT(created, '%Y-%m-%d %H:%i:%s'), '') AS tanggal
		FROM whs_stockcard
		WHERE sku = ?
			AND site = ?
			AND tgl BETWEEN ? AND ?
		ORDER BY id ASC
	`

	var items []models.StockCardItem
	if err := r.db.Raw(query, sku, site, tglAwal, tglAkhir).Scan(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *warehouseStockRepository) GetSummaryStock(area, tglAwal, tglAkhir string) ([]models.SummaryStockItem, error) {
	area = strings.TrimSpace(area)

	query := `
		SELECT DATE_FORMAT(dt.tgl_awal, '%Y-%m-%d') AS tgl_awal
			, DATE_FORMAT(dt.tgl_akhir, '%Y-%m-%d') AS tgl_akhir
			, dt.site
			, dt.sku
			, COALESCE(dt.prd, '') AS prd
			, mini.stock_end + mini.stock_out - mini.stock_in AS stok_awal
			, dt.stok_in
			, dt.stok_out
			, maxi.stock_end AS stok_akhir
			, IFNULL(prd.averageCost, 0) AS price
		FROM (
			SELECT w.site
				, MIN(w.tgl) AS tgl_awal
				, MAX(w.tgl) AS tgl_akhir
				, w.sku
				, w.prd
				, SUM(w.stock_in) AS stok_in
				, SUM(w.stock_out) AS stok_out
				, MIN(w.id) AS idmin
				, MAX(w.id) AS idmax
			FROM whs_stockcard w
			WHERE (? = '' OR UPPER(?) = 'ALL' OR w.site = ?)
				AND w.tgl BETWEEN ? AND ?
			GROUP BY w.site, w.sku, w.prd
		) AS dt
		LEFT JOIN whs_stockcard mini ON dt.idmin = mini.id
		LEFT JOIN whs_stockcard maxi ON dt.idmax = maxi.id
		LEFT JOIN workshop.products prd ON dt.sku = prd.sku
		WHERE (mini.stock_end + mini.stock_out - mini.stock_in) <> 0
			OR dt.stok_in <> 0
			OR dt.stok_out <> 0
			OR maxi.stock_end <> 0
		ORDER BY dt.site ASC, dt.sku ASC
	`

	var items []models.SummaryStockItem
	if err := r.db.Raw(query, area, area, area, tglAwal, tglAkhir).Scan(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}
