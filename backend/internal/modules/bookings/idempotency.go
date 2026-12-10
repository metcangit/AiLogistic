package bookings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"logistics/internal/middleware"
)

var errUndoBookingAction = errors.New("roll back rejected booking action")

func (s *Service) runIdempotent(ctx context.Context, user middleware.AuthUser, key, hash string,
	validateReplay func(context.Context) error, action func(context.Context) storedResponse,
) (storedResponse, bool, error) {
	var result storedResponse
	var replayed bool
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		claimed, err := s.repo.claimIdempotencyKey(ctx, user.Code, user.Username, key, hash)
		if err != nil {
			return err
		}
		if !claimed {
			result, err = s.repo.idempotent(ctx, user.Code, key)
			if err != nil {
				return err
			}
			if result.Hash != hash {
				return refused(http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different request.")
			}
			if err := validateReplay(ctx); err != nil {
				return err
			}
			replayed = true
			return nil
		}

		// Roll back rejected writes before saving their response. Internal failures also release
		// the claimed key so a later retry can run the action again.
		err = s.repo.inTx(ctx, func(ctx context.Context) error {
			result = action(ctx)
			switch {
			case !json.Valid(result.Body):
				return errors.New("booking write did not return a JSON response")
			case result.Status >= 500:
				return fmt.Errorf("booking write returned HTTP %d", result.Status)
			case result.Status >= 400:
				return errUndoBookingAction
			case result.Status < 200 || result.Status >= 300:
				return fmt.Errorf("unexpected HTTP %d for booking write", result.Status)
			default:
				return nil
			}
		})
		if err != nil && err != errUndoBookingAction {
			return err
		}
		result.Body, err = s.repo.completeIdempotencyKey(ctx, user.Code, key, result)
		return err
	})
	return result, replayed, err
}
