package models

// PerformanceMekanikRow merepresentasikan 1 baris ringkasan performa per site & mekanik (#DATAROW).
type PerformanceMekanikRow struct {
	Site           string  `gorm:"column:site" json:"site"`
	Leader         string  `gorm:"column:leader" json:"leader"`
	Mekanik        string  `gorm:"column:mekanik" json:"mekanik"`
	Divisi         string  `gorm:"column:divisi" json:"divisi"`
	TotalPekerjaan int     `gorm:"column:totalPekerjaan" json:"total_pekerjaan"`
	Lewat          int     `gorm:"column:lewat" json:"lewat"`
	Sesuai         int     `gorm:"column:sesuai" json:"sesuai"`
	Belum          int     `gorm:"column:belum" json:"belum"`
	PersenSelesai  float64 `gorm:"column:persenSelesai" json:"persen_selesai"`
}

// PerformanceMekanikDetailItem merepresentasikan 1 baris detail pekerjaan mekanik (#DETAIL).
type PerformanceMekanikDetailItem struct {
	Site           string `gorm:"column:site" json:"site"`
	Mekanik        string `gorm:"column:mekanik" json:"mekanik"`
	Spk            string `gorm:"column:spk" json:"spk"`
	Nopol          string `gorm:"column:nopol" json:"nopol"`
	Nobak          string `gorm:"column:nobak" json:"nobak"`
	Sku            string `gorm:"column:sku" json:"sku"`
	Prd            string `gorm:"column:prd" json:"prd"`
	Mulai          string `gorm:"column:mulai" json:"mulai"`
	Selesai        string `gorm:"column:selesai" json:"selesai"`
	Estimasi       *int   `gorm:"column:estimasi" json:"estimasi"`
	DurasiKrj      *int   `gorm:"column:durasiKrj" json:"durasi_krj"`
	StatusEstimasi string `gorm:"column:status_estimasi" json:"status_estimasi"`
}
