package basemodel

import (
	"context"
	"time"
)

const SystemUsername = "system"

type Base struct {
	Code      string    `json:"code"`
	CreatedBy *string   `json:"createdBy"`
	UpdatedBy *string   `json:"updatedBy"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Model is what every table struct embeds: the internal id (never serialised) plus the base columns
// (code, created_by, updated_by, created_at, updated_at).
type Model struct {
	ID string `json:"-"`
	Base
}

func NewAudit(username string) Base {
	var audit Base
	audit.Touch(username)
	audit.CreatedAt = audit.UpdatedAt
	if username != "" {
		audit.CreatedBy = &username
	}
	return audit
}

func (b *Base) Touch(username string) {
	b.UpdatedAt = time.Now().UTC()
	b.UpdatedBy = nil
	if username != "" {
		b.UpdatedBy = &username
	}
}

type actorKey struct{}

func WithActor(ctx context.Context, username string) context.Context {
	return context.WithValue(ctx, actorKey{}, username)
}

func Actor(ctx context.Context) string {
	username, _ := ctx.Value(actorKey{}).(string)
	return username
}
