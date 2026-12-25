package moderation

import (
	"os"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The client takes the list of the codes from the contract, so a code that is
// missing there would be shown to people as it is.
func TestReasonCodesAreInContract(t *testing.T) {
	raw, err := os.ReadFile("../../../api/platform.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Components struct {
			Schemas struct {
				ReasonCode struct {
					Enum []string `yaml:"enum"`
				} `yaml:"ReasonCode"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	want, got := contract.Components.Schemas.ReasonCode.Enum, reasonCodes()
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("codes = %v\ncontract = %v", got, want)
	}
}

func TestModeratorCannotWriteCode(t *testing.T) {
	for _, tc := range []struct {
		name    string
		in      Decision
		want    string
		isValid bool
	}{
		{"words", Decision{Outcome: VerdictReject, Reason: "Реклама"}, "Реклама", true},
		{"code", Decision{Outcome: VerdictReject, Reason: "video_title"}, "", false},
		{"code of an approval", Decision{Outcome: VerdictAllow, Reason: reasonAllowed}, "", false},
		{"approval without words", Decision{Outcome: VerdictAllow}, reasonAllowed, true},
		{"rejection without words", Decision{Outcome: VerdictReject}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.in.clean()
			if (err == nil) != tc.isValid {
				t.Fatalf("error = %v, want valid %t", err, tc.isValid)
			}
			if tc.isValid && tc.in.Reason != tc.want {
				t.Errorf("reason = %q, want %q", tc.in.Reason, tc.want)
			}
		})
	}
}
