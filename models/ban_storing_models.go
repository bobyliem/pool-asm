package models

import "time"

// Master Site Ban Storing
type BanStoringSite struct {
	ID      int        `gorm:"primaryKey;column:id;autoIncrement" json:"id"`
	Site    string     `gorm:"column:site" json:"site"`
	Maxi    *int       `gorm:"column:maxi" json:"maxi"`
	Created *time.Time `gorm:"column:created" json:"created"`
}

func (BanStoringSite) TableName() string {
	return "ban_storing_site"
}

// Master SKU Ban Storing
type BanStoringSku struct {
	ID      int        `gorm:"primaryKey;column:id;autoIncrement" json:"id"`
	Sku     string     `gorm:"column:sku" json:"sku"`
	Created *time.Time `gorm:"column:created" json:"created"`
}

func (BanStoringSku) TableName() string {
	return "ban_storing_sku"
}

// Master Ukuran Ban Storing
type BanStoringUkuran struct {
	ID      int        `gorm:"primaryKey;column:id;autoIncrement" json:"id"`
	Ukuran  string     `gorm:"column:ukuran" json:"ukuran"`
	Created *time.Time `gorm:"column:created" json:"created"`
}

func (BanStoringUkuran) TableName() string {
	return "ban_storing_ukuran"
}

// Master Velg Ban Storing
type BanStoringVelg struct {
	ID      int        `gorm:"primaryKey;column:id;autoIncrement" json:"id"`
	Velg    string     `gorm:"column:velg" json:"velg"`
	Created *time.Time `gorm:"column:created" json:"created"`
}

func (BanStoringVelg) TableName() string {
	return "ban_storing_velg"
}

