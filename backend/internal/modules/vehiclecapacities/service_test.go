package vehiclecapacities

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"logistics/internal/rbac"
	apperrors "logistics/internal/shared/errors"
)

type fakeStore struct {
	rows     map[string]Capacity
	carrier  string // the carrier of the signed-in user
	inactive string // a code that is not active
	taken    bool
	filter   Filter
}

func (f *fakeStore) inTransaction(ctx context.Context, run func(context.Context) error) error {
	return run(ctx)
}
func (f *fakeStore) lock(context.Context, string, string) error          { return nil }
func (f *fakeStore) userCarrier(context.Context, string) (string, error) { return f.carrier, nil }
func (f *fakeStore) isActive(_ context.Context, _, code string) (bool, error) {
	return code != f.inactive, nil
}
func (f *fakeStore) overlaps(context.Context, Capacity, string) (bool, error) { return f.taken, nil }
func (f *fakeStore) list(_ context.Context, filter Filter) ([]Capacity, error) {
	f.filter = filter
	return nil, nil
}
func (f *fakeStore) get(_ context.Context, code string) (Capacity, error) {
	c, ok := f.rows[code]
	if !ok {
		return Capacity{}, pgx.ErrNoRows
	}
	return c, nil
}
func (f *fakeStore) insert(_ context.Context, c Capacity) (string, error) {
	c.Code = "VCP-000099"
	f.rows[c.Code] = c
	return c.Code, nil
}
func (f *fakeStore) update(_ context.Context, code string, c Capacity) error {
	c.Code, c.IsActive = code, f.rows[code].IsActive
	f.rows[code] = c
	return nil
}
func (f *fakeStore) deactivate(_ context.Context, code, _ string) error {
	c, off := f.rows[code], false
	c.IsActive = &off
	f.rows[code] = c
	return nil
}

// newTestService runs on 10 December 2026 in India.
func newTestService(f *fakeStore) *Service {
	india := time.FixedZone("IST", 5*3600+1800)
	return &Service{repo: f, location: india, now: func() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, india) }}
}

func entry(code, carrier, from, to string) Capacity {
	vehicleType, count, active := "VTY-000001", 5, true
	c := Capacity{CarrierCode: &carrier, VehicleTypeCode: &vehicleType, FromDate: &from, ToDate: &to, Count: &count, IsActive: &active}
	c.Code = code
	return c
}

func input() Input {
	return Input{CarrierCode: "CAR-000001", VehicleTypeCode: "VTY-000001", FromDate: "2026-12-11", ToDate: "2026-12-15", Count: 5}
}

var (
	staff  = Caller{UserCode: "USR-000001", Role: rbac.RoleDispatcher}
	vendor = Caller{UserCode: "USR-000002", Role: rbac.RoleVendor}
)

func TestCreate(t *testing.T) {
	tests := []struct {
		name   string
		caller Caller
		store  fakeStore
		change func(*Input)
		want   error
	}{
		{name: "tomorrow onwards", caller: staff},
		{name: "one day", caller: staff, change: func(in *Input) { in.ToDate = in.FromDate }},
		{name: "today is refused", caller: staff, change: func(in *Input) { in.FromDate = "2026-12-10" }, want: apperrors.ErrValidation},
		{name: "past is refused", caller: staff, change: func(in *Input) { in.FromDate = "2026-12-01" }, want: apperrors.ErrValidation},
		{name: "to before from", caller: staff, change: func(in *Input) { in.ToDate = "2026-12-10" }, want: apperrors.ErrValidation},
		{name: "bad date", caller: staff, change: func(in *Input) { in.FromDate = "11-12-2026" }, want: apperrors.ErrValidation},
		{name: "no vehicles", caller: staff, change: func(in *Input) { in.Count = 0 }, want: apperrors.ErrValidation},
		{name: "too many vehicles", caller: staff, change: func(in *Input) { in.Count = MaxCount + 1 }, want: apperrors.ErrValidation},
		{name: "bad vehicle type code", caller: staff, change: func(in *Input) { in.VehicleTypeCode = "VEH-000001" }, want: apperrors.ErrValidation},
		{name: "staff must name a carrier", caller: staff, change: func(in *Input) { in.CarrierCode = "" }, want: apperrors.ErrValidation},
		{name: "inactive vehicle type", caller: staff, store: fakeStore{inactive: "VTY-000001"}, want: apperrors.ErrValidation},
		{name: "overlapping dates", caller: staff, store: fakeStore{taken: true}, want: apperrors.ErrConflict},
		{name: "vendor gets own carrier", caller: vendor, store: fakeStore{carrier: "CAR-000001"}, change: func(in *Input) { in.CarrierCode = "" }},
		{name: "vendor cannot use another carrier", caller: vendor, store: fakeStore{carrier: "CAR-000002"}, want: apperrors.ErrForbidden},
		{name: "unlinked vendor", caller: vendor, want: apperrors.ErrForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.store.rows = map[string]Capacity{}
			in := input()
			if tt.change != nil {
				tt.change(&in)
			}
			got, err := newTestService(&tt.store).Create(context.Background(), tt.caller, in)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Create() error = %v, want %v", err, tt.want)
			}
			if tt.want == nil && (value(got.CarrierCode) != "CAR-000001" || !isTrue(got.IsActive)) {
				t.Fatalf("Create() = %+v", got)
			}
		})
	}
}

