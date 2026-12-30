package handler

import (
	"asm/models"
	"asm/service"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type DataStoringHandler struct {
	service service.DataStoringService
}

func NewDataStoringHandler(svc service.DataStoringService) *DataStoringHandler {
	return &DataStoringHandler{service: svc}
}

// GetData menangani GET /api/v1/storing/data?tglawal=...&tglakhir=...
func (h *DataStoringHandler) GetData(c *gin.Context) {
	tglAwal := c.Query("tglawal")
	if tglAwal == "" {
		tglAwal = c.Query("tglAwal")
	}
	tglAkhir := c.Query("tglakhir")
	if tglAkhir == "" {
		tglAkhir = c.Query("tglAkhir")
	}

	items, awal, akhir, err := h.service.GetData(tglAwal, tglAkhir)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal mengambil data storing: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"tglawal":  awal,
		"tglakhir": akhir,
		"data":     items,
	})
}

// UpdateMekanik menangani PUT /api/v1/storing/data/:id/mekanik
func (h *DataStoringHandler) UpdateMekanik(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "ID data storing tidak valid",
		})
		return
	}

	var req models.UpdateDataStoringMekanikRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Payload tidak valid: " + err.Error(),
		})
		return
	}

	username := strings.TrimSpace(c.GetString("username"))
	if username == "" {
		username = resolveActorName(c)
	}

	if err := h.service.UpdateMekanik(id, req.Mekanik, req.Mulai, req.Selesai, username); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"status":  "error",
				"message": "Data storing tidak ditemukan",
			})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"message":   "Data mekanik berhasil disimpan",
		"updatedby": username,
	})
}
