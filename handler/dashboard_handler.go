package handler

import (
	"net/http"

	"asm/service"

	"github.com/gin-gonic/gin"
)

type CsvDashboardHandler struct {
	service service.CsvDashboardService
}

func NewCsvDashboardHandler(service service.CsvDashboardService) *CsvDashboardHandler {
	return &CsvDashboardHandler{service: service}
}

func (h *CsvDashboardHandler) GetVisitorSummary(c *gin.Context) {
	summary, err := h.service.GetVisitorSummary()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   summary,
	})
}

func (h *CsvDashboardHandler) GetAreas(c *gin.Context) {
	areas, err := h.service.GetAreas()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   areas,
	})
}

func (h *CsvDashboardHandler) GetCategoryDashboardData(c *gin.Context) {
	area := c.DefaultQuery("area", "ALL")

	data, err := h.service.GetCategoryDashboardData(area)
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

func (h *CsvDashboardHandler) GetMechanicSiteCards(c *gin.Context) {
	tglAwal := c.Query("tglawal")
	tglAkhir := c.Query("tglakhir")
	data, err := h.service.GetMechanicSiteCards(tglAwal, tglAkhir)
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

func (h *CsvDashboardHandler) GetMechanicSiteDetail(c *gin.Context) {
	site := c.Query("site")
	if site == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Parameter site wajib diisi",
		})
		return
	}

	tglAwal := c.Query("tglawal")
	tglAkhir := c.Query("tglakhir")
	data, err := h.service.GetMechanicSiteDetail(site, tglAwal, tglAkhir)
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

func (h *CsvDashboardHandler) GetMechanicSiteJobs(c *gin.Context) {
	site := c.Query("site")
	mekanik := c.Query("mekanik")
	if site == "" || mekanik == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Parameter site dan mekanik wajib diisi",
		})
		return
	}

	tglAwal := c.Query("tglawal")
	tglAkhir := c.Query("tglakhir")
	data, err := h.service.GetMechanicSiteJobs(site, mekanik, tglAwal, tglAkhir)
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
