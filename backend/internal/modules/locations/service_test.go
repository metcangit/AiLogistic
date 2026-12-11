package locations

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"logistics/internal/shared/basemodel"
	apperrors "logistics/internal/shared/errors"
)

type fakeRepository struct {
	locationStore
	findCity   func(string, bool) (City, error)
	saveCity   func(City) (City, error)
	saveBranch func(Branch) (Branch, error)
}

func (r fakeRepository) inTx(ctx context.Context, run func(context.Context, locationQueries) error) error {
	return run(ctx, r)
}

func (r fakeRepository) getCity(_ context.Context, code string, lock bool) (City, error) {
	return r.findCity(code, lock)
}

func (r fakeRepository) createCity(_ context.Context, city City) (City, error) {
	return r.saveCity(city)
}

func (r fakeRepository) createBranch(_ context.Context, branch Branch) (Branch, error) {
	return r.saveBranch(branch)
}

func TestCreateBranch(t *testing.T) {
	active, inactive := true, false
	for _, tc := range []struct {
		name     string
		body     string
		active   *bool
		cityErr  error
		want     error
		timezone string
	}{
		{name: "default timezone", body: `{"cityCode":"CTY-000001"}`, active: &active, timezone: "Asia/Kolkata"},
		{name: "explicit IANA name", body: `{"cityCode":"CTY-000001","timezone":"America/New_York"}`, active: &active, timezone: "America/New_York"},
		{name: "unknown timezone", body: `{"cityCode":"CTY-000001","timezone":"Mars/Olympus"}`, want: apperrors.ErrValidation},
		{name: "local timezone", body: `{"cityCode":"CTY-000001","timezone":"Local"}`, want: apperrors.ErrValidation},
		{name: "empty timezone", body: `{"cityCode":"CTY-000001","timezone":""}`, want: apperrors.ErrValidation},
		{name: "null timezone", body: `{"cityCode":"CTY-000001","timezone":null}`, want: apperrors.ErrValidation},
		{name: "wrong code prefix", body: `{"cityCode":"BRN-000001"}`, want: apperrors.ErrValidation},
		{name: "unknown city", body: `{"cityCode":"CTY-000001"}`, cityErr: pgx.ErrNoRows, want: apperrors.ErrValidation},
		{name: "inactive city", body: `{"cityCode":"CTY-000001"}`, active: &inactive, want: apperrors.ErrValidation},
		{name: "city with null active flag", body: `{"cityCode":"CTY-000001"}`, want: apperrors.ErrValidation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var input BranchInput
			if err := json.Unmarshal([]byte(tc.body), &input); err != nil {
				t.Fatal(err)
			}
			saved := false
			repo := fakeRepository{
				findCity: func(code string, lock bool) (City, error) {
					if code != "CTY-000001" || !lock {
						t.Fatalf("expected a locked lookup for the city, got %q, lock=%v", code, lock)
					}
					return City{IsActive: tc.active}, tc.cityErr
				},
				saveBranch: func(branch Branch) (Branch, error) {
					saved = true
					if branch.Timezone != tc.timezone || branch.CreatedBy == nil || *branch.CreatedBy != "operator" ||
						branch.UpdatedBy == nil || *branch.UpdatedBy != "operator" {
						t.Error("unexpected timezone or audit fields")
					}
					return branch, nil
				},
			}
			ctx := basemodel.WithActor(context.Background(), "operator")
			if _, err := NewService(repo).CreateBranch(ctx, input); !errors.Is(err, tc.want) {
				t.Fatalf("CreateBranch error = %v, want %v", err, tc.want)
			}
			if saved != (tc.want == nil) {
				t.Fatalf("branch saved = %v, want %v", saved, tc.want == nil)
			}
		})
	}
}

func TestCreateCityDuplicate(t *testing.T) {
	var input CityInput
	if err := json.Unmarshal([]byte(`{"name":"Mumbai","state":"Maharashtra"}`), &input); err != nil {
		t.Fatal(err)
	}
	repo := fakeRepository{saveCity: func(city City) (City, error) {
		if city.Country == nil || *city.Country != "India" || city.IsActive == nil || !*city.IsActive {
			t.Fatal("city defaults were not applied")
		}
		return City{}, &pgconn.PgError{Code: "23505", ConstraintName: "cities_name_state_key"}
	}}
	if _, err := NewService(repo).CreateCity(context.Background(), input); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("CreateCity error = %v, want conflict", err)
	}
}

func TestValidateCoordinates(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	for _, c := range []struct {
		lat, lng *float64
		ok       bool
	}{
		{nil, nil, true}, {f(28.5319), f(77.2713), true}, {f(-90), f(180), true},
		{f(28.5), nil, false}, {nil, f(77.2), false}, {f(91), f(0), false}, {f(0), f(-181), false},
	} {
		err := validateCoordinates(Branch{Latitude: c.lat, Longitude: c.lng})
		if (err == nil) != c.ok {
			t.Errorf("lat %v lng %v: got %v", c.lat, c.lng, err)
		}
	}
}
