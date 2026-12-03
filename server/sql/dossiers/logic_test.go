package dossiers

import (
	"fmt"
	"math/rand"
	"testing"

	tu "registro/utils/testutils"
)

func TestParseCurrency(t *testing.T) {
	tests := []struct {
		iso     string
		want    Currency
		wantErr bool
	}{
		{iso: "EUR", want: Euros},
		{iso: "eur", want: Euros},
		{iso: "Eur", want: Euros},
		{iso: "CHF", want: FrancsSuisse},
		{iso: "chf", want: FrancsSuisse},
		{iso: " chf ", want: FrancsSuisse},
		{iso: "USD", wantErr: true},
		{iso: "", wantErr: true},
	}
	for _, test := range tests {
		got, err := ParseCurrency(test.iso)
		if test.wantErr {
			if err == nil {
				t.Errorf("ParseCurrency(%q) did not return an error", test.iso)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseCurrency(%q) returned error: %v", test.iso, err)
			continue
		}
		if got != test.want {
			t.Errorf("ParseCurrency(%q) = %v, want %v", test.iso, got, test.want)
		}
	}
}

func TestTaux_String(t *testing.T) {
	tu.Assert(t, Taux{Euros: 1000}.String() == "")
	fmt.Println(Taux{Euros: 1000, FrancsSuisse: 800}.String())
	fmt.Println(Taux{Euros: 1000, FrancsSuisse: 1106}.String())
}

func TestTaux_Zero(t *testing.T) {
	tu.Assert(t, Taux{Euros: 1000, FrancsSuisse: 800}.Zero().Currency == Euros)
	tu.Assert(t, Taux{Euros: 1000, FrancsSuisse: 1106}.Zero().Currency == FrancsSuisse)
}

func TestMontantTaux_Add(t *testing.T) {
	tests := []struct {
		taux  tableTaux
		val   Montant
		other Montant
		want  Montant
	}{
		// trivial cases
		{tableTaux{1000, 1000}, Montant{100, 0}, Montant{200, 0}, Montant{300, 0}},
		{tableTaux{1000, 1000}, Montant{100, 0}, Montant{200, 1}, Montant{300, 0}},
		{tableTaux{1000, 2000}, Montant{100, 0}, Montant{200, 0}, Montant{300, 0}},
		{tableTaux{1000, 2000}, Montant{100, 1}, Montant{200, 1}, Montant{300, 1}},
		// real conversion : 1CHF = 2€
		{tableTaux{1000, 2000}, Montant{100, 0}, Montant{200, 1}, Montant{500, 0}},
		{tableTaux{1000, 2000}, Montant{100, 1}, Montant{200, 0}, Montant{200, 1}},
		{tableTaux{1000, 2000}, Montant{100, 1}, Montant{200, 1}, Montant{300, 1}},
		// real conversion : 1CHF = 2€, avec virgules
		{tableTaux{1000, 2000}, Montant{155, 0}, Montant{200, 1}, Montant{555, 0}},
		{tableTaux{1000, 2000}, Montant{123, 1}, Montant{202, 0}, Montant{224, 1}},
		{tableTaux{1000, 2000}, Montant{100, 1}, Montant{201, 0}, Montant{201, 1}},
	}
	for _, tt := range tests {
		m := &MontantTaux{
			Montant: tt.val,
			taux:    tt.taux,
		}
		m.Add(tt.other)
		tu.Assert(t, m.Montant == tt.want)
	}
}

func TestMontantTaux_Sub(t *testing.T) {
	tests := []struct {
		taux  tableTaux
		val   Montant
		other Montant
		want  Montant
	}{
		// trivial cases
		{tableTaux{1000, 1000}, Montant{100, 0}, Montant{200, 0}, Montant{-100, 0}},
		{tableTaux{1000, 1000}, Montant{100, 0}, Montant{200, 1}, Montant{-100, 0}},
		{tableTaux{1000, 2000}, Montant{100, 0}, Montant{200, 0}, Montant{-100, 0}},
		{tableTaux{1000, 2000}, Montant{100, 1}, Montant{200, 1}, Montant{-100, 1}},
		// real conversion : 1CHF = 2€
		{tableTaux{1000, 2000}, Montant{100, 0}, Montant{200, 1}, Montant{-300, 0}},
		{tableTaux{1000, 2000}, Montant{100, 1}, Montant{200, 0}, Montant{0, 1}},
		{tableTaux{1000, 2000}, Montant{100, 1}, Montant{200, 1}, Montant{-100, 1}},
		// real conversion : 1CHF = 2€, avec virgules
		{tableTaux{1000, 2000}, Montant{155, 0}, Montant{200, 1}, Montant{155 - 400, 0}},
		{tableTaux{1000, 2000}, Montant{123, 1}, Montant{202, 0}, Montant{123 - 101, 1}},
		{tableTaux{1000, 2000}, Montant{100, 1}, Montant{201, 0}, Montant{-1, 1}},
	}
	for _, tt := range tests {
		m := &MontantTaux{
			Montant: tt.val,
			taux:    tt.taux,
		}
		m.Sub(tt.other)
		tu.Assert(t, m.Montant == tt.want)
	}
}

func TestMontant_String(t *testing.T) {
	for _, test := range [...]struct {
		m        Montant
		expected string
	}{
		{Montant{0, Euros}, "0€"},
		{Montant{100, Euros}, "1€"},
		{Montant{-100, Euros}, "-1€"},
		{Montant{110, Euros}, "1.10€"},
		{Montant{110, FrancsSuisse}, "CHF 1.10"},
		{Montant{11589, FrancsSuisse}, "CHF 115.89"},
		{Montant{0, nbCurrencies}, "0<invalid currency>"},
	} {
		tu.Assert(t, test.m.String() == test.expected)
	}
}

func TestMontantTaux_String(t *testing.T) {
	tests := []struct {
		taux    tableTaux
		Montant Montant
		want    string
	}{
		{tableTaux{}, Montant{}, ""},
		{tableTaux{1000}, Montant{100, Euros}, "1€"},
		{tableTaux{0, 1000}, Montant{100, FrancsSuisse}, "CHF 1"},
		// 1CHF = 2€
		{tableTaux{1000, 2000}, Montant{100, Euros}, "1€ ou CHF 0.50"},
		{tableTaux{1000, 2000}, Montant{182, Euros}, "1.82€ ou CHF 0.91"},
		{tableTaux{1000, 2000}, Montant{100, FrancsSuisse}, "2€ ou CHF 1"},
	}
	for _, tt := range tests {
		m := &MontantTaux{
			Montant: tt.Montant,
			taux:    tt.taux,
		}
		tu.Assert(t, m.String() == tt.want)
	}
}

func TestConversionsRoundtrip(t *testing.T) {
	tu.Assert(t, Taux{Euros: 1000}.Zero().Currency == Euros)
	tu.Assert(t, Taux{Euros: 1000, FrancsSuisse: 800}.Zero().Currency == Euros)
	tu.Assert(t, Taux{Euros: 1000, FrancsSuisse: 1106}.Zero().Currency == FrancsSuisse)

	for _, tauxCHF := range []int{
		1000, 1100, 1110, 1111, 1106, 1007, 1230,
		900, 850, 999, 990, 756,
	} {
		taux := Taux{Euros: 1000, FrancsSuisse: tauxCHF}
		table := taux.Zero().taux
		for range [20000]bool{} {
			prix := Montant{rand.Intn(200000), Euros}
			prixC := taux.Zero()
			prixC.Add(prix)

			// paiement in either units
			inCHF := table.convertTo(prix, FrancsSuisse)
			inEuros := table.convertTo(prix, Euros)

			paiementCHF := taux.Zero()
			paiementCHF.Add(inCHF)

			paiementEuros := taux.Zero()
			paiementEuros.Add(inEuros)

			// check that converting back does not induce rouding errors
			tu.Assert(t, prixC.Montant == paiementCHF.Montant)
			tu.Assert(t, prixC.Montant == paiementEuros.Montant)
		}
	}
}

func TestMontant_Remise(t *testing.T) {
	tests := []struct {
		Cent    int
		percent int
		want    int
	}{
		{100, 50, 50},
		{100, 0, 100},
		{200, 0, 200},
		{200, 100, 0},
		{200, 25, 150},
		{200, 150, 0},
		{200, 33, 200 - 66},
	}
	for _, tt := range tests {
		m := Montant{Cent: tt.Cent}
		tu.Assert(t, m.Remise(tt.percent) == Montant{Cent: tt.want})
	}
}

func TestMultiCurrencies_String(t *testing.T) {
	for _, test := range [...]struct {
		m        MultiCurrencies
		expected string
	}{
		{MultiCurrencies{}, ""},
		{MultiCurrencies{0, 100}, "CHF 1"},
		{MultiCurrencies{100, 0}, "1€"},
		{MultiCurrencies{200, 300}, "2€ et CHF 3"},
	} {
		tu.Assert(t, test.m.String() == test.expected)
	}
}

func TestMultiCurrencies_Agg(t *testing.T) {
	taux1 := Taux{Euros: 1000}
	tu.Assert(t, MultiCurrencies{}.Agg(taux1) == NewEuros(0))
	tu.Assert(t, MultiCurrencies{500}.Agg(taux1) == NewEuros(5))

	taux2 := Taux{Euros: 1000, FrancsSuisse: 2000}
	tu.Assert(t, MultiCurrencies{}.Agg(taux2) == NewFrancsuisses(0))
	tu.Assert(t, MultiCurrencies{600}.Agg(taux2) == NewFrancsuisses(3))
	tu.Assert(t, MultiCurrencies{600, 1000}.Agg(taux2) == NewFrancsuisses(13))
}
