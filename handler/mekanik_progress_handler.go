package handler

import (
	"net/http"

	"asm/service"

	"github.com/gin-gonic/gin"
)

type MekanikProgressHandler struct {
	svc service.MekanikProgressService
}

func NewMekanikProgressHandler(svc service.MekanikProgressService) *MekanikProgressHandler {
	return &MekanikProgressHandler{svc: svc}
}

func (h *MekanikProgressHandler) GetFilterOptions(c *gin.Context) {
	options, err := h.svc.GetFilterOptions()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   options,
	})
}

func (h *MekanikProgressHandler) GetData(c *gin.Context) {
	area := c.DefaultQuery("area", "ALL")
	purpose := c.DefaultQuery("purpose", "ALL")
	tglAwal, tglAkhir := defaultDateRange(c.Query("tglawal"), c.Query("tglakhir"))

	data, err := h.svc.GetData(area, purpose, tglAwal, tglAkhir)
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
