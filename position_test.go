package n9m_test

import (
	"strings"
	"testing"
	"time"

	"github.com/assettrackhq/n9m"
)

func positionFrom(t *testing.T, p string) (*n9m.Position, error) {
	t.Helper()
	m, err := n9m.Parse([]byte(`{"MODULE":"DEVEMM","OPERATION":"UPDATEIOSTATUS","PARAMETER":{"P":` + p + `}}`))
	if err != nil {
		t.Fatal(err)
	}
	s, err := m.IOStatus(time.UTC)
	if err != nil {
		return nil, err
	}
	return s.Position, nil
}

func TestPositionValid(t *testing.T) {
	for _, tt := range []struct {
		name  string
		p     string
		valid bool
	}{
		{"V zero", `{"T":"20260912093000","V":0}`, true},
		{"V one", `{"T":"20260912093000","V":1}`, false},
		{"V absent", `{"T":"20260912093000"}`, false},
		{"V null", `{"T":"20260912093000","V":null}`, false},
		{"V negative", `{"T":"20260912093000","V":-1}`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pos, err := positionFrom(t, tt.p)
			if err != nil {
				t.Fatal(err)
			}
			if pos.Valid != tt.valid {
				t.Errorf("Valid %v, want %v", pos.Valid, tt.valid)
			}
		})
	}
}

func TestPositionRejectsNegativeValues(t *testing.T) {
	for _, field := range []string{"S", "C", "H"} {
		t.Run(field, func(t *testing.T) {
			p := `{"T":"20260912093000","` + field + `":-1}`
			pos, err := positionFrom(t, p)
			if err == nil {
				t.Errorf("accepted %+v", pos)
				return
			}
			if !strings.HasPrefix(err.Error(), "n9m: ") {
				t.Errorf("error %q is not prefixed n9m: ", err)
			}
		})
	}
}
