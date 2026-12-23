package service

import (
	"asm/models"
	"asm/repository"
)

type CsvDashboardService interface {
	GetVisitorSummary() (*models.DashboardVisitorSummary, error)
	GetAreas() ([]string, error)
	GetCategoryDashboardData(area string) (*models.CsvDashboardDataResponse, error)
	GetMechanicSiteCards(tglAwal, tglAkhir string) ([]models.CsvMechanicSiteCard, error)
	GetMechanicSiteDetail(site, tglAwal, tglAkhir string) ([]models.CsvMechanicSiteDetailItem, error)
	GetMechanicSiteJobs(site, mekanik, tglAwal, tglAkhir string) ([]models.MekanikProgressItem, error)
}

type csvDashboardService struct {
	repo repository.CsvDashboardRepository
}

func NewCsvDashboardService(repo repository.CsvDashboardRepository) CsvDashboardService {
	return &csvDashboardService{repo: repo}
}

func (s *csvDashboardService) GetVisitorSummary() (*models.DashboardVisitorSummary, error) {
	return s.repo.GetVisitorSummary()
}

func (s *csvDashboardService) GetAreas() ([]string, error) {
	return s.repo.GetAreas()
}

func (s *csvDashboardService) GetCategoryDashboardData(area string) (*models.CsvDashboardDataResponse, error) {
	return s.repo.GetCategoryDashboardData(area)
}

func (s *csvDashboardService) GetMechanicSiteCards(tglAwal, tglAkhir string) ([]models.CsvMechanicSiteCard, error) {
	return s.repo.GetMechanicSiteCards(tglAwal, tglAkhir)
}

func (s *csvDashboardService) GetMechanicSiteDetail(site, tglAwal, tglAkhir string) ([]models.CsvMechanicSiteDetailItem, error) {
	return s.repo.GetMechanicSiteDetail(site, tglAwal, tglAkhir)
}

func (s *csvDashboardService) GetMechanicSiteJobs(site, mekanik, tglAwal, tglAkhir string) ([]models.MekanikProgressItem, error) {
	return s.repo.GetMechanicSiteJobs(site, mekanik, tglAwal, tglAkhir)
}
