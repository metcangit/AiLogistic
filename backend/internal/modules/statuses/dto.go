package statuses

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
	Name        field[string] `json:"name"`
	Description field[string] `json:"description"`
	Type        field[string] `json:"type"`
	IsActive    field[bool]   `json:"isActive"`
}

func (in Input) apply(status *Status) {
	in.Name.apply(&status.Name)
	in.Description.apply(&status.Description)
	in.Type.apply(&status.Type)
	in.IsActive.apply(&status.IsActive)
}
