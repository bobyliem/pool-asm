package service

import (
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"

	"asm/models"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
)

// WhatsAppNotifier interface untuk mengirim pesan WhatsApp tanpa cycle import
type WhatsAppNotifier interface {
	SendMessage(recipientPhone, text string) error
	GetPendingHarianMessage() string
	GetLaporanSolarPagiMessage() string
	GetLaporanSolarSoreMessage() string
	GetSpkPriorMessage(site string) string
}

type CronService interface {
	Start()
	Stop()
	RunJob(jobKey string) (bool, string)
	GetJobs() ([]models.CronJob, error)
	GetJobByID(id int) (*models.CronJob, error)
	ToggleJob(id int) (bool, error)
	ResetJob(id int) error
	UpdateJob(id int, req models.UpdateCronJobRequest) error
	GetLogs(tglAwal, tglAkhir string, limit int) ([]models.ScheduleTaskLog, error)
}

type cronService struct {
	db               *gorm.DB
	csvSyncSvc       CsvSyncService
	solarSyncSvc     SolarSyncService
	stockpileSyncSvc StockpileSyncService
	waNotifier       WhatsAppNotifier

	cronParser cron.Parser
	wibLoc     *time.Location
	stopChan   chan struct{}
	wg         sync.WaitGroup
	mu         sync.Mutex
}

func NewCronService(
	db *gorm.DB,
	csvSyncSvc CsvSyncService,
	solarSyncSvc SolarSyncService,
	stockpileSyncSvc StockpileSyncService,
	waNotifier WhatsAppNotifier,
) CronService {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}

	svc := &cronService{
		db:               db,
		csvSyncSvc:       csvSyncSvc,
		solarSyncSvc:     solarSyncSvc,
		stockpileSyncSvc: stockpileSyncSvc,
		waNotifier:       waNotifier,
		cronParser:       cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor),
		wibLoc:           loc,
		stopChan:         make(chan struct{}),
	}

	// Auto seed 3 default jobs jika belum ada di tabel cron_jobs
	if db != nil {
		svc.seedDefaultJobs()
	}

	return svc
}

func (s *cronService) seedDefaultJobs() {
	defer s.syncLaporanPagiRecipient()
	defaults := []models.CronJob{
		{
			JobKey:   "sync_csv",
			Nama:     "CRON - CSV Sync",
			Desc:     "Sinkronisasi data Google Sheets / CSV ke database lokal",
			CronExpr: "0 6-23,0 * * *",
			IsActive: 1,
			NotifyWA: 1,
		},
		{
			JobKey:   "sync_solar",
			Nama:     "CRON - Solar Sync",
			Desc:     "Sinkronisasi pemakaian solar semua unit ke database lokal",
			CronExpr: "0 6-23,0 * * *",
			IsActive: 1,
			NotifyWA: 1,
		},
		{
			JobKey:   "sync_stockpile",
			Nama:     "CRON - Stockpile Sync",
			Desc:     "Sinkronisasi data stockpile dari Metabase ke database lokal",
			CronExpr: "0 6-23,0 * * *",
			IsActive: 1,
			NotifyWA: 1,
		},
		{
			JobKey:   "wa_pending_harian",
			Nama:     "CRON - Pending Harian WA",
			Desc:     "Broadcast rekap SPK pending harian ke penerima terdaftar di wa_schedule_recipients",
			CronExpr: "0 8,13,17 * * *",
			IsActive: 0,
			NotifyWA: 1,
		},
		{
			JobKey:   "laporan_pagi_solar",
			Nama:     "CRON - Laporan Pagi Solar",
			Desc:     "Laporan status pengisian solar unit pagi hari (Cicangkal & Pion)",
			CronExpr: "0 9 * * *",
			IsActive: 1,
			NotifyWA: 0,
		},
		{
			JobKey:   "laporan_sore_solar",
			Nama:     "CRON - Laporan Sore Solar",
			Desc:     "Laporan status pengisian solar unit sore hari (Cicangkal & Pion)",
			CronExpr: "0 18 * * *",
			IsActive: 1,
			NotifyWA: 0,
		},
		{
			JobKey:   "wa_schedule_reminder",
			Nama:     "CRON - WA Schedule Reminder",
			Desc:     "Memeriksa dan mengirim pesan pengingat WhatsApp sesuai jadwal dan template",
			CronExpr: "* * * * *",
			IsActive: 1,
			NotifyWA: 0,
		},
		{
			JobKey:   "spk_prior_all",
			Nama:     "CRON - Prior SPK All Site",
			Desc:     "Broadcast prioritas SPK mekanik semua site ke penerima terdaftar di wa_schedule_recipients",
			CronExpr: "0 6-18 * * *",
			IsActive: 1,
			NotifyWA: 0,
		},
		{
			JobKey:   "spk_prior_cicangkal",
			Nama:     "CRON - Prior SPK Cicangkal",
			Desc:     "Broadcast prioritas SPK mekanik site Cicangkal ke penerima terdaftar di wa_schedule_recipients",
			CronExpr: "0 6-18 * * *",
			IsActive: 1,
			NotifyWA: 0,
		},
		{
			JobKey:   "spk_prior_cilegon",
			Nama:     "CRON - Prior SPK Cilegon",
			Desc:     "Broadcast prioritas SPK mekanik site Cilegon ke penerima terdaftar di wa_schedule_recipients",
			CronExpr: "0 6-18 * * *",
			IsActive: 1,
			NotifyWA: 0,
		},
		{
			JobKey:   "spk_prior_lampung",
			Nama:     "CRON - Prior SPK Lampung",
			Desc:     "Broadcast prioritas SPK mekanik site Lampung ke penerima terdaftar di wa_schedule_recipients",
			CronExpr: "0 6-18 * * *",
			IsActive: 1,
			NotifyWA: 0,
		},
	}

	for _, d := range defaults {
		var count int64
		s.db.Model(&models.CronJob{}).Where("job_key = ?", d.JobKey).Count(&count)
		if count == 0 {
			if err := s.db.Create(&d).Error; err != nil {
				log.Printf("[CronService] Warning seeding job %s: %v", d.JobKey, err)
			} else {
				log.Printf("[CronService] Berhasil seeding default job: %s (%s)", d.Nama, d.CronExpr)
			}
		}
	}
}

