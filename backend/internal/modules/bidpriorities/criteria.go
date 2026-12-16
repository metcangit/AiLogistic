package bidpriorities

import (
	"context"
	"fmt"
	"sort"
	"time"

	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
)

// More criteria an admin can add (see migration 000021). Lane match and priority order are always there.
const (
	CriteriaCapacityOnDate = "CAPACITY_ON_DATE"
	CriteriaNearestFirst   = "NEAREST_FIRST"
	CriteriaFairRotation   = "FAIR_ROTATION"
	CriteriaAcceptRate     = "ACCEPT_RATE"
)

type criteriaInfo struct{ name, description string }

// criteriaCatalog names and explains each criteria type; added rows take these texts.
var criteriaCatalog = map[string]criteriaInfo{
	CriteriaCapacityOnDate: {"Vehicle capacity",
		"Only carriers that have a free vehicle of the type on the pickup day (Vehicle capacity, less bookings already approved) get the offer."},
	CriteriaNearestFirst: {"Nearest carrier first",
		"Within a priority, the carrier based nearest the pickup branch is asked first, then the next nearest."},
	CriteriaFairRotation: {"Take turns",
		"Within a priority, the carrier with the fewest offers on this lane in the last 30 days is asked first, so work is shared."},
	CriteriaAcceptRate: {"Reliable carriers first",
		"Within a priority, the carrier that accepted the most of its offers in the last 90 days is asked first."},
}

// orderingTypes ask one carrier at a time within a priority, best first.
var orderingTypes = map[string]bool{CriteriaNearestFirst: true, CriteriaFairRotation: true, CriteriaAcceptRate: true}

// Removable says whether an admin may remove the criteria (lane match and priority order cannot be removed).
func Removable(criteriaType string) bool {
	_, ok := criteriaCatalog[criteriaType]
	return ok
}

// AddCriteria adds one of the catalog's criteria, switched on, after the existing ones.
func (s *Service) AddCriteria(ctx context.Context, criteriaType string) (Criteria, error) {
	info, ok := criteriaCatalog[criteriaType]
	if !ok {
		return Criteria{}, invalid("criteriaType must be CAPACITY_ON_DATE, NEAREST_FIRST, FAIR_ROTATION or ACCEPT_RATE")
	}
	out, err := s.repo.insertCriteria(ctx, criteriaType, info.name, info.description, basemodel.Actor(ctx))
	if err != nil {
		return Criteria{}, conflict(err, "This criteria is already in the list.")
	}
	return withRemovable(out), nil
}

// RemoveCriteria deletes an added criteria; the two built-in ones cannot be removed.
func (s *Service) RemoveCriteria(ctx context.Context, code string) error {
	if !codes.Validate(codes.BAC, code) {
		return invalid("code must be an allocation criteria code")
	}
	c, err := s.repo.getCriteria(ctx, code)
	if err != nil {
		return notFound(err)
	}
	if !Removable(deref(c.CriteriaType)) {
		return invalid("Lane match and priority order cannot be removed.")
	}
	return notFound(s.repo.deleteCriteria(ctx, code))
}

func withRemovable(c Criteria) Criteria {
	if deref(c.CriteriaType) == CriteriaCapacityOnDate {
		name := criteriaCatalog[CriteriaCapacityOnDate].name
		c.Name = &name
	}
	c.Removable = Removable(deref(c.CriteriaType))
	return c
}

