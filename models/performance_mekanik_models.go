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
	Purpose        string `gorm:"column:purpose" json:"purpose"`
	Nopol          string `gorm:"column:nopol" json:"nopol"`
	Nobak          string `gorm:"column:nobak" json:"nobak"`
	Sku            string `gorm:"column:sku" json:"sku"`
	Prd            string `gorm:"column:prd" json:"prd"`
	Notes          string `gorm:"column:notes" json:"notes"`
	Mulai          string `gorm:"column:mulai" json:"mulai"`
	TenggatWkt     string `gorm:"column:tenggatWkt" json:"tenggat_wkt"`
	Selesai        string `gorm:"column:selesai" json:"selesai"`
	Estimasi       *int   `gorm:"column:estimasi" json:"estimasi"`
	DurasiKrj      *int   `gorm:"column:durasiKrj" json:"durasi_krj"`
	NoteMekanik    string `gorm:"column:noteMekanik" json:"note_mekanik"`
	StatusEstimasi string `gorm:"column:status_estimasi" json:"status_estimasi"`
}

// PerformanceMekanikExportRow merepresentasikan 1 baris data mentah untuk export Excel per leader.
type PerformanceMekanikExportRow struct {
	Site        string `gorm:"column:site" json:"site"`
	JnsBengkel  string `gorm:"column:jnsbengkel" json:"jnsbengkel"`
	Leader      string `gorm:"column:leader" json:"leader"`
	Mekanik     string `gorm:"column:mekanik" json:"mekanik"`
	Purpose     string `gorm:"column:purpose" json:"purpose"`
	Nopol       string `gorm:"column:nopol" json:"nopol"`
	NoteMekanik string `gorm:"column:noteMekanik" json:"note_mekanik"`
	Mulai       string `gorm:"column:mulai" json:"mulai"`
	MulaiRaw    string `gorm:"column:mulaiRaw" json:"-"`
	TenggatWkt  string `gorm:"column:tenggatWkt" json:"tenggat_wkt"`
	Selesai     string `gorm:"column:selesai" json:"selesai"`
	WktKrj      *int   `gorm:"column:wktKrj" json:"wkt_krj"`
	Estimasi    *int   `gorm:"column:estimasi" json:"estimasi"`
	Servis      string `gorm:"column:servis" json:"servis"`
	Notes       string `gorm:"column:notes" json:"notes"`
	Urut        int    `gorm:"column:urut" json:"urut"`
}