// Start memulai ticker background untuk mengevaluasi cron jobs tiap menit
func (s *cronService) Start() {
	if s.db == nil {
		log.Println("[CronService] Database tidak tersedia, scheduler tidak dijalankan.")
		return
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		log.Println("⏰ [CronService] In-App Scheduler started (Timezone: Asia/Jakarta)")

		// Auto-recovery saat startup: bersihkan zombie running jobs dari session sebelumnya jika server sempat restart/crash
		var zombieCount int64
		s.db.Model(&models.CronJob{}).Where("is_running = 1").Count(&zombieCount)
		if zombieCount > 0 {
			log.Printf("⚠️ [CronService] Mendeteksi %d job dengan status 'is_running = 1' saat startup. Me-reset ke 0...", zombieCount)
			now := time.Now().In(s.wibLoc)
			s.db.Model(&models.CronJob{}).Where("is_running = 1").Updates(map[string]interface{}{
				"is_running":   0,
				"last_status":  "failed",
				"last_message": "Auto-recovered: Server sempat di-restart atau crash saat job berjalan",
			})
			s.db.Model(&models.ScheduleTaskLog{}).
				Where("flag = 0 AND finish_time IS NULL").
				Updates(map[string]interface{}{
					"finish_time": now,
					"flag":        2,
				})
		}

		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()

		var lastCheckedMin time.Time

		for {
			select {
			case <-s.stopChan:
				log.Println("🛑 [CronService] In-App Scheduler stopped.")
				return
			case t := <-ticker.C:
				now := t.In(s.wibLoc)
				currentMin := now.Truncate(time.Minute)

				if currentMin.Equal(lastCheckedMin) {
					continue
				}
				lastCheckedMin = currentMin

				s.checkAndTriggerJobs(currentMin)
			}
		}
	}()
}

func (s *cronService) Stop() {
	select {
	case <-s.stopChan:
		return
	default:
		close(s.stopChan)
		s.wg.Wait()
	}
}

// checkAndTriggerJobs memeriksa setiap job aktif di DB apakah cocok dengan waktu sekarang
func (s *cronService) checkAndTriggerJobs(currentMin time.Time) {
	// Auto-recover stale jobs jika ada job yang masih is_running = 1 lebih dari 30 menit
	staleThreshold := currentMin.Add(-30 * time.Minute)
	var staleJobs []models.CronJob
	if err := s.db.Where("is_running = 1 AND last_run_at < ?", staleThreshold).Find(&staleJobs).Error; err == nil && len(staleJobs) > 0 {
		for _, sj := range staleJobs {
			log.Printf("⚠️ [CronService] Job '%s' nyangkut > 30 menit (sejak %s). Melakukan auto-recovery...", sj.Nama, sj.LastRunAt.Format("15:04:05"))
			s.db.Model(&sj).Updates(map[string]interface{}{
				"is_running":   0,
				"last_status":  "failed",
				"last_message": fmt.Sprintf("Auto-recovered: Melebihi batas waktu 30 menit (stuck sejak %s)", sj.LastRunAt.Format("15:04:05")),
			})
			s.db.Model(&models.ScheduleTaskLog{}).
				Where("nama = ? AND flag = 0 AND finish_time IS NULL", sj.Nama).
				Order("id DESC").Limit(1).
				Updates(map[string]interface{}{
					"finish_time": currentMin,
					"flag":        2,
				})
		}
	}

	var activeJobs []models.CronJob
	if err := s.db.Where("is_active = 1 AND is_running = 0").Find(&activeJobs).Error; err != nil {
		log.Printf("[CronService] Error query active jobs: %v", err)
		return
	}

	prevSec := currentMin.Add(-1 * time.Second)
	var matchedJobs []models.CronJob

	for _, job := range activeJobs {
		sched, err := s.cronParser.Parse(job.CronExpr)
		if err != nil {
			log.Printf("[CronService] Invalid cron expression for job %s (%s): %v", job.Nama, job.CronExpr, err)
			continue
		}

		nextTime := sched.Next(prevSec).Truncate(time.Minute)
		if nextTime.Equal(currentMin) {
			// Cegah double run di menit yang sama
			if job.LastRunAt != nil && job.LastRunAt.In(s.wibLoc).Truncate(time.Minute).Equal(currentMin) {
				continue
			}
			matchedJobs = append(matchedJobs, job)
		}
	}

	if len(matchedJobs) == 0 {
		return
	}

	log.Printf("⏰ [CronService] Menemukan %d job yang jadwalnya jatuh pada %s WIB", len(matchedJobs), currentMin.Format("15:04:05"))

	// Eksekusi job yang terjadwal secara sequential di background goroutine
	go func(jobs []models.CronJob) {
		for _, j := range jobs {
			s.executeJob(j.JobKey)
		}
	}(matchedJobs)
}

// RunJob memicu eksekusi manual sebuah job berdasarkan job_key
func (s *cronService) RunJob(jobKey string) (bool, string) {
	var job models.CronJob
	if err := s.db.Where("job_key = ?", jobKey).First(&job).Error; err != nil {
		return false, fmt.Sprintf("Job dengan key '%s' tidak ditemukan", jobKey)
	}

	if job.IsRunning == 1 {
		return false, fmt.Sprintf("Job '%s' saat ini masih sedang berjalan", job.Nama)
	}

	go s.executeJob(jobKey)
	return true, fmt.Sprintf("Job '%s' berhasil dipicu untuk dieksekusi", job.Nama)
}