// refine applies the added criteria to a priority group: carriers without a free vehicle are skipped
// (the caller then tries the next carriers), and the ordering criteria keep only the best carrier.
// It returns ok false when the whole group was skipped.
func (s *Service) refine(ctx context.Context, q Query, g Group, active []string) (Group, []Skip, bool, error) {
	var skipped []Skip
	g.Reasons = map[string]string{}
	if contains(active, CriteriaCapacityOnDate) && !q.PickupAt.IsZero() {
		free, err := s.repo.freeVehicles(ctx, g.CarrierCodes, q.VehicleTypeCode, q.OriginBranchCode, q.PickupAt)
		if err != nil {
			return Group{}, nil, false, err
		}
		keep := make([]string, 0, len(g.CarrierCodes))
		for _, c := range g.CarrierCodes {
			if f := free.count[c]; f > 0 {
				keep = append(keep, c)
				g.Reasons[c] = fmt.Sprintf("%d free %s on %s", f, free.typeName, free.day)
			} else {
				skipped = append(skipped, Skip{CarrierCode: c, Reason: fmt.Sprintf("no free %s on %s", free.typeName, free.day)})
			}
		}
		if len(keep) == 0 {
			return Group{}, skipped, false, nil
		}
		g.CarrierCodes = keep
	}

	var order []string
	for _, t := range active {
		if orderingTypes[t] {
			order = append(order, t)
		}
	}
	if q.BroadcastMode == BroadcastAllAtOnce || len(order) == 0 || len(g.CarrierCodes) == 0 {
		return g, skipped, true, nil
	}
	scores, err := s.repo.carrierScores(ctx, g.CarrierCodes, q)
	if err != nil {
		return Group{}, nil, false, err
	}
	list := append([]string(nil), g.CarrierCodes...)
	sort.SliceStable(list, func(i, j int) bool {
		a, b := scores[list[i]], scores[list[j]]
		for _, t := range order {
			if c := compare(t, a, b); c != 0 {
				return c < 0
			}
		}
		return list[i] < list[j]
	})
	best := list[0]
	why := []string{}
	if r := g.Reasons[best]; r != "" {
		why = append(why, r)
	}
	for _, t := range order {
		why = append(why, describe(t, scores[best]))
	}
	g.Reasons[best] = join(why)
	g.CarrierCodes = []string{best}
	g.OneAtATime = true
	return g, skipped, true, nil
}

// compare orders two carriers by one criteria: negative when a should be asked first.
func compare(t string, a, b carrierScore) int {
	switch t {
	case CriteriaNearestFirst:
		return cmpOptional(a.distanceKm, b.distanceKm)
	case CriteriaFairRotation:
		if a.recentOffers != b.recentOffers {
			return a.recentOffers - b.recentOffers
		}
		// Same count: whoever waited longest since their last offer on the lane.
		switch {
		case a.lastOffer.Equal(b.lastOffer):
			return 0
		case a.lastOffer.IsZero():
			return -1
		case b.lastOffer.IsZero():
			return 1
		case a.lastOffer.Before(b.lastOffer):
			return -1
		}
		return 1
	case CriteriaAcceptRate:
		ra, rb := a.rate(), b.rate()
		switch {
		case ra > rb:
			return -1
		case ra < rb:
			return 1
		}
	}
	return 0
}

func cmpOptional(a, b *float64) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1 // unknown location goes last
	case b == nil:
		return -1
	case *a < *b:
		return -1
	case *a > *b:
		return 1
	}
	return 0
}

func describe(t string, s carrierScore) string {
	switch t {
	case CriteriaNearestFirst:
		if s.distanceKm == nil {
			return "location not set"
		}
		return fmt.Sprintf("nearest, %.0f km away", *s.distanceKm)
	case CriteriaFairRotation:
		return fmt.Sprintf("%d offer%s on this lane in 30 days", s.recentOffers, plural(s.recentOffers))
	case CriteriaAcceptRate:
		if s.finishedOffers < minOffersForRate {
			return "new carrier, no accept record yet"
		}
		return fmt.Sprintf("accepted %d of %d recent offers", s.accepted, s.finishedOffers)
	}
	return ""
}

// carrierScore is what the ordering criteria compare.
type carrierScore struct {
	distanceKm               *float64
	recentOffers             int
	lastOffer                time.Time
	accepted, finishedOffers int
}

// minOffersForRate: with fewer answered offers a carrier counts as average (50%), so new carriers get a fair start.
const minOffersForRate = 3

func (s carrierScore) rate() float64 {
	if s.finishedOffers < minOffersForRate {
		return 0.5
	}
	return float64(s.accepted) / float64(s.finishedOffers)
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func join(parts []string) string {
	out := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		if out != "" {
			out += ", "
		}
		out += p
	}
	return out
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
