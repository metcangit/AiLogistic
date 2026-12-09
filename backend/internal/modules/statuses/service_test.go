package statuses

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	apperrors "logistics/internal/shared/errors"
)

type resolutionStore struct {
	store
	code       string
	candidates []string
}

func (r *resolutionStore) resolveCode(_ context.Context, statusType, name, cachedCode string) (string, error) {
	r.candidates = append(r.candidates, cachedCode)
	if r.code != "" && statusType == TypeBookingRequest && strings.EqualFold(name, "DRAFT") &&
		(cachedCode == "" || cachedCode == r.code) {
		return r.code, nil
	}
	return "", pgx.ErrNoRows
}

func TestResolverRevalidatesCachedCode(t *testing.T) {
	const first = "STS-000001"
	const second = "STS-000002"
	repo := &resolutionStore{code: first}
	service := NewService(repo)

	for _, stage := range []struct {
		name       string
		activeCode string
		lookups    []string
	}{
		{"cache miss", first, []string{""}},
		{"cache hit", first, []string{first}},
		{"deactivated", "", []string{first, ""}},
		{"replaced", second, []string{first, ""}},
		{"replacement cached", second, []string{second}},
	} {
		t.Run(stage.name, func(t *testing.T) {
			repo.code, repo.candidates = stage.activeCode, nil
			code, err := service.GetByTypeAndName(t.Context(), TypeBookingRequest, " Draft ")
			if stage.activeCode == "" {
				if !errors.Is(err, apperrors.ErrNotFound) || code != "" {
					t.Fatalf("inactive status resolved to %q with error %v", code, err)
				}
			} else if err != nil || code != stage.activeCode {
				t.Fatalf("resolved to %q with error %v, want %q", code, err, stage.activeCode)
			}
			if !reflect.DeepEqual(repo.candidates, stage.lookups) {
				t.Errorf("lookup candidates %q, want %q", repo.candidates, stage.lookups)
			}
		})
	}
}

func TestResolverRefreshesExpiredEntry(t *testing.T) {
	repo := &resolutionStore{code: "STS-000002"}
	service := NewService(repo)
	service.cache[cacheKey{TypeBookingRequest, "draft"}] = cacheEntry{
		code:      "STS-000001",
		expiresAt: time.Now().UTC().Add(-time.Second),
	}
	code, err := service.GetByTypeAndName(t.Context(), TypeBookingRequest, "DRAFT")
	if err != nil || code != repo.code || !reflect.DeepEqual(repo.candidates, []string{""}) {
		t.Fatalf("resolved code = %q, candidates = %q, error = %v", code, repo.candidates, err)
	}
}