// Tabel utama Ban Storing
type BanStoring struct {
	ID                  uint64     `gorm:"primaryKey;column:id;autoIncrement" json:"id"`
	Site                string     `gorm:"column:site" json:"site"`
	CurrentSite         string     `gorm:"column:current_site" json:"current_site"`
	Sn                  string     `gorm:"column:sn" json:"sn"`
	Sku                 int        `gorm:"column:sku" json:"sku"`
	UkuranJenisBan      int        `gorm:"column:ukuran_jenis_ban" json:"ukuran_jenis_ban"`
	Velg                int        `gorm:"column:velg" json:"velg"`
	SourceType          string     `gorm:"column:source_type" json:"source_type"`
	SourceRef           string     `gorm:"column:source_ref" json:"source_ref"`
	CurrentLocationType string     `gorm:"column:current_location_type" json:"current_location_type"`
	CurrentLocationRef  string     `gorm:"column:current_location_ref" json:"current_location_ref"`
	Statuss             string     `gorm:"column:statuss" json:"statuss"`
	ActiveNopol         *string    `gorm:"column:active_nopol" json:"active_nopol"`
	ActiveBorrowedAt    *time.Time `gorm:"column:active_borrowed_at" json:"active_borrowed_at"`
	ScrapReason         *string    `gorm:"column:scrap_reason" json:"scrap_reason"`
	Inactive            int        `gorm:"column:inactive" json:"inactive"`
	CreatedAt           time.Time  `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt           time.Time  `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (BanStoring) TableName() string {
	return "ban_storing"
}

// Tabel Log Mutasi Ban Storing
type BanStoringLog struct {
	ID               uint64     `gorm:"primaryKey;column:id;autoIncrement" json:"id"`
	BanStoringID     uint64     `gorm:"column:ban_storing_id" json:"ban_storing_id"`
	Sn               string     `gorm:"column:sn" json:"sn"`
	ActionType       string     `gorm:"column:action_type" json:"action_type"`
	FromLocation     *string    `gorm:"column:from_location" json:"from_location"`
	ToLocation       *string    `gorm:"column:to_location" json:"to_location"`
	Nopol            *string    `gorm:"column:nopol" json:"nopol"`
	BorrowedAt       *time.Time `gorm:"column:borrowed_at" json:"borrowed_at"`
	DueAt            *time.Time `gorm:"column:due_at" json:"due_at"`
	ReturnedAt       *time.Time `gorm:"column:returned_at" json:"returned_at"`
	ReplacedTireSn   *string    `gorm:"column:replaced_tire_sn" json:"replaced_tire_sn"`
	ReplacedTireCond *string    `gorm:"column:replaced_tire_cond" json:"replaced_tire_cond"`
	Notes            *string    `gorm:"column:notes" json:"notes"`
	ActorName        string     `gorm:"column:actor_name" json:"actor_name"`
	CreatedAt        time.Time  `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

func (BanStoringLog) TableName() string {
	return "ban_storing_logs"
}

// DTO item card untuk tampilan Data Ban Storing
type BanStoringCardItem struct {
	ID                  uint64     `gorm:"column:id" json:"id"`
	Site                string     `gorm:"column:site" json:"site"`
	CurrentSite         string     `gorm:"column:current_site" json:"current_site"`
	Sn                  string     `gorm:"column:sn" json:"sn"`
	Sku                 int        `gorm:"column:sku" json:"sku"`
	SkuName             string     `gorm:"column:sku_name" json:"sku_name"`
	UkuranJenisBan      int        `gorm:"column:ukuran_jenis_ban" json:"ukuran_jenis_ban"`
	UkuranName          string     `gorm:"column:ukuran_name" json:"ukuran_name"`
	Velg                int        `gorm:"column:velg" json:"velg"`
	VelgName            string     `gorm:"column:velg_name" json:"velg_name"`
	SourceType          string     `gorm:"column:source_type" json:"source_type"`
	SourceRef           string     `gorm:"column:source_ref" json:"source_ref"`
	CurrentLocationType string     `gorm:"column:current_location_type" json:"current_location_type"`
	CurrentLocationRef  string     `gorm:"column:current_location_ref" json:"current_location_ref"`
	Statuss             string     `gorm:"column:statuss" json:"statuss"`
	ActiveNopol         *string    `gorm:"column:active_nopol" json:"active_nopol"`
	ActiveBorrowedAt    *time.Time `gorm:"column:active_borrowed_at" json:"active_borrowed_at"`
	ActiveBorrowedAtFmt string     `gorm:"-" json:"active_borrowed_at_fmt"`
	BorrowedDays        int        `gorm:"-" json:"borrowed_days"`
	HasBorrowedDays     bool       `gorm:"-" json:"has_borrowed_days"`
	ScrapReason         *string    `gorm:"column:scrap_reason" json:"scrap_reason"`
	Inactive            int        `gorm:"column:inactive" json:"inactive"`
	LastActionType      string     `gorm:"column:last_action_type" json:"last_action_type"`
	IsPindahSite        bool       `gorm:"-" json:"is_pindah_site"`
	IsReadOnly          bool       `gorm:"-" json:"is_read_only"`
	CreatedAt           time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt           time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

// Options dropdown untuk form Create & Update
type BanStoringOptionsResponse struct {
	Sites       []string           `json:"sites"`
	SiteMaxis   map[string]*int    `json:"site_maxis"`
	Skus        []BanStoringSku    `json:"skus"`
	Ukurans     []BanStoringUkuran `json:"ukurans"`
	Velgs       []BanStoringVelg   `json:"velgs"`
	SourceTypes []string           `json:"source_types"`
	ActionTypes []string           `json:"action_types"`
}

// Request Create (CREATE_MASUK)
type BanStoringCreateRequest struct {
	Site           string `json:"site" binding:"required"`
	Sku            int    `json:"sku" binding:"required"`
	Sn             string `json:"sn" binding:"required"`
	UkuranJenisBan int    `json:"ukuran_jenis_ban" binding:"required"`
	Velg           int    `json:"velg" binding:"required"`
	SourceType     string `json:"source_type" binding:"required"`
	SourceRef      string `json:"source_ref" binding:"required"`
	Notes                string `json:"notes"`
	ReplacedBanStoringID uint64 `json:"replaced_ban_storing_id"`
}

// Request Update / Mutasi Ban Storing
// Ringkasan Stok Ban Storing per Site & Ukuran
type BanStoringSummaryItem struct {
	Site      string  `gorm:"column:site" json:"site"`
	Ukuran    string  `gorm:"column:ukuran" json:"ukuran"`
	StokAwal  float64 `gorm:"column:stokAwal" json:"stokAwal"`
	Masuk     float64 `gorm:"column:masuk" json:"masuk"`
	Keluar    float64 `gorm:"column:keluar" json:"keluar"`
	StokAkhir float64 `gorm:"column:stokAkhir" json:"stokAkhir"`
}

// Detail Log Mutasi pada Modal Summary Ban Storing
type BanStoringSummaryDetailItem struct {
	Site       string `gorm:"column:site" json:"site"`
	Tgl        string `gorm:"column:tgl" json:"tgl"`
	StokSn     string `gorm:"column:stok_sn" json:"stok_sn"`
	SnMasuk    string `gorm:"column:snMasuk" json:"snMasuk"`
	SnKeluar   string `gorm:"column:snKeluar" json:"snKeluar"`
	ActionType string `gorm:"column:action_type" json:"action_type"`
	NoPolisi   string `gorm:"column:noPolisi" json:"noPolisi"`
}

type BanStoringUpdateRequest struct {
	ActionType       string `json:"action_type" binding:"required"`
	TargetType       string `json:"target_type" binding:"required"`
	TargetRef        string `json:"target_ref" binding:"required"`
	Nopol            string `json:"nopol"`
	BorrowedAt       string `json:"borrowed_at"`
	DueAt            string `json:"due_at"`
	ReturnedAt       string `json:"returned_at"`
	ReplacedTireSn   string `json:"replaced_tire_sn"`
	ReplacedTireCond string `json:"replaced_tire_cond"`
	ScrapReason      string `json:"scrap_reason"`
	Notes            string `json:"notes"`
}
