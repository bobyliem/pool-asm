package models

import "time"

// WaTemplate merepresentasikan format pesan template di tabel wa_templates
type WaTemplate struct {
	ID          int        `json:"id" gorm:"primaryKey;autoIncrement"`
	Kode        string     `json:"kode" gorm:"column:kode;size:50;unique;not null"`
	MessageBody string     `json:"message_body" gorm:"column:message_body;type:text;not null"`
	IsActive    int        `json:"is_active" gorm:"column:is_active;not null;default:1"`
	CreatedAt   *time.Time `json:"created_at" gorm:"column:created_at"`
}

func (WaTemplate) TableName() string {
	return "wa_templates"
}

// WaSchedule merepresentasikan konfigurasi jadwal pengingat di tabel wa_schedules
type WaSchedule struct {
	ID           int                    `json:"id" gorm:"primaryKey;autoIncrement"`
	Nama         string                 `json:"nama" gorm:"column:nama;size:100;not null"`
	TemplateID   int                    `json:"template_id" gorm:"column:template_id;not null"`
	ScheduleType string                 `json:"schedule_type" gorm:"column:schedule_type;not null"` // ONCE, DAILY, WEEKLY, CRON
	RunTime      *string                `json:"run_time" gorm:"column:run_time"`
	DaysOfWeek   *string                `json:"days_of_week" gorm:"column:days_of_week;size:20"`
	RunAt        *time.Time             `json:"run_at" gorm:"column:run_at"`
	CronExpr     *string                `json:"cron_expr" gorm:"column:cron_expr;size:50"`
	Timezone     string                 `json:"timezone" gorm:"column:timezone;size:50;not null;default:'Asia/Jakarta'"`
	LastRunAt    *time.Time             `json:"last_run_at" gorm:"column:last_run_at"`
	NextRunAt    *time.Time             `json:"next_run_at" gorm:"column:next_run_at"`
	IsActive     int                    `json:"is_active" gorm:"column:is_active;not null;default:1"`
	CreatedAt    *time.Time             `json:"created_at" gorm:"column:created_at"`
	Template     *WaTemplate            `json:"template,omitempty" gorm:"foreignKey:TemplateID"`
	Recipients   []WaScheduleRecipient  `json:"recipients,omitempty" gorm:"foreignKey:ScheduleID"`
}

func (WaSchedule) TableName() string {
	return "wa_schedules"
}

// WaScheduleRecipient merepresentasikan penerima pengingat di tabel wa_schedule_recipients
type WaScheduleRecipient struct {
	ID            int        `json:"id" gorm:"primaryKey;autoIncrement"`
	ScheduleID    int        `json:"schedule_id" gorm:"column:schedule_id;not null"`
	CronID        *int       `json:"cron_id" gorm:"column:cron_id"`
	ChatID        string     `json:"chat_id" gorm:"column:chat_id;size:100;not null"`
	RecipientName string     `json:"recipient_name" gorm:"column:recipient_name;size:100;not null"`
	PayloadJSON   *string    `json:"payload_json" gorm:"column:payload_json;type:json"`
	IsActive      int        `json:"is_active" gorm:"column:is_active;not null;default:1"`
}

func (WaScheduleRecipient) TableName() string {
	return "wa_schedule_recipients"
}

// WaDispatchLog mencatat histori pengiriman dan penjaga idempotency di tabel wa_dispatch_logs
type WaDispatchLog struct {
	ID           int64      `json:"id" gorm:"primaryKey;autoIncrement"`
	ScheduleID   int        `json:"schedule_id" gorm:"column:schedule_id;not null"`
	RecipientID  int        `json:"recipient_id" gorm:"column:recipient_id;not null"`
	ScheduledFor time.Time  `json:"scheduled_for" gorm:"column:scheduled_for;not null"`
	Statuss      string     `json:"statuss" gorm:"column:statuss;not null"` // SENT, FAILED, SKIPPED
	ResponseMeta *string    `json:"response_meta" gorm:"column:response_meta;type:text"`
	SentAt       *time.Time `json:"sent_at" gorm:"column:sent_at"`
}

func (WaDispatchLog) TableName() string {
	return "wa_dispatch_logs"
}