// executeJob menjalankan 1 job dari awal sampai akhir, log ke zz_schedule_task, update cron_jobs, dan kirim WA
func (s *cronService) executeJob(jobKey string) {
	s.mu.Lock()
	var job models.CronJob
	if err := s.db.Where("job_key = ?", jobKey).First(&job).Error; err != nil {
		s.mu.Unlock()
		log.Printf("[CronService] Error find job %s: %v", jobKey, err)
		return
	}

	if job.IsRunning == 1 {
		s.mu.Unlock()
		log.Printf("[CronService] Job %s dilewati karena masih berstatus running", job.Nama)
		return
	}

	now := time.Now().In(s.wibLoc)

	// Tandai status running di tabel cron_jobs
	s.db.Model(&job).Updates(map[string]interface{}{
		"is_running":   1,
		"last_run_at":  now,
		"last_status":  "running",
		"last_message": "Job sedang berjalan...",
	})

	// 1. Masukkan log awal ke tabel zz_schedule_task
	taskLog := models.ScheduleTaskLog{
		Nama:        job.Nama,
		Flag:        0,
		Jml:         0,
		RunningTime: &now,
	}
	if err := s.db.Create(&taskLog).Error; err != nil {
		log.Printf("[CronService] Warning: Gagal insert ke zz_schedule_task: %v", err)
	}
	s.mu.Unlock()

	log.Printf("🚀 [CronService] Memulai eksekusi: %s (Task ID: %d)", job.Nama, taskLog.ID)

	defer func() {
		if r := recover(); r != nil {
			log.Printf("🔥 [CronService] PANIC recovered in executeJob(%s): %v", jobKey, r)
			finishTime := time.Now().In(s.wibLoc)
			durationSec := int(finishTime.Sub(now).Seconds())
			s.db.Model(&models.CronJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
				"is_running":        0,
				"last_status":       "failed",
				"last_duration_sec": durationSec,
				"last_message":      fmt.Sprintf("Panic error: %v", r),
			})
			if taskLog.ID > 0 {
				s.db.Model(&models.ScheduleTaskLog{}).Where("id = ?", taskLog.ID).Updates(map[string]interface{}{
					"finish_time": finishTime,
					"flag":        2,
				})
			}
		}
	}()

	var (
		success   bool
		jml       int
		resultMsg string
	)

	// 2. Eksekusi service terkait
	switch jobKey {
	case "sync_csv":
		if s.csvSyncSvc != nil {
			started, msg := s.csvSyncSvc.TriggerSync("all")
			if !started {
				success = false
				resultMsg = msg
			} else {
				success, jml, resultMsg = s.waitForCsvSync()
			}
		} else {
			success = false
			resultMsg = "CsvSyncService belum diinisialisasi"
		}

	case "sync_solar":
		if s.solarSyncSvc != nil {
			started, msg := s.solarSyncSvc.TriggerSync("all")
			if !started {
				success = false
				resultMsg = msg
			} else {
				success, jml, resultMsg = s.waitForSolarSync()
			}
		} else {
			success = false
			resultMsg = "SolarSyncService belum diinisialisasi"
		}

	case "sync_stockpile":
		if s.stockpileSyncSvc != nil {
			started, msg := s.stockpileSyncSvc.TriggerSync("", "")
			if !started {
				success = false
				resultMsg = msg
			} else {
				success, jml, resultMsg = s.waitForStockpileSync()
			}
		} else {
			success = false
			resultMsg = "StockpileSyncService belum diinisialisasi"
		}

	case "laporan_pagi_solar":
		if s.waNotifier == nil {
			success = false
			resultMsg = "WhatsApp Bot belum diinisialisasi"
		} else {
			success, jml, resultMsg = s.executeLaporanPagiSolar(job.ID)
		}

	case "laporan_sore_solar":
		if s.waNotifier == nil {
			success = false
			resultMsg = "WhatsApp Bot belum diinisialisasi"
		} else {
			success, jml, resultMsg = s.executeLaporanSoreSolar(job.ID)
		}

	case "wa_pending_harian":
		if s.waNotifier == nil {
			success = false
			resultMsg = "WhatsApp Bot belum diinisialisasi"
		} else {
			success, jml, resultMsg = s.executePendingHarianBroadcast(job.ID)
		}

	case "wa_schedule_reminder":
		if s.waNotifier == nil {
			success = false
			resultMsg = "WhatsApp Bot belum diinisialisasi"
		} else {
			success, jml, resultMsg = s.executeWaScheduleReminders(now)
		}

	case "spk_prior_all":
		if s.waNotifier == nil {
			success = false
			resultMsg = "WhatsApp Bot belum diinisialisasi"
		} else {
			success, jml, resultMsg = s.executeSpkPriorBroadcast(job.ID, "", "SPK_PRIOR_ALL")
		}

	case "spk_prior_cicangkal":
		if s.waNotifier == nil {
			success = false
			resultMsg = "WhatsApp Bot belum diinisialisasi"
		} else {
			success, jml, resultMsg = s.executeSpkPriorBroadcast(job.ID, "Cicangkal", "SPK_PRIOR_CICANGKAL")
		}

	case "spk_prior_cilegon":
		if s.waNotifier == nil {
			success = false
			resultMsg = "WhatsApp Bot belum diinisialisasi"
		} else {
			success, jml, resultMsg = s.executeSpkPriorBroadcast(job.ID, "Cilegon", "SPK_PRIOR_CILEGON")
		}

	case "spk_prior_lampung":
		if s.waNotifier == nil {
			success = false
			resultMsg = "WhatsApp Bot belum diinisialisasi"
		} else {
			success, jml, resultMsg = s.executeSpkPriorBroadcast(job.ID, "Lampung", "SPK_PRIOR_LAMPUNG")
		}

	default:
		success = false
		resultMsg = fmt.Sprintf("Handler untuk job key '%s' tidak ditemukan", jobKey)
	}

	finishTime := time.Now().In(s.wibLoc)
	durationSec := int(finishTime.Sub(now).Seconds())

	statusStr := "failed"
	flagVal := 2
	if success {
		statusStr = "success"
		flagVal = 1
	}

	// 3. Update waktu finish, flag, dan jml di tabel zz_schedule_task
	if taskLog.ID > 0 {
		s.db.Model(&models.ScheduleTaskLog{}).Where("id = ?", taskLog.ID).Updates(map[string]interface{}{
			"finish_time": finishTime,
			"flag":        flagVal,
			"jml":         jml,
		})
	}

	// 4. Update status akhir di tabel cron_jobs
	s.db.Model(&models.CronJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
		"is_running":        0,
		"last_status":       statusStr,
		"last_duration_sec": durationSec,
		"last_message":      resultMsg,
	})

	log.Printf("🏁 [CronService] Selesai eksekusi: %s - Status: %s (%ds) - Info: %s", job.Nama, statusStr, durationSec, resultMsg)

	// 5. Kirim laporan ke WA admin di tabel settings
	if s.waNotifier != nil && job.NotifyWA == 1 {
		s.sendWhatsAppReport(job.Nama, now, finishTime, durationSec, statusStr, jml, resultMsg)
	}
}

