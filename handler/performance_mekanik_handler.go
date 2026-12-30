package handler

import (
	"fmt"
	"net/http"
	"strings"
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
	if all != "1" {
		if mekanik == "" {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": "Parameter mekanik wajib diisi",
			})
			return
		}
		// Opsi 1: jangan filter site pada modal 1 mekanik agar pekerjaan lintas site tetap tampil sesuai datarow
		site = "ALL"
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

func (h *PerformanceMekanikHandler) ExportExcel(c *gin.Context) {
	tglAwal, tglAkhir := defaultDateRange(c.Query("tglawal"), c.Query("tglakhir"))
	area := c.Query("area")
	if strings.TrimSpace(area) == "" {
		area = c.Query("site")
	}
	mode := c.Query("mode")

	xlsxBytes, filename, err := h.svc.ExportExcel(tglAwal, tglAkhir, area, mode)
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(strings.ToLower(err.Error()), "tidak ada data") {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", xlsxBytes)
}
