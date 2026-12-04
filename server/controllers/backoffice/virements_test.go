package backoffice

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	ds "registro/sql/dossiers"
	pr "registro/sql/personnes"
	"registro/sql/shared"
	tu "registro/utils/testutils"
	"registro/virements"

	"github.com/labstack/echo/v5"
)

func TestVirementsImport(t *testing.T) {
	db := tu.NewTestDB(t, "../../migrations/create_1_tables.sql",
		"../../migrations/create_2_json_funcs.sql", "../../migrations/create_3_constraints.sql",
		"../../migrations/init.sql")
	defer db.Remove()

	namePerson, err := pr.Personne{Identite: pr.Identite{Prenom: "Alice", Nom: "Éxample"}}.Insert(db)
	tu.AssertNoErr(t, err)
	_, err = ds.Dossier{IdTaux: 1, IdResponsable: namePerson.Id}.Insert(db)
	tu.AssertNoErr(t, err)

	referencePerson, err := pr.Personne{Identite: pr.Identite{Prenom: "Bob", Nom: "Example"}}.Insert(db)
	tu.AssertNoErr(t, err)
	referenceDossier, err := ds.Dossier{IdTaux: 1, IdResponsable: referencePerson.Id}.Insert(db)
	tu.AssertNoErr(t, err)
	// The workbook fixture embeds the masked reference for dossier id 2.
	tu.Assert(t, OffuscateurVirements.Mask(referenceDossier.Id) == "IN0017")
	_, err = ds.Paiement{
		IdDossier: referenceDossier.Id,
		Montant:   ds.NewEuros(30),
		Mode:      ds.Virement,
		Time:      time.Date(2026, 10, 1, 15, 30, 0, 0, time.UTC),
	}.Insert(db)
	tu.AssertNoErr(t, err)

	workbook, err := os.ReadFile("../../virements/bank_statement_import.xlsx")
	tu.AssertNoErr(t, err)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "account.xlsx")
	tu.AssertNoErr(t, err)
	_, err = file.Write(workbook)
	tu.AssertNoErr(t, err)
	tu.AssertNoErr(t, writer.Close())

	request := httptest.NewRequest(http.MethodPost, "/api/v1/backoffice/virements/import", &body)
	request.Header.Set(echo.HeaderContentType, writer.FormDataContentType())
	response := httptest.NewRecorder()
	context := echo.New().NewContext(request, response)
	controller := Controller{db: db.DB}
	tu.AssertNoErr(t, controller.VirementsImport(context))
	tu.Assert(t, response.Code == http.StatusOK)

	var rows []VirementImportRow
	tu.AssertNoErr(t, json.Unmarshal(response.Body.Bytes(), &rows))
	tu.Assert(t, len(rows) == 3)
	tu.Assert(t, rows[0].MatchType == virements.VirementMatchedByIN)
	tu.Assert(t, len(rows[0].Dossiers) == 1 && rows[0].Dossiers[0].Id == referenceDossier.Id)
	tu.Assert(t, rows[0].Dossiers[0].Responsable != "" && rows[0].Dossiers[0].Participants == "")
	tu.Assert(t, rows[0].AlreadyMatched == virements.ProbablyImported)
	// unmatched label
	tu.Assert(t, rows[1].MatchType == virements.VirementNotMatched)
	tu.Assert(t, len(rows[1].Dossiers) == 0)
	tu.Assert(t, rows[1].AlreadyMatched == virements.NotImported)
	// donation row: no dossier is proposed, even though the name matches
	tu.Assert(t, rows[2].Match.Donation)
	tu.Assert(t, rows[2].MatchType == virements.VirementNotMatched)
	tu.Assert(t, len(rows[2].Dossiers) == 0)
	tu.Assert(t, rows[2].AlreadyMatched == virements.NotImported)
}

