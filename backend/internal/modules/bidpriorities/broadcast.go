package bidpriorities

import (
	"context"

	"logistics/internal/shared/basemodel"
)

type BroadcastMode string

const (
	BroadcastAllAtOnce BroadcastMode = "ALL_AT_ONCE"
	BroadcastByTier    BroadcastMode = "TIER_BY_TIER"
)

type BroadcastSettings struct {
	Mode            BroadcastMode `json:"mode"`
	TierWaitMinutes *int          `json:"tierWaitMinutes"`
}

func (settings BroadcastSettings) OfferMinutes(systemDefault int) int {
	if settings.Mode == BroadcastByTier && settings.TierWaitMinutes != nil {
		return *settings.TierWaitMinutes
	}
	return systemDefault
}

func (s *Service) BroadcastSettings(ctx context.Context) (BroadcastSettings, error) {
	return s.repo.broadcastSettings(ctx)
}

func (s *Service) UpdateBroadcastSettings(ctx context.Context, in BroadcastSettings) (BroadcastSettings, error) {
	if in.Mode != BroadcastAllAtOnce && in.Mode != BroadcastByTier {
		return BroadcastSettings{}, invalid("Choose All at once or Tier by tier.")
	}
	if in.TierWaitMinutes != nil && (*in.TierWaitMinutes < 1 || *in.TierWaitMinutes > 10080) {
		return BroadcastSettings{}, invalid("Wait time per tier must be between 1 and 10080 minutes.")
	}
	return s.repo.updateBroadcastSettings(ctx, in, basemodel.Actor(ctx))
}
