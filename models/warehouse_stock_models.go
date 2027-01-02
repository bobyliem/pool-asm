package models

// WarehouseSkuOption merepresentasikan opsi SKU untuk autocomplete filter Stock Card.
type WarehouseSkuOption struct {
	Sku string `json:"sku" gorm:"column:sku"`
	Prd string `json:"prd" gorm:"column:prd"`
}

// StockCardItem merepresentasikan satu baris mutasi pada menu Warehouse -> Stock Card.
type StockCardItem struct {
	Site      string   `json:"site" gorm:"column:site"`
	Sku       string   `json:"sku" gorm:"column:sku"`
	Prd       string   `json:"prd" gorm:"column:prd"`
	StokAwal  *float64 `json:"stok_awal" gorm:"column:stok_awal"`
	StokIn    *float64 `json:"stok_in" gorm:"column:stok_in"`
	StokOut   *float64 `json:"stok_out" gorm:"column:stok_out"`
	StokAkhir *float64 `json:"stok_akhir" gorm:"column:stok_akhir"`
	Kategori  string   `json:"kategori" gorm:"column:kategori"`
	TrxNo     string   `json:"trx_no" gorm:"column:trx_no"`
	ReffNo    string   `json:"reff_no" gorm:"column:reff_no"`
	Tanggal   string   `json:"tanggal" gorm:"column:tanggal"`
}

// StockCardSummary ringkasan periode untuk SKU terpilih pada Stock Card.
type StockCardSummary struct {
	TotalRows        int      `json:"total_rows"`
	StokAwalPeriode  *float64 `json:"stok_awal_periode"`
	TotalIn          float64  `json:"total_in"`
	TotalOut         float64  `json:"total_out"`
	StokAkhirPeriode *float64 `json:"stok_akhir_periode"`
}

// StockCardResponse response API Stock Card.
type StockCardResponse struct {
	Status     string           `json:"status"`
	Site       string           `json:"site"`
	Sku        string           `json:"sku"`
	TglAwal    string           `json:"tgl_awal"`
	TglAkhir   string           `json:"tgl_akhir"`
	Summary    StockCardSummary `json:"summary"`
	Data       []StockCardItem  `json:"data"`
	LastUpdate string           `json:"last_update"`
}

// SummaryStockItem merepresentasikan satu baris pada menu Warehouse -> Summary Stock.
// Price hanya dipakai di backend untuk menghitung card Rupiah dan tidak dikirim ke datarow JSON.
type SummaryStockItem struct {
	TglAwal   string   `json:"tgl_awal" gorm:"column:tgl_awal"`
	TglAkhir  string   `json:"tgl_akhir" gorm:"column:tgl_akhir"`
	Site      string   `json:"site" gorm:"column:site"`
	Sku       string   `json:"sku" gorm:"column:sku"`
	Prd       string   `json:"prd" gorm:"column:prd"`
	StokAwal  *float64 `json:"stok_awal" gorm:"column:stok_awal"`
	StokIn    *float64 `json:"stok_in" gorm:"column:stok_in"`
	StokOut   *float64 `json:"stok_out" gorm:"column:stok_out"`
	StokAkhir *float64 `json:"stok_akhir" gorm:"column:stok_akhir"`
	Price     float64  `json:"-" gorm:"column:price"`
}

// SummaryStockCardTotals ringkasan nilai Rupiah sebelum datarow pada Summary Stock.
type SummaryStockCardTotals struct {
	TotalItems        int     `json:"total_items"`
	TotalStokAwalRp   float64 `json:"total_stok_awal_rp"`
	TotalInRp         float64 `json:"total_in_rp"`
	TotalOutRp        float64 `json:"total_out_rp"`
	TotalStokAkhirRp  float64 `json:"total_stok_akhir_rp"`
	MissingPriceCount int     `json:"missing_price_count"`
}

// SummaryStockResponse response API Summary Stock.
type SummaryStockResponse struct {
	Status     string                 `json:"status"`
	Area       string                 `json:"area"`
	TglAwal    string                 `json:"tgl_awal"`
	TglAkhir   string                 `json:"tgl_akhir"`
	Summary    SummaryStockCardTotals `json:"summary"`
	Data       []SummaryStockItem     `json:"data"`
	LastUpdate string                 `json:"last_update"`
}
