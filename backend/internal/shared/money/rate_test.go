package money

import (
	"encoding/json"
	"testing"
)

func TestRateJSON(t *testing.T) {
	var got struct {
		Rate *Rate `json:"rate"`
	}
	if err := json.Unmarshal([]byte(`{"rate":"40500.5"}`), &got); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(got)
	if err != nil || string(out) != `{"rate":"40500.50"}` {
		t.Fatalf("round trip = %s, %v", out, err)
	}
	for _, bad := range []string{`{"rate":40500}`, `{"rate":"-1"}`, `{"rate":"1.234"}`, `{"rate":"1e3"}`, `{"rate":""}`} {
		if err := json.Unmarshal([]byte(bad), &got); err == nil {
			t.Errorf("%s: expected an error", bad)
		}
	}
}

func TestRateSQL(t *testing.T) {
	var r Rate
	if err := r.Scan("37800.00"); err != nil {
		t.Fatal(err)
	}
	if v, err := r.Value(); err != nil || v != "37800.00" {
		t.Fatalf("Value = %v, %v", v, err)
	}
	if !MustRate("0.01").Positive() || MustRate("0").Positive() {
		t.Error("Positive is wrong")
	}
}
