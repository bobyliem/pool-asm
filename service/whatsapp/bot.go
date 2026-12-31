package whatsapp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"asm/models"
	"asm/service"

	"github.com/mdp/qrterminal/v3"
	"github.com/skip2/go-qrcode"
	_ "modernc.org/sqlite"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

type WhatsAppBot struct {
	client      *whatsmeow.Client
	container   *sqlstore.Container
	dbCsv       *gorm.DB
	dbHo        *gorm.DB
	syncService service.CsvSyncService

	qrText     string
	qrPNG      []byte
	isLoggedIn bool
	isConnected bool

	dedupMap             sync.Map
	storingMsgMap        sync.Map
	storingSenderMap     sync.Map
	pendingStoringLocMap sync.Map
	mu       sync.RWMutex
}

func NewWhatsAppBot(dbCsv, dbHo *gorm.DB, syncService service.CsvSyncService) *WhatsAppBot {
	return &WhatsAppBot{
		dbCsv:       dbCsv,
		dbHo:        dbHo,
		syncService: syncService,
	}
}

// Start menginisialisasi client WhatsMeow dan mulai koneksi ke WhatsApp
func (b *WhatsAppBot) Start() error {
	// 1. Siapkan folder data untuk file database session sqlite
	dataDir := "./data"
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return fmt.Errorf("failed to create data dir: %w", err)
	}

	dbPath := filepath.Join(dataDir, "whatsapp_session.db")
	dbUri := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_busy_timeout=5000", dbPath)

	logLevel := "DEBUG"
	clientLog := waLog.Stdout("WhatsMeow", logLevel, true)

	container, err := sqlstore.New(context.Background(), "sqlite", dbUri, clientLog)
	if err != nil {
		return fmt.Errorf("failed to init sqlstore: %w", err)
	}
	b.container = container

	// 2. Ambil atau buat device store
	deviceStore, err := container.GetFirstDevice(context.Background())
	if err != nil {
		return fmt.Errorf("failed to get first device: %w", err)
	}

	b.client = whatsmeow.NewClient(deviceStore, clientLog)
	b.client.AddEventHandler(b.eventHandler)
	b.client.EnableAutoReconnect = true

	// 3. Cek apakah sudah login sebelumnya
	if b.client.Store.ID == nil {
		// Device baru: butuh Scan QR
		qrChan, err := b.client.GetQRChannel(context.Background())
		if err != nil {
			return fmt.Errorf("failed to get qr channel: %w", err)
		}

		err = b.client.Connect()
		if err != nil {
			return fmt.Errorf("failed to connect client: %w", err)
		}

		go b.handleQRChannel(qrChan)
	} else {
		// Sudah ada session tersimpan
		b.mu.Lock()
		b.isLoggedIn = true
		b.mu.Unlock()

		err = b.client.Connect()
		if err != nil {
			fmt.Printf("⚠️ [WhatsApp] Gagal konek awal sesi tersimpan (%v), watchdog akan mencoba reconnect berkala...\n", err)
		} else {
			fmt.Printf("✅ [WhatsApp] Terkoneksi kembali dengan nomor: %s\n", b.client.Store.ID.User)
		}
	}

	// Rutin pembersihan deduplikasi setiap 5 menit
	go b.cleanupDedupLoop()

	// Rutin watchdog pemeriksa koneksi setiap 15 detik jika terputus
	go b.watchdogLoop()

	return nil
}

// watchdogLoop memeriksa koneksi WhatsApp setiap 15 detik. Jika device login tapi offline, ia akan mencoba reconnect otomatis.
func (b *WhatsAppBot) watchdogLoop() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		if b.IsLoggedIn() && !b.IsConnected() {
			if b.client != nil {
				fmt.Println("⚠️ [WhatsApp Watchdog] Sesi login terdeteksi tapi koneksi offline, mencoba reconnect otomatis...")
				if err := b.client.Connect(); err != nil {
					fmt.Printf("⚠️ [WhatsApp Watchdog] Reconnect gagal: %v\n", err)
				} else {
					fmt.Println("✅ [WhatsApp Watchdog] Reconnect berhasil!")
				}
			}
		}
	}
}

// handleQRChannel mendengarkan pembaruan QR Code dari WhatsApp
func (b *WhatsAppBot) handleQRChannel(qrChan <-chan whatsmeow.QRChannelItem) {
	for evt := range qrChan {
		switch evt.Event {
		case "code":
			b.mu.Lock()
			b.qrText = evt.Code
			// Generate PNG untuk akses via Web Browser (http://localhost:8080/wa/qr)
			png, err := qrcode.Encode(evt.Code, qrcode.Medium, 300)
			if err == nil {
				b.qrPNG = png
			}
			b.mu.Unlock()

			// Tampilkan QR Code langsung di Terminal Console
			fmt.Println("\n==================================================================")
			fmt.Println("📲 SCAN QR CODE INI DENGAN WHATSAPP (Perangkat Tertaut):")
			fmt.Println("   Atau buka di browser: http://localhost:8080/wa/qr")
			fmt.Println("==================================================================")
			qrterminal.GenerateHalfBlock(evt.Code, qrterminal.L, os.Stdout)
			fmt.Println("==================================================================")

		case "success":
			b.mu.Lock()
			b.isLoggedIn = true
			b.isConnected = true
			b.qrText = ""
			b.qrPNG = nil
			b.mu.Unlock()
			fmt.Println("✅ [WhatsApp] Login WhatsApp BERHASIL! Session tersimpan.")
			return

		case "timeout":
			fmt.Println("⚠️ [WhatsApp] QR Code timeout / kedaluwarsa. Membuka peluang request QR baru.")
			b.mu.Lock()
			b.qrText = ""
			b.qrPNG = nil
			b.mu.Unlock()
			if b.client != nil {
				b.client.Disconnect()
			}
			return

		case "error":
			fmt.Printf("❌ [WhatsApp QR Channel Error]: %v\n", evt.Error)
			b.mu.Lock()
			b.qrText = ""
			b.qrPNG = nil
			b.mu.Unlock()
			if b.client != nil {
				b.client.Disconnect()
			}
			return

		default:
			fmt.Printf("⚠️ [WhatsApp] QR Event: %s\n", evt.Event)
		}
	}
}