func postVirementValidated(t *testing.T, ct Controller, args VirementImportValidatedIn) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(args)
	tu.AssertNoErr(t, err)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/backoffice/virements/import/validate", bytes.NewReader(body))
	request.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	response := httptest.NewRecorder()
	tu.AssertNoErr(t, ct.VirementImportValidated(echo.New().NewContext(request, response)))
	tu.Assert(t, response.Code == http.StatusOK)
	return response
}

func newVirementValidatedTestDB(t *testing.T) (Controller, ds.Dossier) {
	t.Helper()
	db := tu.NewTestDB(t, "../../migrations/create_1_tables.sql",
		"../../migrations/create_2_json_funcs.sql", "../../migrations/create_3_constraints.sql",
		"../../migrations/init.sql")
	t.Cleanup(db.Remove)

	personne, err := pr.Personne{Identite: pr.Identite{Prenom: "Alice", Nom: "Example"}}.Insert(db)
	tu.AssertNoErr(t, err)
	dossier, err := ds.Dossier{IdTaux: 1, IdResponsable: personne.Id}.Insert(db)
	tu.AssertNoErr(t, err)
	return Controller{db: db.DB}, dossier
}

func TestVirementsImportNeverProposesDonation(t *testing.T) {
	ct, dossier := newVirementValidatedTestDB(t)

	assertNoProposal := func(match virements.Match) {
		t.Helper()
		rows, err := matchVirements(ct.db, []virements.MatchedTransaction{{
			Transaction: virements.Transaction{
				Date:     shared.NewDate(2026, 10, 1),
				Libelle:  "VIR MME ALICE EXAMPLE DON POUR ACVE",
				Montant:  3000,
				Currency: ds.Euros,
			},
			Match: match,
		}})
		tu.AssertNoErr(t, err)
		tu.Assert(t, len(rows) == 1)
		tu.Assert(t, rows[0].Match.Donation)
		tu.Assert(t, rows[0].MatchType == virements.VirementNotMatched)
		tu.Assert(t, len(rows[0].Dossiers) == 0)
	}

	// would match by responsable name without the Donation flag
	assertNoProposal(virements.Match{PersonName: "Alice Example", Donation: true})
	// would match by IN reference without the Donation flag
	assertNoProposal(virements.Match{
		Reference:  OffuscateurVirements.Mask(dossier.Id),
		PersonName: "Alice Example",
		Donation:   true,
	})
}

func TestVirementImportValidated(t *testing.T) {
	ct, dossier := newVirementValidatedTestDB(t)

	args := VirementImportValidatedIn{
		IdDossier: dossier.Id,
		Transaction: virements.Transaction{
			Date:     shared.NewDate(2026, 10, 1),
			Libelle:  "VIR MME ALICE EXAMPLE DON",
			Montant:  3000,
			Currency: ds.Euros,
		},
		Match: virements.Match{Reference: "IN0017", PersonName: "Alice Example", Donation: true},
		Label: "VIR MME ALICE EXAMPLE DON", // front-end default : Transaction.Libelle
	}
	response := postVirementValidated(t, ct, args)

	var paiement ds.Paiement
	tu.AssertNoErr(t, json.Unmarshal(response.Body.Bytes(), &paiement))
	tu.Assert(t, paiement.Id != 0)
	tu.Assert(t, paiement.IdDossier == dossier.Id)
	tu.Assert(t, paiement.Mode == ds.Virement)
	tu.Assert(t, !paiement.IsRemboursement)
	tu.Assert(t, paiement.Montant == ds.NewEuros(30))
	tu.Assert(t, paiement.Payeur == "Alice Example")
	tu.Assert(t, paiement.Label == args.Label)
	tu.Assert(t, paiement.Details == virementTransactionID(args.Transaction))
	tu.Assert(t, paiement.Time.Equal(args.Transaction.Date.Time()))

	stored, err := ds.SelectPaiement(ct.db, paiement.Id)
	tu.AssertNoErr(t, err)
	tu.Assert(t, stored.IdDossier == paiement.IdDossier)
	tu.Assert(t, stored.Montant == paiement.Montant)
	tu.Assert(t, stored.Payeur == paiement.Payeur)
	tu.Assert(t, stored.Label == paiement.Label)
	tu.Assert(t, stored.Details == paiement.Details)
	tu.Assert(t, stored.Time.Equal(paiement.Time))
}

