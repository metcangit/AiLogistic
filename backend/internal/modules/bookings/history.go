package bookings

import "strings"

const (
	requestCreatedPrefix   = "Request created; priority "
	requestBroadcastPrefix = "Request created; all at once: "
	bidSentPrefix          = "Bid sent to "
)

// addCreationRecipients reads the names from the initial send records, which were
// saved alongside the creation entry. Later rebroadcasts have their own entries.
func addCreationRecipients(history []HistoryItem) {
	for i := range history {
		created := &history[i]
		if created.BookingBidCode != nil {
			continue
		}
		text := deref(created.Text)
		priority := "1" // All-at-once sends use a single group.
		if !strings.HasPrefix(text, requestBroadcastPrefix) {
			summary, ok := strings.CutPrefix(text, requestCreatedPrefix)
			if !ok {
				continue
			}
			priority, _, ok = strings.Cut(summary, ":")
			if !ok {
				return
			}
		}
		marker := " (priority " + priority
		// History is newest first. Walk forward in time from the creation entry.
		for j := i - 1; j >= 0; j-- {
			sent := history[j]
			text, isSend := strings.CutPrefix(deref(sent.Text), bidSentPrefix)
			// "Bid sent to NAME (priority 1)", or "(priority 1 · why it was picked)" with allocation criteria.
			name, rest, found := strings.Cut(text, marker)
			samePriority := found && (rest == ")" || strings.HasPrefix(rest, " · "))
			if sent.BookingBidCode == nil || !isSend || !samePriority || name == "" {
				break
			}
			created.VendorNames = append(created.VendorNames, name)
		}
		return
	}
}