func (s *cronService) waitForCsvSync() (bool, int, string) {
	time.Sleep(500 * time.Millisecond)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	timeout := time.After(20 * time.Minute)

	for {
		select {
		case <-timeout:
			return false, 0, "Timeout: Sinkronisasi CSV melebihi batas waktu 20 menit"
		case <-ticker.C:
			snap := s.csvSyncSvc.GetStatus()
			if !snap.IsRunning {
				return (snap.Status == "success"), 0, snap.Message
			}
		}
	}
}

func (s *cronService) waitForSolarSync() (bool, int, string) {
	time.Sleep(500 * time.Millisecond)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	timeout := time.After(20 * time.Minute)

	for {
		select {
		case <-timeout:
			return false, 0, "Timeout: Sinkronisasi Solar melebihi batas waktu 20 menit"
		case <-ticker.C:
			snap := s.solarSyncSvc.GetStatus()
			if !snap.IsRunning {
				return (snap.Status == "success"), snap.Total, snap.Message
			}
		}
	}
}

func (s *cronService) waitForStockpileSync() (bool, int, string) {
	time.Sleep(500 * time.Millisecond)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	timeout := time.After(20 * time.Minute)

	for {
		select {
		case <-timeout:
			return false, 0, "Timeout: Sinkronisasi Stockpile melebihi batas waktu 20 menit"
		case <-ticker.C:
			snap := s.stockpileSyncSvc.GetStatus()
			if !snap.IsRunning {
				return (snap.Status == "success"), snap.Total, snap.Message
			}
		}
	}
}

func (s *cronService) executePendingHarianBroadcast(cronJobID int) (bool, int, string) {
	return s.executeTemplateRecipientBroadcast(cronJobID, "PENDING_HARIAN", "{{pending_harian}}", "Pending Harian")
}

func (s *cronService) executeSpkPriorBroadcast(cronJobID int, site, tplKode string) (bool, int, string) {
	defaultBody := "{{spkprior}}"
	label := "Prior SPK All Site"
	if strings.TrimSpace(site) != "" {
		defaultBody = fmt.Sprintf("{{spkprior:%s}}", strings.TrimSpace(site))
		label = "Prior SPK " + strings.TrimSpace(site)
	}
	return s.executeTemplateRecipientBroadcast(cronJobID, tplKode, defaultBody, label)
}

func (s *cronService) executeTemplateRecipientBroadcast(cronJobID int, tplKode, defaultBody, label string) (bool, int, string) {
	tplBody := defaultBody
	var tpl models.WaTemplate
	if err := s.db.Where("kode = ? AND is_active = 1", tplKode).First(&tpl).Error; err == nil && strings.TrimSpace(tpl.MessageBody) != "" {
		tplBody = tpl.MessageBody
	}

	var recipients []models.WaScheduleRecipient
	err := s.db.Where(
		"is_active = 1 AND (cron_id = ? OR schedule_id IN (SELECT s.id FROM wa_schedules s JOIN wa_templates t ON t.id = s.template_id WHERE t.kode = ?))",
		cronJobID, tplKode,
	).Order("id ASC").Find(&recipients).Error
	if err != nil {
		return false, 0, fmt.Sprintf("Gagal query wa_schedule_recipients: %v", err)
	}

	if len(recipients) == 0 {
		return false, 0, fmt.Sprintf("Tidak ada target aktif di wa_schedule_recipients untuk %s (cron_id = %d)", label, cronJobID)
	}

	nowWIB := time.Now().In(s.wibLoc)
	cache := &waRenderCache{}
	sentCount := 0
	var failedList []string

	for _, r := range recipients {
		target := strings.TrimSpace(r.ChatID)
		if target == "" {
			continue
		}

		msgText := s.renderWaTemplate(tplBody, r, nowWIB, tplKode, cache)
		if strings.TrimSpace(msgText) == "" || strings.HasPrefix(msgText, "⚠️") || strings.HasPrefix(msgText, "❌") {
			errReason := strings.TrimSpace(msgText)
			if errReason == "" {
				errReason = "konten pesan kosong"
			}
			failedList = append(failedList, fmt.Sprintf("%s (%s)", target, errReason))
			continue
		}

		if err := s.waNotifier.SendMessage(target, msgText); err != nil {
			log.Printf("[CronService] Gagal kirim %s ke %s (%s): %v", label, r.RecipientName, target, err)
			failedList = append(failedList, fmt.Sprintf("%s (%v)", target, err))
		} else {
			sentCount++
			log.Printf("[CronService] Berhasil kirim %s ke %s (%s)", label, r.RecipientName, target)
		}
		time.Sleep(500 * time.Millisecond)
	}

	if len(failedList) > 0 {
		if sentCount == 0 {
			return false, 0, fmt.Sprintf("Gagal kirim ke semua penerima (%s)", strings.Join(failedList, ", "))
		}
		return true, sentCount, fmt.Sprintf("Terkirim ke %d/%d penerima (Gagal: %s)", sentCount, len(recipients), strings.Join(failedList, ", "))
	}

	return true, sentCount, fmt.Sprintf("%s berhasil dikirim ke %d target WhatsApp", label, sentCount)
}