// RequestNewQR memaksa pembuatan QR code baru jika belum login
func (b *WhatsAppBot) RequestNewQR() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.IsLoggedIn() {
		return nil
	}

	if b.client == nil {
		return fmt.Errorf("client whatsapp belum siap")
	}

	// Putuskan koneksi terlebih dahulu karena GetQRChannel harus dipanggil sebelum Connect()
	if b.client.IsConnected() {
		b.client.Disconnect()
		time.Sleep(300 * time.Millisecond)
	}

	qrChan, err := b.client.GetQRChannel(context.Background())
	if err != nil {
		return fmt.Errorf("gagal mendapatkan qr channel: %w", err)
	}

	if err := b.client.Connect(); err != nil {
		return fmt.Errorf("gagal menghubungkan client: %w", err)
	}

	go b.handleQRChannel(qrChan)
	return nil
}

// ForceReconnect memaksa pemutusan koneksi WebSocket dan menghubungkan kembali
func (b *WhatsAppBot) ForceReconnect() error {
	if b.client == nil {
		return fmt.Errorf("client whatsapp belum terinisialisasi")
	}

	if !b.IsLoggedIn() {
		return b.RequestNewQR()
	}

	b.client.Disconnect()
	time.Sleep(500 * time.Millisecond)
	return b.client.Connect()
}

// PairPhone meminta kode pairing 8-karakter dari WhatsApp untuk ditautkan via nomor telepon
func (b *WhatsAppBot) PairPhone(phone string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.client == nil {
		return "", fmt.Errorf("client WhatsApp belum terinisialisasi")
	}
	if b.IsLoggedIn() {
		return "", fmt.Errorf("WhatsApp sudah terhubung")
	}

	// Bersihkan karakter non-digit
	cleanPhone := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, phone)

	if strings.HasPrefix(cleanPhone, "0") {
		cleanPhone = "62" + strings.TrimPrefix(cleanPhone, "0")
	}

	if len(cleanPhone) < 8 {
		return "", fmt.Errorf("nomor telepon tidak valid (minimal 8 digit)")
	}

	// Pastikan client terhubung ke WebSocket
	if !b.client.IsConnected() {
		qrChan, err := b.client.GetQRChannel(context.Background())
		if err != nil {
			return "", fmt.Errorf("gagal inisialisasi QR channel: %w", err)
		}
		if err := b.client.Connect(); err != nil {
			return "", fmt.Errorf("gagal menghubungkan ke server WhatsApp: %w", err)
		}
		go b.handleQRChannel(qrChan)
		time.Sleep(1200 * time.Millisecond)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	code, err := b.client.PairPhone(ctx, cleanPhone, true, whatsmeow.PairClientChrome, "Chrome (Windows)")
	if err != nil {
		return "", fmt.Errorf("gagal meminta kode pairing dari WhatsApp: %w", err)
	}

	fmt.Printf("📲 [WhatsApp] Kode Pairing Dibuat untuk nomor %s: %s\n", cleanPhone, code)
	return code, nil
}

// ResetSession melakukan logout, membersihkan session database, dan memulai sesi scan QR baru
func (b *WhatsAppBot) ResetSession() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := b.client.Logout(ctx)
		cancel()
		if err != nil {
			b.client.Disconnect()
			if b.client.Store != nil {
				_ = b.client.Store.Delete(context.Background())
			}
		}
	}

	b.isLoggedIn = false
	b.isConnected = false
	b.qrText = ""
	b.qrPNG = nil

	if b.container != nil {
		// Bersihkan semua device lama agar kunci kriptografi baru tidak berkonflik
		if devs, err := b.container.GetAllDevices(context.Background()); err == nil {
			for _, dev := range devs {
				_ = b.container.DeleteDevice(context.Background(), dev)
			}
		}

		deviceStore, err := b.container.GetFirstDevice(context.Background())
		if err != nil {
			return fmt.Errorf("failed to get new device store: %w", err)
		}
		logLevel := "DEBUG"
		clientLog := waLog.Stdout("WhatsMeow", logLevel, true)
		b.client = whatsmeow.NewClient(deviceStore, clientLog)
		b.client.AddEventHandler(b.eventHandler)
		b.client.EnableAutoReconnect = true

		qrChan, err := b.client.GetQRChannel(context.Background())
		if err == nil {
			if err := b.client.Connect(); err == nil {
				go b.handleQRChannel(qrChan)
			}
		}
	}

	return nil
}

// Stop mematikan koneksi WhatsApp dengan aman
func (b *WhatsAppBot) Stop() {
	if b.client != nil {
		b.client.Disconnect()
	}
	if b.container != nil {
		b.container.Close()
	}
}

// IsLoggedIn mengecek apakah bot sudah terhubung/memiliki device store yang valid
func (b *WhatsAppBot) IsLoggedIn() bool {
	if b.client == nil || b.client.Store == nil {
		return false
	}
	return b.client.Store.ID != nil
}

// IsConnected mengecek apakah socket client sedang aktif terhubung ke WhatsApp server
func (b *WhatsAppBot) IsConnected() bool {
	return b.client != nil && b.client.IsConnected()
}

// GetQR mengembalikan teks QR, PNG bytes, dan status login
func (b *WhatsAppBot) GetQR() (string, []byte, bool) {
	b.mu.RLock()
	qrText := b.qrText
	qrPNG := b.qrPNG
	b.mu.RUnlock()

	isLoggedIn := b.IsLoggedIn()
	isConnected := b.client != nil && b.client.IsConnected()

	// Jika belum login dan QR belum ada / expired, picu request QR baru
	if !isLoggedIn && len(qrPNG) == 0 {
		go func() {
			_ = b.RequestNewQR()
		}()
	} else if isLoggedIn && !isConnected {
		// Jika SUDAH login tapi terputus koneksi (jaringan drop), hubungkan ulang tanpa meminta QR!
		go func() {
			if b.client != nil {
				_ = b.client.Connect()
			}
		}()
	}

	return qrText, qrPNG, isLoggedIn
}

// GetStatus mengembalikan status detail koneksi
func (b *WhatsAppBot) GetStatus() map[string]interface{} {
	b.mu.RLock()
	defer b.mu.RUnlock()

	status := "OFFLINE"
	phone := "-"
	isLoggedIn := b.IsLoggedIn()

	if b.client != nil {
		if b.client.IsConnected() {
			status = "CONNECTED"
		}
		if b.client.Store != nil && b.client.Store.ID != nil {
			phone = b.client.Store.ID.User
		}
	}

	return map[string]interface{}{
		"status":       status,
		"is_logged_in": isLoggedIn,
		"phone":        phone,
		"time":         time.Now().Format("2006-01-02 15:04:05"),
	}
}

