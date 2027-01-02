package handler

import (
	"errors"
	"net/http"
	"strconv"

	"asm/service"

	"github.com/gin-gonic/gin"
)

// WarehouseStockHandler menangani endpoint API Warehouse Stock Card & Summary Stock (dbCsv).
type WarehouseStockHandler struct {
	svc service.WarehouseStockService
}

// NewWarehouseStockHandler membuat handler WarehouseStockHandler.
func NewWarehouseStockHandler(svc service.WarehouseStockService) *WarehouseStockHandler {
	return &WarehouseStockHandler{svc: svc}
}

func (h *WarehouseStockHandler) GetSites(c *gin.Context) {
	sites, err := h.svc.GetStockSites()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal mengambil daftar site warehouse: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   sites,
	})
}

func (h *WarehouseStockHandler) SearchSkus(c *gin.Context) {
	site := c.Query("site")
	q := c.Query("q")
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))

	items, err := h.svc.SearchSkus(site, q, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal mencari daftar SKU: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   items,
	})
}

func (h *WarehouseStockHandler) GetStockCard(c *gin.Context) {
	site := c.Query("site")
	sku := c.Query("sku")
	tglAwal := c.Query("tgl_awal")
	tglAkhir := c.Query("tgl_akhir")

	resp, err := h.svc.GetStockCard(site, sku, tglAwal, tglAkhir)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, service.ErrInvalidWarehouseParam) {
			status = http.StatusBadRequest
		}
		c.JSON(status, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, resp)
}

func (h *WarehouseStockHandler) GetSummaryStock(c *gin.Context) {
	area := c.Query("area")
	tglAwal := c.Query("tgl_awal")
	tglAkhir := c.Query("tgl_akhir")

	resp, err := h.svc.GetSummaryStock(area, tglAwal, tglAkhir)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, service.ErrInvalidWarehouseParam) {
			status = http.StatusBadRequest
		}
		c.JSON(status, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, resp)
}
