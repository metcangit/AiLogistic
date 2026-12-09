package addresses

import "encoding/json"

type field[T any] struct {
	present bool
	value   *T
}

func (f *field[T]) UnmarshalJSON(data []byte) error {
	f.present = true
	return json.Unmarshal(data, &f.value)
}

func (f field[T]) apply(dst **T) {
	if f.present {
		*dst = f.value
	}
}

type Input struct {
	Line1     field[string]  `json:"line1"`
	Line2     field[string]  `json:"line2"`
	Landmark  field[string]  `json:"landmark"`
	CityCode  field[string]  `json:"cityCode"`
	Pincode   field[string]  `json:"pincode"`
	Latitude  field[float64] `json:"latitude"`
	Longitude field[float64] `json:"longitude"`
	IsActive  field[bool]    `json:"isActive"`
}

func (in Input) apply(a *Address) {
	in.Line1.apply(&a.Line1)
	in.Line2.apply(&a.Line2)
	in.Landmark.apply(&a.Landmark)
	in.CityCode.apply(&a.CityCode)
	in.Pincode.apply(&a.Pincode)
	in.Latitude.apply(&a.Latitude)
	in.Longitude.apply(&a.Longitude)
	in.IsActive.apply(&a.IsActive)
}
