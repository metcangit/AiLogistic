package locations

import "encoding/json"

// field distinguishes an omitted value from an explicit JSON null.
type field[T any] struct {
	set   bool
	value *T
}

func (f *field[T]) UnmarshalJSON(data []byte) error {
	f.set = true
	return json.Unmarshal(data, &f.value)
}

func (f field[T]) applyTo(dst **T) {
	if f.set {
		*dst = f.value
	}
}

type CityInput struct {
	Name     field[string] `json:"name"`
	State    field[string] `json:"state"`
	Country  field[string] `json:"country"`
	IsActive field[bool]   `json:"is_active"`
}

func (input CityInput) apply(city *City) {
	input.Name.applyTo(&city.Name)
	input.State.applyTo(&city.State)
	input.Country.applyTo(&city.Country)
	input.IsActive.applyTo(&city.IsActive)
}

type BranchInput struct {
	Name         field[string] `json:"name"`
	CityCode     field[string] `json:"city_code"`
	AddressCode  field[string] `json:"addressCode"`
	Timezone     field[string] `json:"timezone"`
	ContactName  field[string] `json:"contact_name"`
	ContactPhone field[string] `json:"contact_phone"`
	ContactEmail field[string] `json:"contact_email"`
	IsActive     field[bool]   `json:"is_active"`
}

func (input BranchInput) apply(branch *Branch) {
	input.Name.applyTo(&branch.Name)
	input.CityCode.applyTo(&branch.CityCode)
	input.AddressCode.applyTo(&branch.AddressCode)
	input.ContactName.applyTo(&branch.ContactName)
	input.ContactPhone.applyTo(&branch.ContactPhone)
	input.ContactEmail.applyTo(&branch.ContactEmail)
	input.IsActive.applyTo(&branch.IsActive)
	if input.Timezone.value != nil {
		branch.Timezone = *input.Timezone.value
	}
}
