package bookings

import (
	"slices"
	"testing"
)

func TestAddCreationRecipients(t *testing.T) {
	for _, test := range []struct {
		name, summary  string
		initialHistory []HistoryItem
		want           []string
	}{
		{
			name: "one recipient", summary: "Request created; priority 1: bids sent to 1 vendor",
			initialHistory: []HistoryItem{
				{BookingBidCode: ptr("BID-000001"), Text: ptr("Bid sent to Northline Carriers (priority 1)")},
			},
			want: []string{"Northline Carriers"},
		},
		{
			name: "two recipients and a later rebroadcast", summary: "Request created; priority 1: bids sent to 2 vendors",
			initialHistory: []HistoryItem{
				{BookingBidCode: ptr("BID-000003"), Text: ptr("Bid sent to Metro Haul (priority 1)")},
				{Text: ptr("Request rebroadcast at priority 1; bids sent to 1 new carrier")},
				{BookingBidCode: ptr("BID-000002"), Text: ptr("Bid sent to BlueAxle Transport (priority 1)")},
				{BookingBidCode: ptr("BID-000001"), Text: ptr("Bid sent to Northline Carriers (priority 1)")},
			},
			want: []string{"Northline Carriers", "BlueAxle Transport"},
		},
		{
			name: "missing recipient records", summary: "Request created; priority 1: bids sent to 1 vendor",
			initialHistory: []HistoryItem{
				{BookingBidCode: ptr("BID-000001"), Text: ptr("Bid accepted")},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			history := append(test.initialHistory, HistoryItem{Text: ptr(test.summary)})
			addCreationRecipients(history)
			got := history[len(history)-1].VendorNames
			if !slices.Equal(got, test.want) {
				t.Errorf("creation recipients = %v, want %v", got, test.want)
			}
		})
	}
}
