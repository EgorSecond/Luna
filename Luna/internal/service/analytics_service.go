package service

import (
	"context"
	"fmt"

	"github.com/egortujmukov/luna/internal/models"
	"github.com/egortujmukov/luna/internal/repository"
)

// AnalyticsService exposes the three reporting operations.
type AnalyticsService interface {
	GetTeamStats(ctx context.Context) ([]models.TeamStats, error)
	GetTopTaskCreators(ctx context.Context) ([]models.TopCreator, error)
	GetOrphanedAssignees(ctx context.Context) ([]models.OrphanedTask, error)
}

type analyticsService struct {
	repo repository.AnalyticsRepository
}

func NewAnalyticsService(repo repository.AnalyticsRepository) AnalyticsService {
	return &analyticsService{repo: repo}
}

func (s *analyticsService) GetTeamStats(ctx context.Context) ([]models.TeamStats, error) {
	stats, err := s.repo.GetTeamStats(ctx)
	if err != nil {
		return nil, fmt.Errorf("analytics get team stats: %w", err)
	}
	return stats, nil
}

func (s *analyticsService) GetTopTaskCreators(ctx context.Context) ([]models.TopCreator, error) {
	creators, err := s.repo.GetTopTaskCreators(ctx)
	if err != nil {
		return nil, fmt.Errorf("analytics get top creators: %w", err)
	}
	return creators, nil
}

func (s *analyticsService) GetOrphanedAssignees(ctx context.Context) ([]models.OrphanedTask, error) {
	orphans, err := s.repo.GetOrphanedAssignees(ctx)
	if err != nil {
		return nil, fmt.Errorf("analytics get orphaned assignees: %w", err)
	}
	return orphans, nil
}
