package service

import (
	"asm/models"
	"asm/repository"
)

type CsvDashboardService interface {
	GetVisitorSummary() (*models.DashboardVisitorSummary, error)
	GetAreas() ([]string, error)
	GetCategoryDashboardData(area string) (*models.CsvDashboardDataResponse, error)
	GetMechanicSiteCards() ([]models.CsvMechanicSiteCard, error)
	GetMechanicSiteDetail(site string) ([]models.CsvMechanicSiteDetailItem, error)
	GetMechanicSiteJobs(site, mekanik string) ([]models.MekanikProgressItem, error)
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

func (s *csvDashboardService) GetMechanicSiteCards() ([]models.CsvMechanicSiteCard, error) {
	return s.repo.GetMechanicSiteCards()
}

func (s *csvDashboardService) GetMechanicSiteDetail(site string) ([]models.CsvMechanicSiteDetailItem, error) {
	return s.repo.GetMechanicSiteDetail(site)
}

func (s *csvDashboardService) GetMechanicSiteJobs(site, mekanik string) ([]models.MekanikProgressItem, error) {
	return s.repo.GetMechanicSiteJobs(site, mekanik)
}
