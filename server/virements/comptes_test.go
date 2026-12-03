package virements

import (
	"os"
	"testing"
)

func readWorkbook(t *testing.T, name string) []byte {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestParseVirementLibelle(t *testing.T) {
	tests := []struct {
		name     string
		libelle  string
		want     Match
		wantType VirementMatchType
	}{
		{
			name:     "compact reference",
			libelle:  "VIR INST XXXX YYYYY IN217449",
			want:     Match{Reference: "IN217449"},
			wantType: VirementMatchedByIN,
		},
		{
			name:     "spaced colon reference",
			libelle:  "in : 218265",
			want:     Match{Reference: "IN218265"},
			wantType: VirementMatchedByIN,
		},
		{
			name:     "space without colon reference",
			libelle:  "IN 218469",
			want:     Match{Reference: "IN218469"},
			wantType: VirementMatchedByIN,
		},
		{
			name:     "reference and payer name with donation",
			libelle:  "VIR MME ALICE EXAMPLE DON IN 1234",
			want:     Match{Reference: "IN1234", PersonName: "ALICE EXAMPLE", Donation: true},
			wantType: VirementMatchedByIN,
		},
		{
			name:     "reference before payer name",
			libelle:  "IN: 987 VIR MME CAROL EXAMPLE",
			want:     Match{Reference: "IN987", PersonName: "CAROL EXAMPLE"},
			wantType: VirementMatchedByIN,
		},
		{
			name:     "reference after payer name",
			libelle:  "VIR MME CAROL EXAMPLE IN 987",
			want:     Match{Reference: "IN987", PersonName: "CAROL EXAMPLE"},
			wantType: VirementMatchedByIN,
		},
		{
			name:     "fallback person name",
			libelle:  "VIR INST MME ALICE EXAMPLE VIREMENT DE ALICE",
			want:     Match{PersonName: "ALICE EXAMPLE"},
			wantType: VirementMatchedByPersonName,
		},
		{
			name:     "paired titles",
			libelle:  "VIR M OU MME ALICE EXAMPLE VIREMENT DE ALICE",
			want:     Match{PersonName: "ALICE EXAMPLE"},
			wantType: VirementMatchedByPersonName,
		},
		{
			name:     "joint payer titles are removed",
			libelle:  "VIR MR jean dupont ou Mme louise Martin",
			want:     Match{PersonName: "jean dupont ou louise Martin"},
			wantType: VirementMatchedByPersonName,
		},
		{
			name:     "paired titles without name",
			libelle:  "VIR M OU MME",
			wantType: VirementNotMatched,
		},
		{
			name:     "dotted title and reference memo cue",
			libelle:  "VIR MR. BOB EXAMPLE REFERENCE NON TRANSMISE",
			want:     Match{PersonName: "BOB EXAMPLE"},
			wantType: VirementMatchedByPersonName,
		},
		{
			name:     "no person title",
			libelle:  "VIR ASSOCIATION EXEMPLE",
			wantType: VirementNotMatched,
		},
		{
			name:     "VIREMENT is not VIR marker",
			libelle:  "VIREMENT MME ALICE EXAMPLE",
			wantType: VirementNotMatched,
		},
		{
			name:     "embedded IN is not a marker",
			libelle:  "FIN: 12345",
			wantType: VirementNotMatched,
		},
		{
			name:     "donation flag without a match",
			libelle:  "PAIEMENT DON EXEMPLE",
			want:     Match{Donation: true},
			wantType: VirementNotMatched,
		},
		{
			name:     "DONT does not set donation flag",
			libelle:  "PAIEMENT DONT EXEMPLE",
			wantType: VirementNotMatched,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := parseVirementLibelle(test.libelle)
			if got != test.want {
				t.Errorf("ParseVirementLibelle() = %+v, want %+v", got, test.want)
			}
			if got.MatchType() != test.wantType {
				t.Errorf("MatchType() = %v, want %v", got.MatchType(), test.wantType)
			}
		})
	}
}
