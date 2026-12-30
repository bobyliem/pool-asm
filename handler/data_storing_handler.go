package handler

import (
	"asm/service"
	"net/http"

	"github.com/gin-gonic/gin"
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