// SendMessage mengirim pesan teks ke nomor WhatsApp penerima (mendukung personal & grup)
func (b *WhatsAppBot) SendMessage(recipientPhone, text string) error {
	if b.client == nil || !b.client.IsConnected() {
		return fmt.Errorf("client whatsapp not connected")
	}

	var recipientJID types.JID
	if strings.HasSuffix(recipientPhone, "@g.us") {
		parsed, err := types.ParseJID(recipientPhone)
		if err != nil {
			return fmt.Errorf("invalid group JID: %s", recipientPhone)
		}
		recipientJID = parsed
	} else {
		_, _, p62 := CleanPhone(recipientPhone)
		if p62 == "" {
			return fmt.Errorf("invalid recipient phone: %s", recipientPhone)
		}
		recipientJID = types.NewJID(p62, types.DefaultUserServer)
	}

	msg := &waProto.Message{
		Conversation: proto.String(text),
	}

	_, err := b.client.SendMessage(context.Background(), recipientJID, msg)
	return err
}

// GetPendingHarianMessage menghasilkan pesan rekap pending harian yang sama persis dengan keyword /pendingharian
func (b *WhatsAppBot) GetPendingHarianMessage() string {
	b.autoTriggerSync()
	return HandleCommandPendingHarian(b.dbCsv)
}

// GetLaporanSolarPagiMessage menghasilkan pesan rekap status laporan solar pagi hari
func (b *WhatsAppBot) GetLaporanSolarPagiMessage() string {
	return HandleCommandLaporanSolarPagi(b.dbCsv)
}

// GetLaporanSolarSoreMessage menghasilkan pesan rekap status laporan solar sore hari
func (b *WhatsAppBot) GetLaporanSolarSoreMessage() string {
	return HandleCommandLaporanSolarSore(b.dbCsv)
}

// GetSpkPriorMessage menghasilkan pesan rekap prioritas SPK mekanik dari DB HO (sama dengan /spkprior [site])
func (b *WhatsAppBot) GetSpkPriorMessage(site string) string {
	return HandleCommandSpkPrior(b.dbHo, site)
}

// extractMessageBody mengekstrak isi teks pesan dari berbagai wrapper pesan whatsmeow (termasuk caption gambar/foto, video, dokumen, maupun disappearing / ephemeral message)
func extractMessageBody(msg *waProto.Message) string {
	if msg == nil {
		return ""
	}
	if msg.GetConversation() != "" {
		return msg.GetConversation()
	}
	if msg.GetExtendedTextMessage() != nil && msg.GetExtendedTextMessage().GetText() != "" {
		return msg.GetExtendedTextMessage().GetText()
	}
	// Caption dari Gambar/Foto (saat kirim foto meteran/alat berat beserta teks)
	if msg.GetImageMessage() != nil && msg.GetImageMessage().GetCaption() != "" {
		return msg.GetImageMessage().GetCaption()
	}
	// Caption dari Video
	if msg.GetVideoMessage() != nil && msg.GetVideoMessage().GetCaption() != "" {
		return msg.GetVideoMessage().GetCaption()
	}
	// Caption dari Dokumen
	if msg.GetDocumentMessage() != nil && msg.GetDocumentMessage().GetCaption() != "" {
		return msg.GetDocumentMessage().GetCaption()
	}
	if msg.GetEphemeralMessage() != nil && msg.GetEphemeralMessage().GetMessage() != nil {
		return extractMessageBody(msg.GetEphemeralMessage().GetMessage())
	}
	if msg.GetViewOnceMessage() != nil && msg.GetViewOnceMessage().GetMessage() != nil {
		return extractMessageBody(msg.GetViewOnceMessage().GetMessage())
	}
	if msg.GetViewOnceMessageV2() != nil && msg.GetViewOnceMessageV2().GetMessage() != nil {
		return extractMessageBody(msg.GetViewOnceMessageV2().GetMessage())
	}
	if msg.GetDocumentWithCaptionMessage() != nil && msg.GetDocumentWithCaptionMessage().GetMessage() != nil {
		return extractMessageBody(msg.GetDocumentWithCaptionMessage().GetMessage())
	}
	return ""
}

// unwrapMessage membuka wrapper Ephemeral/ViewOnce pada pesan whatsmeow.
func unwrapMessage(msg *waProto.Message) *waProto.Message {
	if msg == nil {
		return nil
	}
	if msg.GetEphemeralMessage() != nil && msg.GetEphemeralMessage().GetMessage() != nil {
		return unwrapMessage(msg.GetEphemeralMessage().GetMessage())
	}
	if msg.GetViewOnceMessage() != nil && msg.GetViewOnceMessage().GetMessage() != nil {
		return unwrapMessage(msg.GetViewOnceMessage().GetMessage())
	}
	if msg.GetViewOnceMessageV2() != nil && msg.GetViewOnceMessageV2().GetMessage() != nil {
		return unwrapMessage(msg.GetViewOnceMessageV2().GetMessage())
	}
	if msg.GetDocumentWithCaptionMessage() != nil && msg.GetDocumentWithCaptionMessage().GetMessage() != nil {
		return unwrapMessage(msg.GetDocumentWithCaptionMessage().GetMessage())
	}
	return msg
}

// extractLocationInfo mengekstrak URL Google Maps dari pesan Share Location / Live Location WhatsApp.
func extractLocationInfo(msg *waProto.Message) (string, bool) {
	inner := unwrapMessage(msg)
	if inner == nil {
		return "", false
	}
	if loc := inner.GetLocationMessage(); loc != nil {
		if loc.DegreesLatitude != nil && loc.DegreesLongitude != nil {
			return fmt.Sprintf("https://maps.google.com/?q=%.7f,%.7f", loc.GetDegreesLatitude(), loc.GetDegreesLongitude()), loc.GetIsLive()
		}
		if u := strings.TrimSpace(loc.GetURL()); u != "" {
			return u, loc.GetIsLive()
		}
	}
	if live := inner.GetLiveLocationMessage(); live != nil {
		if live.DegreesLatitude != nil && live.DegreesLongitude != nil {
			return fmt.Sprintf("https://maps.google.com/?q=%.7f,%.7f", live.GetDegreesLatitude(), live.GetDegreesLongitude()), true
		}
	}
	return "", false
}

