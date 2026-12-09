package userbranches

import "logistics/internal/shared/basemodel"

type Assignment struct {
	basemodel.Base
	UserCode   string `json:"userCode"`
	BranchCode string `json:"branchCode"`
	IsDefault  bool   `json:"isDefault"`
}

type AssignedBranch struct {
	BranchCode string  `json:"branchCode"`
	Name       *string `json:"name"`
	CityCode   *string `json:"cityCode"`
	City       *string `json:"city"`
	Timezone   *string `json:"timezone"`
	IsDefault  bool    `json:"isDefault"`
	Active     bool    `json:"-"`
}

type AssignCityInput struct {
	CityCode string `json:"cityCode"`
}

type AssignBranchInput struct {
	BranchCode string `json:"branchCode"`
	IsDefault  bool   `json:"isDefault"`
}

type SwitchDefaultInput struct {
	BranchCode string `json:"branchCode"`
}