func (s *cronService) syncLaporanPagiRecipient() {
	_ = s.db.AutoMigrate(&models.WaScheduleRecipient{})
	var pagiJob models.CronJob
	if err := s.db.Where("job_key = ?", "laporan_pagi_solar").First(&pagiJob).Error; err == nil {
		if errUpd := s.db.Exec("UPDATE wa_schedule_recipients SET cron_id = ? WHERE id = 1", pagiJob.ID).Error; errUpd != nil {
			log.Printf("[CronService] Warning update wa_schedule_recipients cron_id: %v", errUpd)
		} else {
			log.Printf("🔗 [CronService] wa_schedule_recipients id=1 terhubung ke cron_id=%d (CRON - Laporan Pagi Solar)", pagiJob.ID)
		}
	}

	var soreJob models.CronJob
	if err := s.db.Where("job_key = ?", "laporan_sore_solar").First(&soreJob).Error; err == nil {
		if errUpd := s.db.Exec("UPDATE wa_schedule_recipients SET cron_id = ? WHERE id = 2", soreJob.ID).Error; errUpd != nil {
			log.Printf("[CronService] Warning update wa_schedule_recipients cron_id (id=2): %v", errUpd)
		} else {
			log.Printf("🔗 [CronService] wa_schedule_recipients id=2 terhubung ke cron_id=%d (CRON - Laporan Sore Solar)", soreJob.ID)
		}
	}
}

func (s *cronService) executeLaporanPagiSolar(cronJobID int) (bool, int, string) {
	// 1. Ambil format pesan laporan pagi solar dari WhatsAppBot
	msgText := s.waNotifier.GetLaporanSolarPagiMessage()
	if strings.TrimSpace(msgText) == "" || strings.HasPrefix(msgText, "⚠️") {
		return false, 0, "Gagal generate pesan laporan pagi solar: " + msgText
	}

	// 2. Query tujuan pengiriman dari wa_schedule_recipients berdasarkan cron_id
	var recipients []struct {
		ID            int    `gorm:"column:id"`
		ChatID        string `gorm:"column:chat_id"`
		RecipientName string `gorm:"column:recipient_name"`
	}

	err := s.db.Table("wa_schedule_recipients").
		Select("id, chat_id, recipient_name").
		Where("cron_id = ? AND is_active = 1", cronJobID).
		Find(&recipients).Error

	if err != nil {
		return false, 0, fmt.Sprintf("Gagal query wa_schedule_recipients: %v", err)
	}

	// Fallback jika belum terisi cron_id, ambil wa_schedule_recipients id=1 dan update
	if len(recipients) == 0 {
		var fallbackRecipient struct {
			ID            int    `gorm:"column:id"`
			ChatID        string `gorm:"column:chat_id"`
			RecipientName string `gorm:"column:recipient_name"`
		}
		if errF := s.db.Table("wa_schedule_recipients").
			Select("id, chat_id, recipient_name").
			Where("id = 1 AND is_active = 1").
			First(&fallbackRecipient).Error; errF == nil && strings.TrimSpace(fallbackRecipient.ChatID) != "" {
			recipients = append(recipients, fallbackRecipient)
			s.db.Exec("UPDATE wa_schedule_recipients SET cron_id = ? WHERE id = 1", cronJobID)
		}
	}

	if len(recipients) == 0 {
		return false, 0, fmt.Sprintf("Tidak ada target chat_id aktif di wa_schedule_recipients untuk cron_id = %d", cronJobID)
	}

	// 4. Kirim pesan ke seluruh chat_id yang terdaftar
	sentCount := 0
	var failedList []string

	for _, r := range recipients {
		target := strings.TrimSpace(r.ChatID)
		if target == "" {
			continue
		}

		if err := s.waNotifier.SendMessage(target, msgText); err != nil {
			log.Printf("[CronService] Gagal kirim Laporan Pagi Solar ke %s (%s): %v", r.RecipientName, target, err)
			failedList = append(failedList, fmt.Sprintf("%s (%v)", target, err))
		} else {
			sentCount++
			log.Printf("📨 [CronService] Berhasil kirim Laporan Pagi Solar ke %s (%s)", r.RecipientName, target)
		}
		time.Sleep(500 * time.Millisecond)
	}

	if len(failedList) > 0 {
		if sentCount == 0 {
			return false, 0, fmt.Sprintf("Gagal kirim ke semua penerima (%s)", strings.Join(failedList, ", "))
		}
		return true, sentCount, fmt.Sprintf("Terkirim ke %d grup/nomor, sebagian gagal: %s", sentCount, strings.Join(failedList, ", "))
	}

	return true, sentCount, fmt.Sprintf("Laporan Pagi Solar berhasil dikirim ke %d target WhatsApp", sentCount)
}