func TestVirementImportValidatedRemboursement(t *testing.T) {
	ct, dossier := newVirementValidatedTestDB(t)

	args := VirementImportValidatedIn{
		IdDossier: dossier.Id,
		Transaction: virements.Transaction{
			Date:     shared.NewDate(2026, 10, 1),
			Libelle:  "VIR MME ALICE EXAMPLE REMBOURSEMENT",
			Montant:  -4000,
			Currency: ds.Euros,
		},
		Match: virements.Match{PersonName: "Alice Example"},
		Label: "VIR MME ALICE EXAMPLE REMBOURSEMENT",
	}
	response := postVirementValidated(t, ct, args)

	var paiement ds.Paiement
	tu.AssertNoErr(t, json.Unmarshal(response.Body.Bytes(), &paiement))
	tu.Assert(t, paiement.IsRemboursement)
	tu.Assert(t, paiement.Montant == ds.NewEuros(40))
	tu.Assert(t, paiement.Details == virementTransactionID(args.Transaction))
}

func TestVirementImportValidatedErrors(t *testing.T) {
	ct, dossier := newVirementValidatedTestDB(t)

	base := VirementImportValidatedIn{
		IdDossier: dossier.Id,
		Transaction: virements.Transaction{
			Date:     shared.NewDate(2026, 10, 1),
			Libelle:  "VIR MME ALICE EXAMPLE",
			Montant:  3000,
			Currency: ds.Euros,
		},
		Match: virements.Match{PersonName: "Alice Example"},
		Label: "VIR MME ALICE EXAMPLE",
	}
	assertErr := func(args VirementImportValidatedIn) {
		_, err := ct.importValidatedVirement(args)
		tu.AssertErr(t, err)
	}

	args := base
	args.IdDossier = 999999
	assertErr(args)

	args = base
	args.Transaction.Currency = ds.Currency(42)
	assertErr(args)

	args = base
	args.Transaction.Currency = ds.FrancsSuisse
	assertErr(args)

	args = base
	args.Transaction.Montant = 0
	assertErr(args)

	args = base
	args.Label = ""
	assertErr(args)
}

func TestVirementAlreadyMatchedState(t *testing.T) {
	transaction := virements.MatchedTransaction{
		Transaction: virements.Transaction{
			Date:     shared.NewDate(2026, 10, 1),
			Libelle:  "VIR MME ALICE EXAMPLE",
			Montant:  3000,
			Currency: ds.Euros,
		},
		Match: virements.Match{PersonName: "Alice Example"},
	}
	date := time.Date(2026, 10, 1, 15, 30, 0, 0, time.UTC)

	tests := []struct {
		name     string
		paiement *ds.Paiement
		want     virements.AlreadyImported
	}{
		{"NoMatch", nil, virements.NotImported},
		{
			"ProbableMatch",
			&ds.Paiement{Mode: ds.Virement, Montant: ds.NewEuros(30), Time: date, Details: "autre"},
			virements.ProbablyImported,
		},
		{
			"UserMatched",
			&ds.Paiement{
				Mode: ds.Virement, Montant: ds.NewEuros(30), Time: date,
				Label: "libellé modifié", Details: virementTransactionID(transaction.Transaction),
			},
			virements.UserImported,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ct, dossier := newVirementValidatedTestDB(t)
			if test.paiement != nil {
				paiement := *test.paiement
				paiement.IdDossier = dossier.Id
				_, err := paiement.Insert(ct.db)
				tu.AssertNoErr(t, err)
			}

			rows, err := matchVirements(ct.db, []virements.MatchedTransaction{transaction})
			tu.AssertNoErr(t, err)
			tu.Assert(t, len(rows) == 1)
			tu.Assert(t, rows[0].AlreadyMatched == test.want)
			tu.Assert(t, len(rows[0].Dossiers) == 1 && rows[0].Dossiers[0].Id == dossier.Id)
			tu.Assert(t, rows[0].Dossiers[0].Responsable == "Alice  EXAMPLE")
			tu.Assert(t, rows[0].Dossiers[0].Participants == "")
		})
	}
}

