package handler

import (
	"net/http"
	"strconv"
	"strings"

	"asm/models"
	"asm/service"

	"github.com/gin-gonic/gin"
)

type BanStoringHandler struct {
	service service.BanStoringService
}

func NewBanStoringHandler(service service.BanStoringService) *BanStoringHandler {
	return &BanStoringHandler{service: service}
}

func resolveActorName(c *gin.Context) string {
	if nama := strings.TrimSpace(c.GetString("nama")); nama != "" {
		return nama
	}
	if username := strings.TrimSpace(c.GetString("username")); username != "" {
		return username
	}
	return "Admin"
}

func (h *BanStoringHandler) GetAll(c *gin.Context) {
	site := c.Query("site")
	search := c.Query("search")

	items, err := h.service.GetAll(site, search)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   items,
	})
}

func (h *BanStoringHandler) GetOptions(c *gin.Context) {
	opts, err := h.service.GetOptions()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   opts,
	})
}

func (h *BanStoringHandler) GetLogs(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "ID tidak valid"})
		return
	}

	logs, err := h.service.GetLogs(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   logs,
	})
}

func (h *BanStoringHandler) GetSummary(c *gin.Context) {
	tglAwal := c.Query("tglAwal")
	if tglAwal == "" {
		tglAwal = c.Query("tglawal")
	}
	tglAkhir := c.Query("tglAkhir")
	if tglAkhir == "" {
		tglAkhir = c.Query("tglakhir")
	}
	site := c.Query("site")
	if site == "" {
		site = c.Query("area")
	}

	items, err := h.service.GetSummary(tglAwal, tglAkhir, site)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   items,
	})
}

func (h *BanStoringHandler) GetSummaryDetail(c *gin.Context) {
	tglAwal := c.Query("tglAwal")
	if tglAwal == "" {
		tglAwal = c.Query("tglawal")
	}
	tglAkhir := c.Query("tglAkhir")
	if tglAkhir == "" {
		tglAkhir = c.Query("tglakhir")
	}
	site := c.Query("site")
	ukuran := c.Query("ukuran")

	items, err := h.service.GetSummaryDetail(tglAwal, tglAkhir, site, ukuran)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   items,
	})
}

func (h *BanStoringHandler) Create(c *gin.Context) {
	var req models.BanStoringCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Input tidak valid: " + err.Error(),
		})
		return
	}

	created, err := h.service.Create(&req, resolveActorName(c))
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(strings.ToLower(err.Error()), "sudah terdaftar") {
			status = http.StatusConflict
		}
		c.JSON(status, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"status":  "success",
		"message": "Data Ban Storing berhasil ditambahkan (CREATE_MASUK)",
		"data":    created,
	})
}

func (h *BanStoringHandler) Mutasi(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "ID tidak valid"})
		return
	}

	var req models.BanStoringUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Input tidak valid: " + err.Error(),
		})
		return
	}

	updated, err := h.service.Mutasi(id, &req, resolveActorName(c))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Mutasi Ban Storing berhasil disimpan",
		"data":    updated,
	})
}