func (s *cronService) executeLaporanSoreSolar(cronJobID int) (bool, int, string) {
	// 1. Ambil format pesan laporan sore solar dari WhatsAppBot
	msgText := s.waNotifier.GetLaporanSolarSoreMessage()
	if strings.TrimSpace(msgText) == "" || strings.HasPrefix(msgText, "⚠️") {
		return false, 0, "Gagal generate pesan laporan sore solar: " + msgText
	}

	// 2. Query tujuan pengiriman dari wa_schedule_recipients berdasarkan cron_id
	var recipients []struct {
		ID            int    `gorm:"column:id"`
		ChatID        string `gorm:"column:chat_id"`
		RecipientName string `gorm:"column:recipient_name"`
	}

	err := s.db.Table("wa_schedule_recipients").
		Select("id, chat_id, recipient_name").
		Where("cron_id = ? AND is_active = 1", cronJobID).
		Find(&recipients).Error

	if err != nil {
		return false, 0, fmt.Sprintf("Gagal query wa_schedule_recipients: %v", err)
	}

	// Fallback jika belum terisi cron_id, ambil wa_schedule_recipients id=2 dan update
	if len(recipients) == 0 {
		var fallbackRecipient struct {
			ID            int    `gorm:"column:id"`
			ChatID        string `gorm:"column:chat_id"`
			RecipientName string `gorm:"column:recipient_name"`
		}
		if errF := s.db.Table("wa_schedule_recipients").
			Select("id, chat_id, recipient_name").
			Where("id = 2 AND is_active = 1").
			First(&fallbackRecipient).Error; errF == nil && strings.TrimSpace(fallbackRecipient.ChatID) != "" {
			recipients = append(recipients, fallbackRecipient)
			s.db.Exec("UPDATE wa_schedule_recipients SET cron_id = ? WHERE id = 2", cronJobID)
		}
	}

	if len(recipients) == 0 {
		return false, 0, fmt.Sprintf("Tidak ada target chat_id aktif di wa_schedule_recipients untuk cron_id = %d", cronJobID)
	}

	// 3. Kirim pesan ke seluruh chat_id yang terdaftar
	sentCount := 0
	var failedList []string

	for _, r := range recipients {
		target := strings.TrimSpace(r.ChatID)
		if target == "" {
			continue
		}

		if err := s.waNotifier.SendMessage(target, msgText); err != nil {
			log.Printf("[CronService] Gagal kirim Laporan Sore Solar ke %s (%s): %v", r.RecipientName, target, err)
			failedList = append(failedList, fmt.Sprintf("%s (%v)", target, err))
		} else {
			sentCount++
			log.Printf("📨 [CronService] Berhasil kirim Laporan Sore Solar ke %s (%s)", r.RecipientName, target)
		}
		time.Sleep(500 * time.Millisecond)
	}

	if len(failedList) > 0 {
		if sentCount == 0 {
			return false, 0, fmt.Sprintf("Gagal kirim ke semua penerima (%s)", strings.Join(failedList, ", "))
		}
		return true, sentCount, fmt.Sprintf("Terkirim ke %d grup/nomor, sebagian gagal: %s", sentCount, strings.Join(failedList, ", "))
	}

	return true, sentCount, fmt.Sprintf("Laporan Sore Solar berhasil dikirim ke %d target WhatsApp", sentCount)
}

func (s *cronService) sendWhatsAppReport(jobNama string, startTime, finishTime time.Time, durationSec int, status string, jml int, message string) {
	var admins []struct {
		NoHp string `gorm:"column:no_hp"`
	}

	if err := s.db.Table("settings").
		Select("no_hp").
		Where("no_hp IS NOT NULL AND no_hp != '' AND no_hp != '0'").
		Find(&admins).Error; err != nil {
		log.Printf("[CronService] Error query settings: %v", err)
		return
	}

	if len(admins) == 0 {
		log.Println("[CronService] Tidak ada nomor WA di tabel settings untuk dikirimi laporan.")
		return
	}

	statusBadge := "✅ *SUKSES*"
	if status != "success" {
		statusBadge = "❌ *GAGAL*"
	}

	jmlLine := ""
	if jml > 0 {
		jmlLine = fmt.Sprintf("📦 *Jumlah Data:* %d baris\n", jml)
	}

	text := fmt.Sprintf(`🤖 *[CRON REPORT - ASM]*
━━━━━━━━━━━━━━━━━━━━
📌 *Job:* %s
⏱️ *Mulai:* %s WIB
🏁 *Selesai:* %s WIB (%ds)
📊 *Status:* %s
%s📝 *Keterangan:* %s
━━━━━━━━━━━━━━━━━━━━
_Sistem Otomatis ASM_`,
		jobNama,
		startTime.Format("02/01/2006 15:04:05"),
		finishTime.Format("02/01/2006 15:04:05"),
		durationSec,
		statusBadge,
		jmlLine,
		message,
	)

	for _, a := range admins {
		phone := strings.TrimSpace(a.NoHp)
		if phone != "" {
			go func(p string) {
				if err := s.waNotifier.SendMessage(p, text); err != nil {
					log.Printf("[CronService] Gagal kirim WA ke %s: %v", p, err)
				} else {
					log.Printf("[CronService] Berhasil kirim WA report ke %s", p)
				}
			}(phone)
		}
	}
}

func (s *cronService) GetJobs() ([]models.CronJob, error) {
	var jobs []models.CronJob
	err := s.db.Order("id ASC").Find(&jobs).Error
	return jobs, err
}

func (s *cronService) GetJobByID(id int) (*models.CronJob, error) {
	var job models.CronJob
	err := s.db.First(&job, id).Error
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *cronService) ToggleJob(id int) (bool, error) {
	var job models.CronJob
	if err := s.db.First(&job, id).Error; err != nil {
		return false, err
	}

	newStatus := 0
	if job.IsActive == 0 {
		newStatus = 1
	}

	err := s.db.Model(&job).Update("is_active", newStatus).Error
	return newStatus == 1, err
}

func (s *cronService) ResetJob(id int) error {
	var job models.CronJob
	if err := s.db.First(&job, id).Error; err != nil {
		return err
	}

	now := time.Now().In(s.wibLoc)

	// Tutup task log jika masih ada yang running/flag=0 di zz_schedule_task
	s.db.Model(&models.ScheduleTaskLog{}).
		Where("nama = ? AND flag = 0 AND finish_time IS NULL", job.Nama).
		Order("id DESC").Limit(1).
		Updates(map[string]interface{}{
			"finish_time": now,
			"flag":        2,
		})

	return s.db.Model(&job).Updates(map[string]interface{}{
		"is_running":   0,
		"last_status":  "failed",
		"last_message": fmt.Sprintf("Direset secara manual via Web Dashboard pada %s", now.Format("02/01/2006 15:04:05")),
	}).Error
}

