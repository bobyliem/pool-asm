package models

// MekanikProgressItem merepresentasikan 1 baris progress pengerjaan detail service mekanik.
type MekanikProgressItem struct {
	Site        string  `gorm:"column:site" json:"site"`
	Divisi      string  `gorm:"column:divisi" json:"divisi"`
	Leader      string  `gorm:"column:leader" json:"leader"`
	Spk         string  `gorm:"column:spk" json:"spk"`
	Nopol       string  `gorm:"column:nopol" json:"nopol"`
	Purpose     string  `gorm:"column:purpose" json:"purpose"`
	BukaSpk     string  `gorm:"column:bukaSpk" json:"buka_spk"`
	CloseSpk    string  `gorm:"column:closeSpk" json:"close_spk"`
	Sku         string  `gorm:"column:sku" json:"sku"`
	ServiceName string  `gorm:"column:serviceName" json:"service_name"`
	Qty         float64 `gorm:"column:qty" json:"qty"`
	Notes       string  `gorm:"column:notes" json:"notes"`
	Mekanik     string  `gorm:"column:mekanik" json:"mekanik"`
	Mulai       string  `gorm:"column:mulai" json:"mulai"`
	EstWkt      *int    `gorm:"column:estWkt" json:"est_wkt"`
	Deadline    string  `gorm:"column:deadline" json:"deadline"`
	Selesai     string  `gorm:"column:selesai" json:"selesai"`
	NoteMekanik string  `gorm:"column:noteMekanik" json:"note_mekanik"`
	Urut        int     `gorm:"column:urut" json:"urut"`
}

type MekanikProgressFilterOptions struct {
	Areas    []string `json:"areas"`
	Purposes []string `json:"purposes"`
}