// extractQuotedStanzaID mengambil ID pesan yang di-reply/quote dari ContextInfo jika ada.
func extractQuotedStanzaID(msg *waProto.Message) string {
	inner := unwrapMessage(msg)
	if inner == nil {
		return ""
	}
	if ext := inner.GetExtendedTextMessage(); ext != nil && ext.GetContextInfo() != nil {
		return ext.GetContextInfo().GetStanzaID()
	}
	if loc := inner.GetLocationMessage(); loc != nil && loc.GetContextInfo() != nil {
		return loc.GetContextInfo().GetStanzaID()
	}
	if live := inner.GetLiveLocationMessage(); live != nil && live.GetContextInfo() != nil {
		return live.GetContextInfo().GetStanzaID()
	}
	if img := inner.GetImageMessage(); img != nil && img.GetContextInfo() != nil {
		return img.GetContextInfo().GetStanzaID()
	}
	return ""
}

// extractImageMessage mengekstrak ImageMessage dari pesan WhatsApp (termasuk Ephemeral/ViewOnce).
func extractImageMessage(msg *waProto.Message) *waProto.ImageMessage {
	inner := unwrapMessage(msg)
	if inner == nil {
		return nil
	}
	return inner.GetImageMessage()
}

// isAllowedSelfMessage mengecek apakah pesan dari nomor bot sendiri diizinkan untuk diproses
func isBotStoringReply(body string) bool {
	s := strings.TrimSpace(body)
	prefixes := []string{
		"✅ *Data storing diterima*",
		"⚠️ *Data storing terindikasi tidak lengkap",
		"⚠️ *Laporan storing duplikat",
		"📍 *Lokasi Maps diterima",
		"❌ Database tidak terhubung",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func (b *WhatsAppBot) isAllowedSelfStoringMessage(chatJID types.JID, body, mapsURL string) bool {
	targetGroup := GetTargetStoringGroup(b.dbCsv)
	if targetGroup == "" || chatJID.String() != targetGroup {
		return false
	}
	if isBotStoringReply(body) {
		return false
	}
	if mapsURL != "" {
		return true
	}
	if isStoringReport(body) {
		return true
	}
	if body != "" && !strings.HasPrefix(strings.TrimSpace(body), "/") && ExtractGoogleMapsURL(body) != "" {
		return true
	}
	return false
}

func isAllowedSelfMessage(body string) bool {
	lower := strings.ToLower(strings.TrimSpace(body))
	if strings.HasPrefix(lower, "/") {
		return true
	}
	prefixes := []string{
		"idgroup", "idgrup", "infogroup", "infogrup", "groupid", "grupid", "cekid",
		"setgroupsolar", "setgrupsolar", "unsetgroupsolar", "unsetgrupsolar",
		"setgroupstoring", "setgrupstoring", "unsetgroupstoring", "unsetgrupstoring",
		"help", "bantuan",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	return false
}

// eventHandler menangani semua event pesan masuk dari WhatsApp
func (b *WhatsAppBot) eventHandler(evt interface{}) {
	switch v := evt.(type) {
	case *events.PairSuccess:
		b.mu.Lock()
		b.isLoggedIn = true
		b.isConnected = true
		b.qrText = ""
		b.qrPNG = nil
		b.mu.Unlock()
		fmt.Printf("✅ [WhatsApp] Pairing BERHASIL! Terhubung dengan nomor: %s (LID: %s)\n", v.ID.User, v.LID.User)

	case *events.PairError:
		b.mu.Lock()
		b.isLoggedIn = false
		b.isConnected = false
		b.qrText = ""
		b.qrPNG = nil
		b.mu.Unlock()
		fmt.Printf("❌ [WhatsApp Pairing GAGAL]: %v (ID: %v, Platform: %s)\n", v.Error, v.ID, v.Platform)

	case *events.Connected:
		b.mu.Lock()
		b.isConnected = true
		b.isLoggedIn = true
		b.mu.Unlock()
		fmt.Println("✅ [WhatsApp] Connected to WhatsApp Server.")

	case *events.Disconnected:
		b.mu.Lock()
		b.isConnected = false
		b.mu.Unlock()
		fmt.Println("⚠️ [WhatsApp] Disconnected from WhatsApp Server (AutoReconnect aktif).")

	case *events.ConnectFailure:
		b.mu.Lock()
		b.isConnected = false
		b.mu.Unlock()
		fmt.Printf("⚠️ [WhatsApp] Connect Failure: %s (Reason: %v)\n", v.PermanentDisconnectDescription(), v.Reason)

	case *events.StreamReplaced:
		b.mu.Lock()
		b.isConnected = false
		b.mu.Unlock()
		fmt.Println("🚨 [WhatsApp] STREAM REPLACED: Sesi dibuka oleh instance lain! WhatsApp hanya mengizinkan 1 koneksi aktif per sesi.")

	case *events.LoggedOut:
		b.mu.Lock()
		b.isLoggedIn = false
		b.isConnected = false
		b.mu.Unlock()
		fmt.Printf("❌ [WhatsApp] Bot telah Logged Out dari WhatsApp: %s (Reason: %v)\n", v.PermanentDisconnectDescription(), v.Reason)

	case *events.Message:
		// 1. Ekstrak isi teks pesan dan/atau koordinat Share Location WhatsApp
		body := strings.TrimSpace(extractMessageBody(v.Message))
		mapsURL, isLiveLoc := extractLocationInfo(v.Message)
		quotedMsgID := extractQuotedStanzaID(v.Message)
		if body == "" && mapsURL == "" {
			return
		}

		// Abaikan pesan dari diri sendiri, KECUALI command bot atau pesan/forward storing di grup storing resmi
		if v.Info.IsFromMe && !isAllowedSelfMessage(body) && !b.isAllowedSelfStoringMessage(v.Info.Chat, body, mapsURL) {
			return
		}

		// 2. Abaikan status/broadcast
		if v.Info.Chat.Server == types.BroadcastServer || v.Info.Chat.User == "status" {
			return
		}

		// 3. Anti-Duplikat: Cek Message ID
		msgID := v.Info.ID
		if _, exists := b.dedupMap.LoadOrStore(msgID, time.Now()); exists {
			return // Pesan duplikat diabaikan
		}

		// 5. Resolusi Nomor Pengirim untuk Cek Hak Akses (konversi LID ke nomor telepon asli jika perlu)
		senderPhone := b.resolveSenderPhone(v)
		if mapsURL != "" && body == "" {
			fmt.Printf("[WhatsApp] Share Location dari %s (Chat: %s) -> Nomor Asli: %s | Maps: %s (live=%v)\n",
				v.Info.Sender, v.Info.Chat, senderPhone, mapsURL, isLiveLoc)
			if reply := b.handleStoringLocation(v.Info.Chat, senderPhone, quotedMsgID, mapsURL); reply != "" {
				b.replyText(v.Info.Chat, reply)
			}
			return
		}

		fmt.Printf("[WhatsApp] Pesan dari %s (Alt: %s, Chat: %s) -> Nomor Asli: %s | Pesan: %s\n",
			v.Info.Sender, v.Info.SenderAlt, v.Info.Chat, senderPhone, body)

		// Jika dari grup, senderJID adalah orangnya. Chat target reply adalah grupnya.
		targetChat := v.Info.Chat

		// 6. Jalankan router perintah
		waTimestamp := v.Info.Timestamp
		hasPhoto := extractImageMessage(v.Message) != nil
		b.handleIncomingCommand(targetChat, v.Info.Sender, senderPhone, msgID, quotedMsgID, body, hasPhoto, &waTimestamp)
	}
}

// resolveSenderPhone menyelesaikan nomor telepon pengirim dari berbagai format WhatsApp (termasuk Privacy LID)
func (b *WhatsAppBot) resolveSenderPhone(msg *events.Message) string {
	info := msg.Info

	// 1. Jika SenderAlt terisi nomor telepon (WhatsApp mengisi participant_pn / sender_pn saat Sender adalah LID)
	if (info.SenderAlt.Server == types.DefaultUserServer || info.SenderAlt.Server == types.LegacyUserServer) && info.SenderAlt.User != "" {
		return info.SenderAlt.User
	}

	// 2. Jika Sender sendiri adalah nomor telepon biasa (@s.whatsapp.net)
	if (info.Sender.Server == types.DefaultUserServer || info.Sender.Server == types.LegacyUserServer) && info.Sender.User != "" {
		return info.Sender.User
	}

	// 3. Untuk DM langsung (bukan grup), cek apakah Chat JID adalah nomor telepon
	if !info.IsGroup && (info.Chat.Server == types.DefaultUserServer || info.Chat.Server == types.LegacyUserServer) && info.Chat.User != "" {
		return info.Chat.User
	}

	// 4. Cari dari mapping internal whatsmeow LID Store (whatsmeow_lid_map di SQLite)
	if b.client != nil && b.client.Store != nil && b.client.Store.LIDs != nil {
		if pnJID, err := b.client.Store.LIDs.GetPNForLID(context.Background(), info.Sender); err == nil && !pnJID.IsEmpty() {
			if pnJID.User != "" {
				return pnJID.User
			}
		}
		if !info.IsGroup {
			if pnJID, err := b.client.Store.LIDs.GetPNForLID(context.Background(), info.Chat); err == nil && !pnJID.IsEmpty() {
				if pnJID.User != "" {
					return pnJID.User
				}
			}
		}
	}

	// Fallback jika tidak ditemukan
	return info.Sender.User
}

// handleIncomingCommand memproses keyword dan mengirimkan balasan
func (b *WhatsAppBot) handleIncomingCommand(chatJID, senderJID types.JID, senderPhone, msgID, quotedMsgID, body string, hasPhoto bool, waTimestamp *time.Time) {
	// --- Deteksi Laporan Mobil Storing (bukan perintah slash, tapi teks bebas) ---
	if isStoringReport(body) {
		reply, entry := b.handleStoringReport(chatJID, msgID, senderPhone, body, hasPhoto, waTimestamp)
		if reply != "" {
			replyID := b.replyTextWithID(chatJID, reply)
			if entry != nil && replyID != "" {
				b.storingMsgMap.Store(replyID, entry)
			}
		}
		return
	}
	// --- Deteksi Link Google Maps susulan untuk Laporan Storing ---
	if !strings.HasPrefix(strings.TrimSpace(body), "/") {
		if mapsURL := ExtractGoogleMapsURL(body); mapsURL != "" {
			if reply := b.handleStoringLocation(chatJID, senderPhone, quotedMsgID, mapsURL); reply != "" {
				b.replyText(chatJID, reply)
				return
			}
		}
	}
	// --- Deteksi Laporan Solar (bukan perintah slash, tapi teks bebas) ---
	if isSolarReport(body) {
		reply := b.handleSolarReport(chatJID, body, senderPhone, waTimestamp)
		if reply != "" {
			b.replyText(chatJID, reply)
		}
		return
	}

	cleanBody := strings.TrimSpace(body)
	parts := strings.Fields(cleanBody)
	if len(parts) == 0 {
		return
	}

	// Tangani format mention bot di grup: misal "@628xxx /idgroup" atau "@bot idgroup"
	if strings.HasPrefix(parts[0], "@") && len(parts) > 1 {
		parts = parts[1:]
	}

	rawCmd := parts[0]
	// Hapus suffix mention pada command, misal "/idgroup@s.whatsapp.net" -> "/idgroup"
	if idx := strings.Index(rawCmd, "@"); idx != -1 {
		rawCmd = rawCmd[:idx]
	}
	command := strings.ToLower(rawCmd)

	parameter := ""
	if len(parts) > 1 {
		// Ambil sisa teks setelah keyword
		idx := strings.Index(cleanBody, parts[0]) + len(parts[0])
		parameter = strings.TrimSpace(cleanBody[idx:])
	}

	// Daftar Perintah yang diproteksi otorisasi (/idgroup dan /setgroupsolar tidak diblokir di sini)
	protectedCommands := map[string]bool{
		"/spk": true, "/nopol": true, "/omsetclosing": true,
		"/omset": true, "/omsetpending": true, "/infolelang": true,
		"/updatelelang": true, "/pendingharian": true, "/pendingharian2": true, "/tarikdata": true, "/sync": true,
		"/help": true, "/bantuan": true, "/helpadmin": true, "/bantuanadmin": true,
		"/laporansolarpagi": true, "/laporanpagisolar": true,
		"/laporansolarsore": true, "/laporansoresolar": true,
		"/unit": true, "/spkprior": true,
	}

	if protectedCommands[command] {
		allowed, accessMsg := CheckUserAccess(b.dbCsv, senderPhone)
		if !allowed {
			b.replyText(chatJID, accessMsg)
			return
		}
	}

	var reply string

	switch command {
	case "/spk":
		reply = HandleCommandSpk(b.dbCsv, parameter)

	case "/nopol":
		reply = HandleCommandNopol(b.dbCsv, parameter)

	case "/omsetclosing":
		// Auto trigger sync jika perlu
		b.autoTriggerSync()
		reply = HandleCommandOmsetClosing(b.dbCsv)

	case "/omset":
		b.autoTriggerSync()
		reply = HandleCommandOmset(b.dbCsv, parameter)

	case "/omsetpending":
		b.autoTriggerSync()
		reply = HandleCommandOmsetPending(b.dbCsv, parameter)

	case "/infolelang":
		reply = HandleCommandInfoLelang(b.dbCsv, parameter)

	case "/updatelelang":
		reply = HandleCommandUpdateLelang(b.dbCsv, parameter)

	case "/pendingharian":
		b.autoTriggerSync()
		if parameter == "2" {
			reply = HandleCommandPendingHarian2(b.dbCsv)
		} else {
			reply = HandleCommandPendingHarian(b.dbCsv)
		}

	case "/pendingharian2":
		b.autoTriggerSync()
		reply = HandleCommandPendingHarian2(b.dbCsv)

	case "/laporansolarpagi", "/laporanpagisolar":
		reply = HandleCommandLaporanSolarPagi(b.dbCsv)

	case "/laporansolarsore", "/laporansoresolar":
		reply = HandleCommandLaporanSolarSore(b.dbCsv)

	case "/unit":
		reply = HandleCommandUnit(b.dbCsv, parameter)

	case "/spkprior":
		reply = HandleCommandSpkPrior(b.dbHo, parameter)

	case "/registrasi":
		reply = HandleCommandRegistrasi(b.dbCsv, b, senderJID, senderPhone, parameter)

	case "/aktifasi":
		reply = HandleCommandAktifasi(b.dbCsv, b, senderPhone, parameter)

	case "/tarikdata", "/sync":
		reply = b.handleCommandTarikData(senderPhone)

	case "/help", "/bantuan":
		reply = HandleCommandHelp()

	case "/helpadmin", "/bantuanadmin":
		reply = HandleCommandHelpAdmin(b.dbCsv, senderPhone)

	case "/idgrup", "/idgroup", "/infogrup", "/infogroup", "/groupid", "/grupid", "/cekid",
		"idgrup", "idgroup", "infogrup", "infogroup", "groupid", "grupid", "cekid":
		reply = b.handleCommandIdGrup(chatJID, senderPhone)

	case "/setgrupsolar", "/setgroupsolar", "setgrupsolar", "setgroupsolar":
		reply = b.handleCommandSetGrupSolar(chatJID, senderPhone, parameter)

	case "/unsetgrupsolar", "/unsetgroupsolar", "unsetgrupsolar", "unsetgroupsolar":
		reply = b.handleCommandUnsetGrupSolar(chatJID, senderPhone)

	case "/setgrupstoring", "/setgroupstoring", "setgrupstoring", "setgroupstoring":
		reply = b.handleCommandSetGrupStoring(chatJID, senderPhone, parameter)

	case "/unsetgrupstoring", "/unsetgroupstoring", "unsetgrupstoring", "unsetgroupstoring":
		reply = b.handleCommandUnsetGrupStoring(chatJID, senderPhone)

	case "/cekunit", "cekunit":
		reply = b.handleCommandCekUnit(parameter)



	default:
		// Bukan keyword terdaftar, abaikan
		return
	}

	if reply != "" {
		b.replyText(chatJID, reply)
	}
}

// replyText mengirim balasan langsung ke chat pengirim
func (b *WhatsAppBot) replyText(chatJID types.JID, text string) {
	_ = b.replyTextWithID(chatJID, text)
}

// replyTextWithID mengirim balasan langsung ke chat pengirim dan mengembalikan message ID hasil kirim
func (b *WhatsAppBot) replyTextWithID(chatJID types.JID, text string) string {
	if b.client == nil || !b.client.IsConnected() {
		return ""
	}

	// Simulasi status mengetik (typing indicator) untuk naturalitas & mencegah deteksi spam
	_ = b.client.SendChatPresence(context.Background(), chatJID, types.ChatPresenceComposing, types.ChatPresenceMediaText)
	time.Sleep(300 * time.Millisecond)

	msg := &waProto.Message{
		Conversation: proto.String(text),
	}

	resp, err := b.client.SendMessage(context.Background(), chatJID, msg)
	_ = b.client.SendChatPresence(context.Background(), chatJID, types.ChatPresencePaused, types.ChatPresenceMediaText)
	if err != nil {
		fmt.Printf("⚠️ [WhatsApp] Error sending reply to %s: %v\n", chatJID.String(), err)
		return ""
	}
	return resp.ID
}

// handleCommandTarikData: sinkronisasi spreadsheet manual oleh admin
func (b *WhatsAppBot) handleCommandTarikData(senderPhone string) string {
	if !IsAdmin(b.dbCsv, senderPhone) {
		return "⛔ Maaf, perintah */tarikdata* hanya dapat dijalankan oleh Admin."
	}

	if b.syncService == nil {
		return "❌ Service sinkronisasi data tidak tersedia."
	}

	success, msg := b.syncService.TriggerSync("")
	if !success {
		return fmt.Sprintf("⏳ *SINKRONISASI DATA SEDANG BERJALAN*\n------------------------------\n%s", msg)
	}

	return fmt.Sprintf("✅ *SINKRONISASI DATA BERHASIL*\n------------------------------\nData CSV telah selesai ditarik dan diperbarui ke database.\n\nSilakan ketik */omset* untuk melihat rekap data terbaru.")
}

// autoTriggerSync menjalankan sinkronisasi jika data terakhir sudah > 3 jam
func (b *WhatsAppBot) autoTriggerSync() {
	if b.dbCsv == nil || b.syncService == nil {
		return
	}

	var check struct {
		DiffSec int64 `gorm:"column:diff_sec"`
	}
	err := b.dbCsv.Raw(`
		SELECT TIMESTAMPDIFF(SECOND, COALESCE(finished, started, created), NOW()) AS diff_sec
		FROM log_imp
		ORDER BY id DESC
		LIMIT 1
	`).Scan(&check).Error

	if err == nil && check.DiffSec > 10800 {
		go b.syncService.TriggerSync("")
	}
}

// cleanupDedupLoop membersihkan map anti-duplikat tiap 5 menit
func (b *WhatsAppBot) cleanupDedupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		now := time.Now()
		b.dedupMap.Range(func(key, value interface{}) bool {
			if t, ok := value.(time.Time); ok {
				if now.Sub(t) > 2*time.Minute {
					b.dedupMap.Delete(key)
				}
			}
			return true
		})
		b.storingMsgMap.Range(func(key, value interface{}) bool {
			if e, ok := value.(*storingTrackEntry); ok && now.Sub(e.CreatedAt) > 2*time.Hour {
				b.storingMsgMap.Delete(key)
			}
			return true
		})
		b.storingSenderMap.Range(func(key, value interface{}) bool {
			if e, ok := value.(*storingTrackEntry); ok && now.Sub(e.CreatedAt) > 2*time.Hour {
				b.storingSenderMap.Delete(key)
			}
			return true
		})
		b.pendingStoringLocMap.Range(func(key, value interface{}) bool {
			if p, ok := value.(pendingStoringLocation); ok && now.Sub(p.CreatedAt) > 30*time.Minute {
				b.pendingStoringLocMap.Delete(key)
			}
			return true
		})
	}
}


// handleCommandIdGrup: /idgrup
func (b *WhatsAppBot) handleCommandIdGrup(chatJID types.JID, senderPhone string) string {
	if chatJID.Server != types.GroupServer {
		return fmt.Sprintf("ℹ️ Perintah */idgrup* harus dijalankan di dalam WhatsApp Group.\n\nID Chat Anda saat ini: `%s`", chatJID.String())
	}

	groupName := "Grup WhatsApp"
	memberCount := 0
	if b.client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if info, err := b.client.GetGroupInfo(ctx, chatJID); err == nil && info != nil {
			if info.Name != "" {
				groupName = info.Name
			}
			memberCount = len(info.Participants)
		}
	}

	chatID := chatJID.String()
	targetSolar := GetTargetSolarGroup(b.dbCsv)
	isSolarGroup := targetSolar != "" && targetSolar == chatID
	statusSolar := "❌ Belum diset sebagai grup solar"
	if isSolarGroup {
		statusSolar = "✅ *AKTIF sebagai Grup Resmi Laporan Solar*"
	} else if targetSolar != "" {
		statusSolar = "⚠️ Grup ini *BUKAN* grup solar (Grup solar terdaftar: `" + targetSolar + "`)"
	}

	targetStoring := GetTargetStoringGroup(b.dbCsv)
	isStoringGroup := targetStoring != "" && targetStoring == chatID
	statusStoring := "❌ Belum diset sebagai grup storing"
	if isStoringGroup {
		statusStoring = "✅ *AKTIF sebagai Grup Resmi Laporan Storing*"
	} else if targetStoring != "" {
		statusStoring = "⚠️ Grup ini *BUKAN* grup storing (Grup storing terdaftar: `" + targetStoring + "`)"
	}

	var sb strings.Builder
	sb.WriteString("📋 *INFORMASI GRUP WHATSAPP*\n")
	sb.WriteString("------------------------------\n")
	sb.WriteString(fmt.Sprintf("📌 *Nama*: %s\n", groupName))
	sb.WriteString(fmt.Sprintf("🆔 *ID Grup*: `%s`\n", chatID))
	if memberCount > 0 {
		sb.WriteString(fmt.Sprintf("👥 *Anggota*: %d orang\n", memberCount))
	}
	sb.WriteString(fmt.Sprintf("⛽ *Status Laporan Solar*: %s\n", statusSolar))
	sb.WriteString(fmt.Sprintf("🚛 *Status Laporan Storing*: %s\n", statusStoring))
	sb.WriteString("🤖 *Versi Bot*: 16 Des 2026 - v1.4 (Parser Solar & Storing Aktif)\n")
	sb.WriteString("------------------------------\n")
	if !isSolarGroup && !isStoringGroup {
		sb.WriteString("💡 *Tips*: Ketik */setgroupsolar* atau */setgrupstoring* di grup ini untuk mengunci penerimaan laporan di grup ini.")
	}

	return sb.String()
}

