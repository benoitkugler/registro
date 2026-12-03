package dossiers

import (
	"fmt"
	"html/template"
	"math"
	"strconv"
	"strings"

	"registro/sql/shared"
)

// Remise applique une remise de [percent]% sur le montant,
// le résultat étant pallié à 0 si besoin.
func (m Montant) Remise(percent int) Montant {
	p := m.Cent * (100 - percent) / 100
	if p < 0 {
		p = 0
	}
	return Montant{p, m.Currency}
}

func (m Montant) float() float64 { return float64(m.Cent) / 100 }

func (m Montant) String() string {
	var val string
	if m.Cent%100 == 0 {
		val = strconv.Itoa(m.Cent / 100)
	} else {
		val = fmt.Sprintf("%.02f", m.float())
	}
	switch m.Currency {
	case FrancsSuisse:
		return m.Currency.String() + " " + val
	default:
		return val + m.Currency.String()
	}
}

// ParseCurrency parses an ISO 4217 currency code, case-insensitively
// (for example "EUR"/"eur" and "CHF"/"chf").
func ParseCurrency(iso string) (Currency, error) {
	switch strings.ToUpper(strings.TrimSpace(iso)) {
	case "EUR":
		return Euros, nil
	case "CHF":
		return FrancsSuisse, nil
	default:
		return 0, fmt.Errorf("unsupported currency %q", iso)
	}
}

// MultiCurrency returns true if currencies other than Euros are supported.
func (ts Taux) MultiCurrency() bool { return ts.Has(FrancsSuisse) }

// SupportedCurrencies returns the currencies enabled by this rate table,
// in their natural order.
func (ts Taux) SupportedCurrencies() []Currency {
	out := make([]Currency, 0, nbCurrencies)
	for currency := Currency(0); currency < nbCurrencies; currency++ {
		if ts.Has(currency) {
			out = append(out, currency)
		}
	}
	return out
}

// Has returns 'true' is the taux is able to handle the
// given [currency]
func (ts Taux) Has(currency Currency) bool {
	return newTableTaux(ts)[currency] != 0
}

// currency -> (1 currency = val / 1000 €)
type tableTaux [nbCurrencies]int

func newTableTaux(t Taux) tableTaux { return tableTaux{t.Euros, t.FrancsSuisse} }

// It will panic if one of the rate for [newCurrency] is 0
func (taux tableTaux) convertTo(origin Montant, newCurrency Currency) Montant {
	// Notations des taux : [origin.Currency] = Uo, [newCurrency] = Un
	// [origin] exprimé en [newCurrency] vaut donc : origin * Uo / Un
	Uo, Un := taux[origin.Currency], taux[newCurrency]
	converted := int(math.Round(float64(origin.Cent*Uo) / float64(Un)))
	return Montant{converted, newCurrency}
}

// MontantTaux ajoute une table de conversion
// à un montant, permettant :
//   - de l'afficher dans toutes les unités voulues
//   - des calculs entre différentes monnaies
type MontantTaux struct {
	Montant
	taux tableTaux
}

// Convertible is a shortcut for Zero() then Add(m)
func (t Taux) Convertible(m Montant) MontantTaux {
	out := t.Zero()
	out.Add(m)
	return out
}

// Zero return 0, expressed in the units with the higher taux.
// This is required to avoid conversion rounding errors.
func (t Taux) Zero() MontantTaux {
	table := newTableTaux(t)
	higherTaux := 0
	higherCurrency := Euros
	for currency, v := range table {
		if v > higherTaux {
			higherTaux = v
			higherCurrency = Currency(currency)
		}
	}
	return MontantTaux{Montant{Currency: higherCurrency}, newTableTaux(t)}
}

// String renvoie une description des valeurs.
func (t Taux) String() string {
	if !t.Has(FrancsSuisse) {
		return ""
	}
	return fmt.Sprintf("%s = %.03f€", Montant{100, FrancsSuisse}.String(), float64(t.FrancsSuisse)/1000)
}

// Add ajoute [other], en convertissant correctement l'unité si besoin.
//
// La fonction 'panic' si le taux de [m.Montant.Currency] vaut 0.
func (m *MontantTaux) Add(other Montant) {
	m.Montant.Cent += m.taux.convertTo(other, m.Montant.Currency).Cent
}

// Sub ajoute l'opposé de [other] (cf [Add]).
func (m *MontantTaux) Sub(other Montant) {
	other.Cent = -other.Cent
	m.Add(other)
}

func (m MontantTaux) Convert(newCurrency Currency) Montant {
	return m.taux.convertTo(m.Montant, newCurrency)
}

// String affiche le montant dans les unités pour
// lesquelles le taux n'est pas 0.
func (m MontantTaux) String() string {
	var chunks []string
	for currency, taux := range m.taux {
		if taux == 0 {
			continue
		}
		chunks = append(chunks, m.Convert(Currency(currency)).String())
	}
	return strings.Join(chunks, " ou ")
}

// MultiCurrencies stock (en centimes) une somme composée de toutes les monnaies,
// typiquement utile pour des totaux.
type MultiCurrencies [nbCurrencies]int

func (mc *MultiCurrencies) AddM(v Montant) { mc[v.Currency] += v.Cent }

// Add renvoie [mc] + [other]
func (mc MultiCurrencies) Add(other MultiCurrencies) MultiCurrencies {
	return [...]int{mc[0] + other[0], mc[1] + other[1]}
}

// Sub renvoie [mc] - [other]
func (mc MultiCurrencies) Sub(other MultiCurrencies) MultiCurrencies {
	return [...]int{mc[0] - other[0], mc[1] - other[1]}
}

func (mc MultiCurrencies) Agg(taux Taux) Montant {
	out := taux.Zero()
	for cur, cent := range mc {
		out.Add(Montant{cent, Currency(cur)})
	}
	return out.Montant
}

func (mc MultiCurrencies) AggTo(taux Taux, c Currency) int {
	out := taux.Zero()
	for cur, cent := range mc {
		out.Add(Montant{cent, Currency(cur)})
	}
	return out.Convert(c).Cent
}

func (mc MultiCurrencies) String() string {
	chunks := make([]string, 0, len(mc))
	for currency, cents := range mc {
		if cents == 0 {
			continue
		}
		chunks = append(chunks, Montant{cents, Currency(currency)}.String())
	}
	return strings.Join(chunks, " et ")
}

// DescriptionHTML renvoie une description au format HTML
func (r Paiement) DescriptionHTML() template.HTML {
	var payeur string
	if r.IsRemboursement {
		payeur = fmt.Sprintf("Remboursement au %s", shared.NewDateFrom(r.Time))
	} else {
		payeur = fmt.Sprintf("Paiement de <i>%s</i> au %s", r.Payeur, shared.NewDateFrom(r.Time))
	}
	m := r.Montant
	if r.IsRemboursement {
		m.Cent *= -1
	}
	return template.HTML(payeur)
}