func (s *cronService) UpdateJob(id int, req models.UpdateCronJobRequest) error {
	var job models.CronJob
	if err := s.db.First(&job, id).Error; err != nil {
		return err
	}

	updates := make(map[string]interface{})
	if req.Nama != "" {
		updates["nama"] = req.Nama
	}
	if req.Desc != "" {
		updates["desc"] = req.Desc
	}
	if req.CronExpr != "" {
		if _, err := s.cronParser.Parse(req.CronExpr); err != nil {
			return fmt.Errorf("format cron expression '%s' tidak valid: %v", req.CronExpr, err)
		}
		updates["cron_expr"] = req.CronExpr
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if req.NotifyWA != nil {
		updates["notify_wa"] = *req.NotifyWA
	}

	return s.db.Model(&job).Updates(updates).Error
}

func (s *cronService) GetLogs(tglAwal, tglAkhir string, limit int) ([]models.ScheduleTaskLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var logs []models.ScheduleTaskLog
	query := s.db.Model(&models.ScheduleTaskLog{})

	if tglAwal != "" {
		query = query.Where("DATE(running_time) >= ?", tglAwal)
	}
	if tglAkhir != "" {
		query = query.Where("DATE(running_time) <= ?", tglAkhir)
	}

	err := query.Order("id DESC").Limit(limit).Find(&logs).Error
	return logs, err
}


// executeWaScheduleReminders memproses pesan pengingat yang jatuh tempo dari tabel wa_schedules secara idempotent
func (s *cronService) executeWaScheduleReminders(now time.Time) (bool, int, string) {
	var schedules []models.WaSchedule
	err := s.db.Preload("Template").
		Where("is_active = 1 AND next_run_at IS NOT NULL AND next_run_at <= ?", now).
		Find(&schedules).Error
	if err != nil {
		return false, 0, fmt.Sprintf("Gagal query wa_schedules: %v", err)
	}

	if len(schedules) == 0 {
		return true, 0, "Tidak ada jadwal reminder yang jatuh tempo saat ini"
	}

	totalSent := 0
	totalFailed := 0

	for _, sched := range schedules {
		var recipients []models.WaScheduleRecipient
		if err := s.db.Where("schedule_id = ? AND is_active = 1", sched.ID).Find(&recipients).Error; err != nil {
			log.Printf("[CronService] Gagal query recipients untuk schedule %d: %v", sched.ID, err)
			continue
		}

		templateContent := ""
		templateKode := ""
		if sched.Template != nil {
			templateContent = sched.Template.MessageBody
			templateKode = sched.Template.Kode
		}

		scheduledFor := *sched.NextRunAt
		renderCache := &waRenderCache{}

		for _, recip := range recipients {
			// 1. Idempotency Guard: Cek apakah kombinasi (schedule_id, recipient_id, scheduled_for) sudah ada di wa_dispatch_logs
			var existCount int64
			s.db.Model(&models.WaDispatchLog{}).
				Where("schedule_id = ? AND recipient_id = ? AND scheduled_for = ?", sched.ID, recip.ID, scheduledFor).
				Count(&existCount)
			if existCount > 0 {
				log.Printf("[CronService] Skip reminder (sudah pernah dikirim untuk slot %s): Sched=%d Recip=%d", scheduledFor.Format("2006-01-02 15:04:05"), sched.ID, recip.ID)
				continue
			}

			// 2. Render Template
			msg := s.renderWaTemplate(templateContent, recip, scheduledFor, templateKode, renderCache)

			// 3. Kirim pesan WhatsApp
			sendErr := s.waNotifier.SendMessage(recip.ChatID, msg)
			dispatchedAt := time.Now().In(s.wibLoc)

			logEntry := models.WaDispatchLog{
				ScheduleID:   sched.ID,
				RecipientID:  recip.ID,
				ScheduledFor: scheduledFor,
				SentAt:       &dispatchedAt,
			}

			if sendErr != nil {
				totalFailed++
				errStr := sendErr.Error()
				logEntry.Statuss = "FAILED"
				logEntry.ResponseMeta = &errStr
				log.Printf("[CronService] Gagal kirim reminder WA ke %s: %v", recip.ChatID, sendErr)
			} else {
				totalSent++
				logEntry.Statuss = "SENT"
				successStr := "OK"
				logEntry.ResponseMeta = &successStr
				log.Printf("[CronService] Berhasil kirim reminder WA ke %s (%s)", recip.RecipientName, recip.ChatID)
			}

			_ = s.db.Create(&logEntry)
			time.Sleep(500 * time.Millisecond) // Throttling
		}

		// 4. Hitung next_run_at berikutnya
		updates := map[string]interface{}{
			"last_run_at": now,
		}

		switch strings.ToUpper(sched.ScheduleType) {
		case "ONCE":
			updates["is_active"] = 0
		case "DAILY":
			nextRun := scheduledFor.AddDate(0, 0, 1)
			updates["next_run_at"] = nextRun
		case "WEEKLY":
			nextRun := scheduledFor.AddDate(0, 0, 7)
			updates["next_run_at"] = nextRun
		case "CRON":
			if sched.CronExpr != nil && *sched.CronExpr != "" {
				parsedSched, err := s.cronParser.Parse(*sched.CronExpr)
				if err == nil {
					updates["next_run_at"] = parsedSched.Next(now)
				} else {
					log.Printf("[CronService] Error parsing cron_expr %s for schedule %d: %v", *sched.CronExpr, sched.ID, err)
				}
			}
		}

		s.db.Model(&models.WaSchedule{}).Where("id = ?", sched.ID).Updates(updates)
	}

	summaryMsg := fmt.Sprintf("Selesai memproses %d jadwal. Terkirim: %d, Gagal: %d", len(schedules), totalSent, totalFailed)
	return totalFailed == 0, totalSent, summaryMsg
}


// buildSolarStatusReport menghasilkan format rekap status solar per area berdasarkan query pagi/sore
func (s *cronService) buildSolarStatusReport(mode string) string {
	header := "*LAPORAN PAGI*\n\n"
	query := `
		SELECT u.area, u.unit, CASE WHEN dt.unit IS NULL THEN '❌' ELSE '✅' END AS icon
		FROM dt_solar_unit u
		LEFT JOIN(SELECT unit FROM dt_solar_autowa WHERE DATE(in_wa) = CURDATE() AND HOUR(in_wa) < 12 GROUP BY unit)AS dt ON u.unit = dt.unit
		WHERE u.aktif = 1 AND u.tangki = 'No'
		ORDER BY u.area, u.unit
	`
	if mode == "sore" {
		header = "*LAPORAN SORE*\n\n"
		query = `
			SELECT u.area, u.unit, CASE WHEN dt.unit IS NULL THEN '❌' ELSE '✅' END AS icon
			FROM dt_solar_unit u
			LEFT JOIN(SELECT unit FROM dt_solar_autowa WHERE DATE(in_wa) = CURDATE() AND HOUR(in_wa) BETWEEN 16 AND 18 GROUP BY unit)AS dt ON u.unit = dt.unit
			WHERE u.aktif = 1 AND u.tangki = 'No'
			ORDER BY u.area, u.unit
		`
	}

	var rows []struct {
		Area string
		Unit string
		Icon string
	}
	if err := s.db.Raw(query).Scan(&rows).Error; err != nil {
		log.Printf("[CronService] Gagal query buildSolarStatusReport(%s): %v", mode, err)
		return ""
	}

	type AreaGroup struct {
		Area  string
		Lines []string
	}
	var groups []AreaGroup
	groupMap := make(map[string]int)

	for _, r := range rows {
		areaName := strings.TrimSpace(r.Area)
		if areaName == "" {
			areaName = "LAINNYA"
		}
		idx, exists := groupMap[areaName]
		if !exists {
			idx = len(groups)
			groupMap[areaName] = idx
			groups = append(groups, AreaGroup{Area: areaName})
		}
		groups[idx].Lines = append(groups[idx].Lines, fmt.Sprintf("%s %s", r.Unit, r.Icon))
	}

	var sections []string
	for _, g := range groups {
		section := fmt.Sprintf("STATUS LAPORAN Unit %s:\n==========\n%s", strings.ToUpper(g.Area), strings.Join(g.Lines, "\n"))
		sections = append(sections, section)
	}

	return header + strings.Join(sections, "\n----------\n")
}

var reSpkPriorPlaceholder = regexp.MustCompile(`\{\{spkprior(?::([^}]+))?\}\}`)

type waRenderCache struct {
	pendingHarian *string
	solarPagi     *string
	solarSore     *string
	spkPrior      map[string]string
}

func (s *cronService) renderWaTemplate(templateBody string, recip models.WaScheduleRecipient, scheduledFor time.Time, templateKode string, cache *waRenderCache) string {
	msg := templateBody
	if cache == nil {
		cache = &waRenderCache{}
	}

	if strings.Contains(msg, "{{spkprior") && s.waNotifier != nil {
		if cache.spkPrior == nil {
			cache.spkPrior = make(map[string]string)
		}
		msg = reSpkPriorPlaceholder.ReplaceAllStringFunc(msg, func(match string) string {
			sub := reSpkPriorPlaceholder.FindStringSubmatch(match)
			siteArg := ""
			if len(sub) > 1 {
				siteArg = strings.TrimSpace(sub[1])
			}
			cacheKey := strings.ToLower(siteArg)
			if val, exists := cache.spkPrior[cacheKey]; exists {
				return val
			}
			val := s.waNotifier.GetSpkPriorMessage(siteArg)
			cache.spkPrior[cacheKey] = val
			return val
		})
	}

	if strings.Contains(msg, "{{pending_harian}}") {
		if cache.pendingHarian == nil && s.waNotifier != nil {
			txt := s.waNotifier.GetPendingHarianMessage()
			cache.pendingHarian = &txt
		}
		if cache.pendingHarian != nil {
			msg = strings.ReplaceAll(msg, "{{pending_harian}}", *cache.pendingHarian)
		}
	}
	if strings.Contains(msg, "{{status_solar_pagi}}") {
		if cache.solarPagi == nil {
			txt := s.buildSolarStatusReport("pagi")
			cache.solarPagi = &txt
		}
		msg = strings.ReplaceAll(msg, "{{status_solar_pagi}}", *cache.solarPagi)
	}
	if strings.Contains(msg, "{{status_solar_sore}}") {
		if cache.solarSore == nil {
			txt := s.buildSolarStatusReport("sore")
			cache.solarSore = &txt
		}
		msg = strings.ReplaceAll(msg, "{{status_solar_sore}}", *cache.solarSore)
	}
	if strings.Contains(msg, "{{status_laporan_solar}}") || strings.Contains(msg, "{{laporan_unit}}") {
		mode := "pagi"
		if scheduledFor.Hour() >= 15 || strings.Contains(strings.ToLower(templateKode), "sore") {
			mode = "sore"
		}
		var reportText string
		if mode == "sore" {
			if cache.solarSore == nil {
				txt := s.buildSolarStatusReport("sore")
				cache.solarSore = &txt
			}
			reportText = *cache.solarSore
		} else {
			if cache.solarPagi == nil {
				txt := s.buildSolarStatusReport("pagi")
				cache.solarPagi = &txt
			}
			reportText = *cache.solarPagi
		}
		msg = strings.ReplaceAll(msg, "{{status_laporan_solar}}", reportText)
		msg = strings.ReplaceAll(msg, "{{laporan_unit}}", reportText)
	}

	msg = strings.ReplaceAll(msg, "{{name}}", recip.RecipientName)
	msg = strings.ReplaceAll(msg, "{{nama}}", recip.RecipientName)
	msg = strings.ReplaceAll(msg, "{{target}}", recip.ChatID)
	msg = strings.ReplaceAll(msg, "{{time}}", scheduledFor.Format("15:04"))
	msg = strings.ReplaceAll(msg, "{{jam}}", scheduledFor.Format("15:04"))
	msg = strings.ReplaceAll(msg, "{{date}}", scheduledFor.Format("02/01/2006"))
	msg = strings.ReplaceAll(msg, "{{tanggal}}", scheduledFor.Format("02/01/2006"))

	// Replace params dari payload_json jika ada
	if recip.PayloadJSON != nil && *recip.PayloadJSON != "" {
		var params map[string]interface{}
		if err := json.Unmarshal([]byte(*recip.PayloadJSON), &params); err == nil {
			for k, v := range params {
				placeholder := fmt.Sprintf("{{%s}}", k)
				msg = strings.ReplaceAll(msg, placeholder, fmt.Sprintf("%v", v))
			}
		}
	}

	return msg
}