type groupConfigSpec struct {
	idKey       string
	nameKey     string
	label       string
	titleLabel  string
	cmdSet      string
	cmdUnset    string
	getCurrent  func(*gorm.DB) string
}

var (
	solarGroupSpec = groupConfigSpec{
		idKey:      "wa_solar_group_id",
		nameKey:    "wa_solar_group_name",
		label:      "laporan solar",
		titleLabel: "Grup Resmi Laporan Solar",
		cmdSet:     "/setgrupsolar",
		cmdUnset:   "/unsetgrupsolar",
		getCurrent: GetTargetSolarGroup,
	}
	storingGroupSpec = groupConfigSpec{
		idKey:      "wa_storing_group_id",
		nameKey:    "wa_storing_group_name",
		label:      "laporan storing",
		titleLabel: "Grup Resmi Laporan Storing",
		cmdSet:     "/setgrupstoring",
		cmdUnset:   "/unsetgrupstoring",
		getCurrent: GetTargetStoringGroup,
	}
)

func (b *WhatsAppBot) setGroupConfig(chatJID types.JID, senderPhone, parameter string, spec groupConfigSpec) string {
	param := strings.TrimSpace(parameter)
	targetGroup := spec.getCurrent(b.dbCsv)
	initialSetup := targetGroup == ""

	isAdmin := IsAdmin(b.dbCsv, senderPhone)
	if !isAdmin && param != "" {
		var count int64
		_ = b.dbCsv.Table("settings").Where("getpass = ?", param).Count(&count)
		if count > 0 {
			isAdmin = true
			param = ""
		}
	}

	if !isAdmin && !initialSetup {
		return fmt.Sprintf("⛔ Perintah *%s* hanya dapat dijalankan oleh Admin.\n(Gunakan: `%s [password_admin]` jika nomor belum terdaftar)", spec.cmdSet, spec.cmdSet)
	}

	targetJID := chatJID
	if param != "" && strings.Contains(param, "@g.us") {
		if parsed, err := types.ParseJID(param); err == nil && parsed.Server == types.GroupServer {
			targetJID = parsed
		}
	}

	if targetJID.Server != types.GroupServer {
		return fmt.Sprintf("⚠️ Perintah *%s* harus dijalankan di dalam WhatsApp Group atau menyertakan ID Grup: `%s <id_grup@g.us>`.", spec.cmdSet, spec.cmdSet)
	}

	groupName := "Grup WhatsApp"
	if b.client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if info, err := b.client.GetGroupInfo(ctx, targetJID); err == nil && info != nil && info.Name != "" {
			groupName = info.Name
		}
	}

	err := b.dbCsv.Exec(`
		INSERT INTO wa_config (conf_key, conf_value)
		VALUES (?, ?)
		ON DUPLICATE KEY UPDATE conf_value = VALUES(conf_value)
	`, spec.idKey, targetJID.String()).Error
	if err != nil {
		return fmt.Sprintf("❌ Gagal menyimpan konfigurasi grup %s: %s", spec.label, err.Error())
	}

	_ = b.dbCsv.Exec(`
		INSERT INTO wa_config (conf_key, conf_value)
		VALUES (?, ?)
		ON DUPLICATE KEY UPDATE conf_value = VALUES(conf_value)
	`, spec.nameKey, groupName).Error

	return fmt.Sprintf("✅ *SUKSES!*\n------------------------------\nGrup *%s* telah ditetapkan sebagai *%s*.\n🆔 ID: `%s`\n\nMulai sekarang, bot hanya akan memproses %s yang dikirimkan di dalam grup ini.", groupName, spec.titleLabel, targetJID.String(), spec.label)
}

