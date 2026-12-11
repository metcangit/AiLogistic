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
	IsActive field[bool]   `json:"isActive"`
}

func (input CityInput) apply(city *City) {
	input.Name.applyTo(&city.Name)
	input.State.applyTo(&city.State)
	input.Country.applyTo(&city.Country)
	input.IsActive.applyTo(&city.IsActive)
}

type BranchInput struct {
	Name         field[string]  `json:"name"`
	CityCode     field[string]  `json:"cityCode"`
	AddressCode  field[string]  `json:"addressCode"`
	Timezone     field[string]  `json:"timezone"`
	ContactName  field[string]  `json:"contactName"`
	ContactPhone field[string]  `json:"contactPhone"`
	ContactEmail field[string]  `json:"contactEmail"`
	Latitude     field[float64] `json:"latitude"`
	Longitude    field[float64] `json:"longitude"`
	IsActive     field[bool]    `json:"isActive"`
}

func (input BranchInput) apply(branch *Branch) {
	input.Name.applyTo(&branch.Name)
	input.CityCode.applyTo(&branch.CityCode)
	input.AddressCode.applyTo(&branch.AddressCode)
	input.ContactName.applyTo(&branch.ContactName)
	input.ContactPhone.applyTo(&branch.ContactPhone)
	input.ContactEmail.applyTo(&branch.ContactEmail)
	input.Latitude.applyTo(&branch.Latitude)
	input.Longitude.applyTo(&branch.Longitude)
	input.IsActive.applyTo(&branch.IsActive)
	if input.Timezone.value != nil {
		branch.Timezone = *input.Timezone.value
	}
}
