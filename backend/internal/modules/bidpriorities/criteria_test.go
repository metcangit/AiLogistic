package bidpriorities

import (
	"testing"
	"time"
)

func TestCriteriaOrdering(t *testing.T) {
	km := func(v float64) *float64 { return &v }
	reliable := carrierScore{accepted: 8, finishedOffers: 10}
	flaky := carrierScore{accepted: 1, finishedOffers: 10}
	newcomer := carrierScore{accepted: 0, finishedOffers: 1} // too few offers: counts as 50%
	if compare(CriteriaAcceptRate, reliable, flaky) >= 0 || compare(CriteriaAcceptRate, newcomer, flaky) >= 0 || compare(CriteriaAcceptRate, reliable, newcomer) >= 0 {
		t.Fatal("accept rate order: reliable, newcomer, flaky")
	}
	if compare(CriteriaNearestFirst, carrierScore{distanceKm: km(10)}, carrierScore{distanceKm: km(500)}) >= 0 ||
		compare(CriteriaNearestFirst, carrierScore{distanceKm: km(900)}, carrierScore{}) >= 0 {
		t.Fatal("nearest first, unknown location last")
	}
	now := time.Now()
	if compare(CriteriaFairRotation, carrierScore{recentOffers: 1}, carrierScore{recentOffers: 3}) >= 0 ||
		compare(CriteriaFairRotation, carrierScore{recentOffers: 2, lastOffer: now.Add(-time.Hour)}, carrierScore{recentOffers: 2, lastOffer: now}) >= 0 ||
		compare(CriteriaFairRotation, carrierScore{recentOffers: 0}, carrierScore{recentOffers: 0, lastOffer: now}) >= 0 {
		t.Fatal("fewest offers first, then whoever waited longest")
	}
	if got := describe(CriteriaAcceptRate, reliable); got != "accepted 8 of 10 recent offers" {
		t.Fatal(got)
	}
	if got := describe(CriteriaNearestFirst, carrierScore{distanceKm: km(147.6)}); got != "nearest, 148 km away" {
		t.Fatal(got)
	}
	if !Removable(CriteriaFairRotation) || Removable(CriteriaLaneMatch) || Removable(CriteriaPriorityOrder) {
		t.Fatal("only added criteria are removable")
	}
}