func (b *WhatsAppBot) unsetGroupConfig(senderPhone string, spec groupConfigSpec) string {
	if !IsAdmin(b.dbCsv, senderPhone) {
		return fmt.Sprintf("⛔ Perintah *%s* hanya dapat dijalankan oleh Admin.", spec.cmdUnset)
	}

	_ = b.dbCsv.Exec("DELETE FROM wa_config WHERE conf_key IN (?, ?)", spec.idKey, spec.nameKey)
	return fmt.Sprintf("✅ Pembatasan grup %s telah dinonaktifkan.\nSekarang bot menerima %s dari semua chat/grup (mode bebas).", spec.label, spec.label)
}

// handleCommandSetGrupSolar: /setgrupsolar [id_grup_opsional / passkey] (Khusus Admin)
func (b *WhatsAppBot) handleCommandSetGrupSolar(chatJID types.JID, senderPhone, parameter string) string {
	return b.setGroupConfig(chatJID, senderPhone, parameter, solarGroupSpec)
}

// handleCommandUnsetGrupSolar: /unsetgrupsolar (Khusus Admin)
func (b *WhatsAppBot) handleCommandUnsetGrupSolar(chatJID types.JID, senderPhone string) string {
	return b.unsetGroupConfig(senderPhone, solarGroupSpec)
}

