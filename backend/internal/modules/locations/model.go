package locations

import (
	"time"

	"logistics/internal/shared/basemodel"
)

// Location audit timestamps are nullable even though the shared base uses time.Time.
type locationModel struct {
	basemodel.Base
	ID        string     `json:"-"`
	CreatedAt *time.Time `json:"createdAt"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

func (m *locationModel) normalizeTimes() {
	if m.CreatedAt != nil {
		m.Base.CreatedAt = m.CreatedAt.UTC()
		m.CreatedAt = &m.Base.CreatedAt
	}
	if m.UpdatedAt != nil {
		m.Base.UpdatedAt = m.UpdatedAt.UTC()
		m.UpdatedAt = &m.Base.UpdatedAt
	}
}

type City struct {
	locationModel
	Name     *string `json:"name"`
	State    *string `json:"state"`
	Country  *string `json:"country"`
	IsActive *bool   `json:"is_active"`
}

type Branch struct {
	locationModel
	Name         *string `json:"name"`
	CityCode     *string `json:"city_code"`
	AddressCode  *string `json:"addressCode"`
	Timezone     string  `json:"timezone"`
	ContactName  *string `json:"contact_name"`
	ContactPhone *string `json:"contact_phone"`
	ContactEmail *string `json:"contact_email"`
	IsActive     *bool   `json:"is_active"`
}