func TestVirementImportValidatedSetsUserMatch(t *testing.T) {
	ct, dossier := newVirementValidatedTestDB(t)

	args := VirementImportValidatedIn{
		IdDossier: dossier.Id,
		Transaction: virements.Transaction{
			Date:     shared.NewDate(2026, 10, 1),
			Libelle:  "VIR MME ALICE EXAMPLE",
			Montant:  3000,
			Currency: ds.Euros,
		},
		Match: virements.Match{PersonName: "Alice Example"},
		Label: "Libellé choisi par le backoffice",
	}
	postVirementValidated(t, ct, args)

	rows, err := matchVirements(ct.db, []virements.MatchedTransaction{
		{Transaction: args.Transaction, Match: args.Match},
	})
	tu.AssertNoErr(t, err)
	tu.Assert(t, len(rows) == 1)
	tu.Assert(t, rows[0].AlreadyMatched == virements.UserImported)
}

func TestVirementsDuplicateDetection(t *testing.T) {
	date := time.Date(2026, 10, 1, 15, 30, 0, 0, time.UTC)
	tests := []struct {
		name        string
		transaction virements.Transaction
		paiement    ds.Paiement
		want        bool
	}{
		{
			name:        "matching incoming payment",
			transaction: virements.Transaction{Date: shared.NewDate(2026, 10, 1), Montant: 3000, Currency: ds.Euros},
			paiement:    ds.Paiement{Mode: ds.Virement, Montant: ds.NewEuros(30), Time: date},
			want:        true,
		},
		{
			name:        "matching refund uses negative signed amount",
			transaction: virements.Transaction{Date: shared.NewDate(2026, 10, 1), Montant: -4000, Currency: ds.Euros},
			paiement:    ds.Paiement{Mode: ds.Virement, IsRemboursement: true, Montant: ds.NewEuros(40), Time: date},
			want:        true,
		},
		{
			name:        "different date",
			transaction: virements.Transaction{Date: shared.NewDate(2026, 10, 2), Montant: 3000, Currency: ds.Euros},
			paiement:    ds.Paiement{Mode: ds.Virement, Montant: ds.NewEuros(30), Time: date},
		},
		{
			name:        "different currency",
			transaction: virements.Transaction{Date: shared.NewDate(2026, 10, 1), Montant: 3000, Currency: ds.FrancsSuisse},
			paiement:    ds.Paiement{Mode: ds.Virement, Montant: ds.NewEuros(30), Time: date},
		},
		{
			name:        "different amount",
			transaction: virements.Transaction{Date: shared.NewDate(2026, 10, 1), Montant: 3001, Currency: ds.Euros},
			paiement:    ds.Paiement{Mode: ds.Virement, Montant: ds.NewEuros(30), Time: date},
		},
		{
			name:        "different payment mode",
			transaction: virements.Transaction{Date: shared.NewDate(2026, 10, 1), Montant: 3000, Currency: ds.Euros},
			paiement:    ds.Paiement{Mode: ds.Cheque, Montant: ds.NewEuros(30), Time: date},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := probablyMatchedVirements(ds.Paiements{1: test.paiement})
			matched := got.Has(newVirementFingerprint(test.transaction))
			if matched != test.want {
				t.Errorf("alreadyMatchedVirements() = %v, want %v", matched, test.want)
			}
		})
	}
}
