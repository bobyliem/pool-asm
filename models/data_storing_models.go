package models

// DataStoringItem merepresentasikan satu baris data pada menu Storing -> Data Storing.
type DataStoringItem struct {
	ID        int    `gorm:"column:id" json:"id"`
	Tgl       string `gorm:"column:tgl" json:"tgl"`
	Nama      string `gorm:"column:nama" json:"nama"`
	Hp        string `gorm:"column:hp" json:"hp"`
	Nopol     string `gorm:"column:nopol" json:"nopol"`
	Nobak     string `gorm:"column:nobak" json:"nobak"`
	Odometer  string `gorm:"column:odometer" json:"odometer"`
	Muatan    string `gorm:"column:muatan" json:"muatan"`
	Maps      string `gorm:"column:maps" json:"maps"`
	Lokasi    string `gorm:"column:lokasi" json:"lokasi"`
	Kendala   string `gorm:"column:kendala" json:"kendala"`
	Kebutuhan string `gorm:"column:kebutuhan" json:"kebutuhan"`
	TipeUnit  string `gorm:"column:tipe_unit" json:"tipe_unit"`
	Unit      string `gorm:"column:unit" json:"unit"`
	Planner   string `gorm:"column:planner" json:"planner"`
	WaSender  string `gorm:"column:wa_sender" json:"wa_sender"`
	Mekanik   string `gorm:"column:mekanik" json:"mekanik"`
	Mulai     string `gorm:"column:mulai" json:"mulai"`
	Selesai   string `gorm:"column:selesai" json:"selesai"`
	UpdatedBy string `gorm:"column:updatedby" json:"updatedby"`
	Updated   string `gorm:"column:updated" json:"updated"`
}

// UpdateDataStoringMekanikRequest adalah payload untuk update data mekanik, waktu mulai, dan waktu selesai pada storing_autowa.
type UpdateDataStoringMekanikRequest struct {
	Mekanik string `json:"mekanik"`
	Mulai   string `json:"mulai"`
	Selesai string `json:"selesai"`
}