// handleCommandSetGrupStoring: /setgrupstoring [id_grup_opsional / passkey] (Khusus Admin)
func (b *WhatsAppBot) handleCommandSetGrupStoring(chatJID types.JID, senderPhone, parameter string) string {
	return b.setGroupConfig(chatJID, senderPhone, parameter, storingGroupSpec)
}

// handleCommandUnsetGrupStoring: /unsetgrupstoring (Khusus Admin)
func (b *WhatsAppBot) handleCommandUnsetGrupStoring(chatJID types.JID, senderPhone string) string {
	return b.unsetGroupConfig(senderPhone, storingGroupSpec)
}

// handleCommandCekUnit: /cekunit <nama unit> untuk memeriksa status data unit di dt_solar_unit
func (b *WhatsAppBot) handleCommandCekUnit(parameter string) string {
	query := strings.TrimSpace(parameter)
	if query == "" {
		return "⚠️ Mohon sertakan nama/kode unit.\nContoh: */cekunit sk330 02* atau */cekunit kob 05*"
	}
	units := loadSolarUnits(b.dbCsv)
	if len(units) == 0 {
		return "❌ Gagal memuat daftar unit atau tabel `dt_solar_unit` kosong."
	}
	ok, matched := matchUnit(query, units)
	if !ok {
		return fmt.Sprintf("❌ Unit *%s* tidak ditemukan di database `dt_solar_unit`.\nPastikan unit atau alias sudah terdaftar.", query)
	}
	cmEst := models.SolarLiterToCm(matched.Sisasolar, matched.Konsumsi, matched.Level1, matched.Konsumsi2)
	aliasDisplay := matched.Alias
	if len(matched.Aliases) > 0 {
		aliasSet := make(map[string]bool)
		var list []string
		if aliasDisplay != "" && aliasDisplay != "0" {
			aliasSet[strings.ToLower(aliasDisplay)] = true
			list = append(list, aliasDisplay)
		}
		for _, a := range matched.Aliases {
			if !aliasSet[strings.ToLower(a)] {
				aliasSet[strings.ToLower(a)] = true
				list = append(list, a)
			}
		}
		if len(list) > 0 {
			aliasDisplay = strings.Join(list, ", ")
		}
	}
	rasioText := fmt.Sprintf("%.2f L/cm", matched.Konsumsi)
	if matched.Level1 > 0 && matched.Konsumsi2 > 0 && matched.Konsumsi != matched.Konsumsi2 {
		rasioText = fmt.Sprintf("%.3f / %.3f L/cm (Batas %.0f cm)", matched.Konsumsi, matched.Konsumsi2, matched.Level1)
	}
	return fmt.Sprintf(
		"🚜 *DATA UNIT: %s*\n"+
			"------------------------------\n"+
			"📌 *Unit DB*: %s\n"+
			"🏷️ *Alias*: %s\n"+
			"⏱️ *HM Terakhir*: %.1f\n"+
			"⛽ *Sisa Solar*: %.1f L (est. %.1f cm)\n"+
			"📏 *Rasio/Konsumsi*: %s\n"+
			"------------------------------\n"+
			"💡 _Data ini adalah data pembanding yang digunakan bot saat mendeteksi anomali laporan solar._",
		matched.Unit,
		matched.Unit,
		aliasDisplay,
		matched.Hm,
		matched.Sisasolar,
		cmEst,
		rasioText,
	)
}