func TestUpdateAndDelete(t *testing.T) {
	tests := []struct {
		name       string
		from, to   string
		caller     Caller
		carrier    string
		wantUpdate error
		wantDelete error
	}{
		{name: "future entry", from: "2026-12-11", to: "2026-12-12", caller: staff},
		{name: "running entry can only be removed", from: "2026-12-10", to: "2026-12-12", caller: staff, wantUpdate: apperrors.ErrConflict},
		{name: "finished entry is kept", from: "2026-12-01", to: "2026-12-09", caller: staff, wantUpdate: apperrors.ErrConflict, wantDelete: apperrors.ErrConflict},
		{name: "another carrier's entry is hidden", from: "2026-12-11", to: "2026-12-12", caller: vendor, carrier: "CAR-000002",
			wantUpdate: apperrors.ErrNotFound, wantDelete: apperrors.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeStore{carrier: tt.carrier, rows: map[string]Capacity{"VCP-000001": entry("VCP-000001", "CAR-000001", tt.from, tt.to)}}
			s := newTestService(f)
			in := input()
			in.Count = 7
			if _, err := s.Update(context.Background(), tt.caller, "VCP-000001", in); !errors.Is(err, tt.wantUpdate) {
				t.Fatalf("Update() error = %v, want %v", err, tt.wantUpdate)
			}
			got, err := s.Delete(context.Background(), tt.caller, "VCP-000001")
			if !errors.Is(err, tt.wantDelete) {
				t.Fatalf("Delete() error = %v, want %v", err, tt.wantDelete)
			}
			if tt.wantDelete == nil && isTrue(got.IsActive) {
				t.Fatal("Delete() left the entry active")
			}
		})
	}
}

func TestListScope(t *testing.T) {
	tests := []struct {
		name        string
		caller      Caller
		filter      Filter
		wantCarrier string
		wantFrom    string
		want        error
	}{
		{name: "staff see everyone from today", caller: staff, wantFrom: "2026-12-10"},
		{name: "past included on request", caller: staff, filter: Filter{IncludePast: true}},
		{name: "vendor is limited to own carrier", caller: vendor, wantCarrier: "CAR-000001", wantFrom: "2026-12-10"},
		{name: "vendor cannot ask for another", caller: vendor, filter: Filter{CarrierCode: "CAR-000002"}, want: apperrors.ErrForbidden},
		{name: "customer sees no carrier's capacity", caller: Caller{UserCode: "USR-000003", Role: rbac.RoleCustomer}, want: apperrors.ErrForbidden},
		{name: "bad date filter", caller: staff, filter: Filter{From: "soon"}, want: apperrors.ErrValidation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeStore{carrier: "CAR-000001"}
			_, err := newTestService(f).List(context.Background(), tt.caller, tt.filter)
			if !errors.Is(err, tt.want) {
				t.Fatalf("List() error = %v, want %v", err, tt.want)
			}
			if tt.want == nil && (f.filter.CarrierCode != tt.wantCarrier || f.filter.From != tt.wantFrom) {
				t.Fatalf("filter = %+v", f.filter)
			}
		})
	}
}
