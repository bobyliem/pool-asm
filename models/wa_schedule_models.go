package models

import "time"

// WaTemplate merepresentasikan format pesan template di tabel wa_templates
type WaTemplate struct {
	ID        int        `json:"id" gorm:"primaryKey;autoIncrement"`
	Code      string     `json:"code" gorm:"column:code;size:50;unique;not null"`
	Name      string     `json:"name" gorm:"column:name;size:100;not null"`
	Content   string     `json:"content" gorm:"column:content;type:text;not null"`
	MediaURL  *string    `json:"media_url" gorm:"column:media_url;size:255"`
	IsActive  int        `json:"is_active" gorm:"column:is_active;not null;default:1"`
	CreatedAt *time.Time `json:"created_at" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt *time.Time `json:"updated_at" gorm:"column:updated_at;autoUpdateTime"`
}

func (WaTemplate) TableName() string {
	return "wa_templates"
}

// WaSchedule merepresentasikan konfigurasi jadwal pengingat di tabel wa_schedules
type WaSchedule struct {
	ID            int                    `json:"id" gorm:"primaryKey;autoIncrement"`
	TemplateID    int                    `json:"template_id" gorm:"column:template_id;not null"`
	Name          string                 `json:"name" gorm:"column:name;size:100;not null"`
	ScheduleType  string                 `json:"schedule_type" gorm:"column:schedule_type;not null;default:'recurring'"` // once, recurring
	CronExpr      string                 `json:"cron_expr" gorm:"column:cron_expr;size:50;default:'0 8 * * *'"`
	Timezone      string                 `json:"timezone" gorm:"column:timezone;size:50;not null;default:'Asia/Jakarta'"`
	NextRunAt     time.Time              `json:"next_run_at" gorm:"column:next_run_at;not null"`
	LastRunAt     *time.Time             `json:"last_run_at" gorm:"column:last_run_at"`
	IsRunning     int                    `json:"is_running" gorm:"column:is_running;not null;default:0"`
	Status        string                 `json:"status" gorm:"column:status;not null;default:'active'"` // active, paused, completed
	DefaultParams *string                `json:"default_params" gorm:"column:default_params;type:json"`
	CreatedAt     *time.Time             `json:"created_at" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt     *time.Time             `json:"updated_at" gorm:"column:updated_at;autoUpdateTime"`
	Template      *WaTemplate            `json:"template,omitempty" gorm:"foreignKey:TemplateID"`
	Recipients    []WaScheduleRecipient  `json:"recipients,omitempty" gorm:"foreignKey:ScheduleID"`
}

func (WaSchedule) TableName() string {
	return "wa_schedules"
}

// WaScheduleRecipient merepresentasikan penerima pengingat di tabel wa_schedule_recipients
type WaScheduleRecipient struct {
	ID            int        `json:"id" gorm:"primaryKey;autoIncrement"`
	ScheduleID    int        `json:"schedule_id" gorm:"column:schedule_id;not null"`
	RecipientType string     `json:"recipient_type" gorm:"column:recipient_type;not null;default:'personal'"` // personal, group
	Target        string     `json:"target" gorm:"column:target;size:100;not null"`
	Name          string     `json:"name" gorm:"column:name;size:100;not null"`
	CustomParams  *string    `json:"custom_params" gorm:"column:custom_params;type:json"`
	IsActive      int        `json:"is_active" gorm:"column:is_active;not null;default:1"`
	CreatedAt     *time.Time `json:"created_at" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt     *time.Time `json:"updated_at" gorm:"column:updated_at;autoUpdateTime"`
}

func (WaScheduleRecipient) TableName() string {
	return "wa_schedule_recipients"
}

// WaDispatchLog mencatat histori pengiriman dan penjaga idempotency di tabel wa_dispatch_logs
type WaDispatchLog struct {
	ID              int64      `json:"id" gorm:"primaryKey;autoIncrement"`
	IdempotencyKey  string     `json:"idempotency_key" gorm:"column:idempotency_key;size:120;unique;not null"`
	ScheduleID      int        `json:"schedule_id" gorm:"column:schedule_id;not null"`
	RecipientID     int        `json:"recipient_id" gorm:"column:recipient_id;not null"`
	Target          string     `json:"target" gorm:"column:target;size:100;not null"`
	RenderedMessage string     `json:"rendered_message" gorm:"column:rendered_message;type:text;not null"`
	Status          string     `json:"status" gorm:"column:status;not null;default:'pending'"` // pending, sent, failed
	RetryCount      int        `json:"retry_count" gorm:"column:retry_count;not null;default:0"`
	WahaMessageID   *string    `json:"waha_message_id" gorm:"column:waha_message_id;size:100"`
	ErrorMessage    *string    `json:"error_message" gorm:"column:error_message;type:text"`
	DispatchedAt    *time.Time `json:"dispatched_at" gorm:"column:dispatched_at"`
	CreatedAt       *time.Time `json:"created_at" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt       *time.Time `json:"updated_at" gorm:"column:updated_at;autoUpdateTime"`
}

func (WaDispatchLog) TableName() string {
	return "wa_dispatch_logs"
}
