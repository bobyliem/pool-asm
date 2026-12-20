package service

import (
	"strings"
	"testing"
	"time"

	"asm/models"

	"github.com/robfig/cron/v3"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type mockWANotifier struct {
	pendingCalls int
	pendingText  string
	sent         []struct {
		target string
		text   string
	}
}

func (m *mockWANotifier) SendMessage(recipientPhone, text string) error {
	m.sent = append(m.sent, struct {
		target string
		text   string
	}{target: recipientPhone, text: text})
	return nil
}

func (m *mockWANotifier) GetPendingHarianMessage() string {
	m.pendingCalls++
	return m.pendingText
}

func (m *mockWANotifier) GetLaporanSolarPagiMessage() string {
	return "PAGI"
}

func (m *mockWANotifier) GetLaporanSolarSoreMessage() string {
	return "SORE"
}

func TestPendingHarianThreeTableFlow(t *testing.T) {
	dsn := "root:P@ssw0rd@tcp(127.0.0.1:3307)/imp_sampurna?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect DB: %v", err)
	}

	loc, _ := time.LoadLocation("Asia/Jakarta")
	if loc == nil {
		loc = time.FixedZone("WIB", 7*3600)
	}

	mockWA := &mockWANotifier{pendingText: "SPK BELUM CLOSE (10 UNIT)\n*CICANGKAL: 10 UNIT*"}
	svc := &cronService{
		db:         db,
		waNotifier: mockWA,
		cronParser: cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor),
		wibLoc:     loc,
	}

	// 1. Verifikasi renderWaTemplate menyelesaikan {{pending_harian}} & cache 1x per schedule
	now := time.Now().In(loc)
	cache := &waRenderCache{}
	r1 := models.WaScheduleRecipient{RecipientName: "Teza", ChatID: "085846645057"}
	r2 := models.WaScheduleRecipient{RecipientName: "Budi", ChatID: "081234567890"}
	msg1 := svc.renderWaTemplate("Halo {{nama}},\n{{pending_harian}}", r1, now, "PENDING_HARIAN", cache)
	msg2 := svc.renderWaTemplate("Halo {{nama}},\n{{pending_harian}}", r2, now, "PENDING_HARIAN", cache)
	if !strings.Contains(msg1, "Halo Teza,") || !strings.Contains(msg1, "SPK BELUM CLOSE") {
		t.Fatalf("renderWaTemplate msg1 tidak sesuai: %s", msg1)
	}
	if !strings.Contains(msg2, "Halo Budi,") || mockWA.pendingCalls != 1 {
		t.Fatalf("Cache GetPendingHarianMessage seharusnya 1x panggilan, dapat=%d", mockWA.pendingCalls)
	}

	// 2. Verifikasi executePendingHarianBroadcast (cron_id = 4) membaca wa_schedule_recipients & wa_templates
	var cronJob models.CronJob
	if err := db.Where("job_key = ?", "wa_pending_harian").First(&cronJob).Error; err != nil {
		t.Fatalf("Job wa_pending_harian tidak ditemukan: %v", err)
	}
	ok, sentCount, info := svc.executePendingHarianBroadcast(cronJob.ID)
	if !ok || sentCount == 0 || len(mockWA.sent) == 0 {
		t.Fatalf("executePendingHarianBroadcast gagal: ok=%v sent=%d info=%s", ok, sentCount, info)
	}
	foundTeza := false
	for _, s := range mockWA.sent {
		if s.target == "085846645057" && strings.Contains(s.text, "SPK BELUM CLOSE") {
			foundTeza = true
		}
	}
	if !foundTeza {
		t.Fatalf("Target Teza (085846645057) tidak menerima pesan Pending Harian: %+v", mockWA.sent)
	}
	t.Logf("✓ executePendingHarianBroadcast OK: %s (sent=%d)", info, sentCount)
}
