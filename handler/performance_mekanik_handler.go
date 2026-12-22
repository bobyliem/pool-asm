package handler

import (
	"net/http"
	"time"

	"asm/service"

	"github.com/gin-gonic/gin"
)

type PerformanceMekanikHandler struct {
	svc service.PerformanceMekanikService
}

func NewPerformanceMekanikHandler(svc service.PerformanceMekanikService) *PerformanceMekanikHandler {
	return &PerformanceMekanikHandler{svc: svc}
}

func defaultDateRange(tglAwal, tglAkhir string) (string, string) {
	now := time.Now()
	if tglAwal == "" {
		tglAwal = now.Format("2006-01") + "-01"
	}
	if tglAkhir == "" {
		tglAkhir = now.Format("2006-01-02")
	}
	return tglAwal, tglAkhir
}

func (h *PerformanceMekanikHandler) GetSummary(c *gin.Context) {
	tglAwal, tglAkhir := defaultDateRange(c.Query("tglawal"), c.Query("tglakhir"))
	area := c.Query("area")

	data, err := h.svc.GetSummary(tglAwal, tglAkhir, area)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   data,
	})
}

func (h *PerformanceMekanikHandler) GetDetail(c *gin.Context) {
	site := c.Query("site")
	mekanik := c.Query("mekanik")
	all := c.Query("all")
	if all != "1" && (site == "" || mekanik == "") {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Parameter site dan mekanik wajib diisi",
		})
		return
	}

	tglAwal, tglAkhir := defaultDateRange(c.Query("tglawal"), c.Query("tglakhir"))
	data, err := h.svc.GetDetail(site, mekanik, tglAwal, tglAkhir)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   data,
	})
}
