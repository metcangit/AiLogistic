package statuses

import "context"

// StatusResolver returns the code of an active status. Pass the record's write
// transaction in ctx to keep the status active until that transaction finishes.
type StatusResolver interface {
	GetByTypeAndName(ctx context.Context, statusType, name string) (string, error)
}

var _ StatusResolver = (*Service)(nil)
