package backoffice

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	filesAPI "registro/controllers/files"
	"registro/logic"
	"registro/logic/search"
	"registro/sql/dossiers"
	"registro/sql/personnes"
	"registro/sql/shared"
	"registro/utils"
	"registro/virements"

	"github.com/labstack/echo/v5"
)

type VirementImportRow struct {
	Transaction    virements.Transaction
	Match          virements.Match
	MatchType      virements.VirementMatchType
	Dossiers       []DossierHeader // empty when no match
	AlreadyMatched virements.AlreadyImported
}

func (ct *Controller) VirementsImport(c *echo.Context) error {
	header, err := c.FormFile("file")
	if err != nil {
		return err
	}
	content, _, err := filesAPI.ReadUpload(header)
	if err != nil {
		return err
	}
	transactions, err := virements.ParseCreditMutuelBankWorkbook(content)
	if err != nil {
		return err
	}
	rows, err := matchVirements(ct.db, transactions)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, rows)
}

// VirementImportValidatedIn is one row of a virement import, once the
// backoffice has validated it and chosen the dossier to attribute it to.
type VirementImportValidatedIn struct {
	IdDossier   dossiers.IdDossier
	Transaction virements.Transaction // posted unchanged, including Libelle
	Match       virements.Match
	Label       string // mandatory; initialized by the front-end with Transaction.Libelle
}

func (ct *Controller) VirementImportValidated(c *echo.Context) error {
	var args VirementImportValidatedIn
	if err := c.Bind(&args); err != nil {
		return err
	}
	out, err := ct.importValidatedVirement(args)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

func (ct *Controller) importValidatedVirement(args VirementImportValidatedIn) (dossiers.Paiement, error) {
	dossier, err := dossiers.SelectDossier(ct.db, args.IdDossier)
	if err != nil {
		return dossiers.Paiement{}, utils.SQLError(err)
	}

	currency := args.Transaction.Currency
	// checkCurrency indexes a fixed-size array, so reject unknown currencies first
	if currency != dossiers.Euros && currency != dossiers.FrancsSuisse {
		return dossiers.Paiement{}, errors.New("devise inconnue")
	}
	if err := checkCurrency(ct.db, dossier.IdTaux, currency); err != nil {
		return dossiers.Paiement{}, err
	}

	if args.Label == "" {
		return dossiers.Paiement{}, errors.New("label vide")
	}

	montant := args.Transaction.Montant
	if montant == 0 {
		return dossiers.Paiement{}, errors.New("montant nul")
	}
	isRemboursement := montant < 0
	if isRemboursement {
		montant = -montant
	}

	out, err := dossiers.Paiement{
		IdDossier:       args.IdDossier,
		IsRemboursement: isRemboursement,
		Montant:         dossiers.Montant{Cent: montant, Currency: currency},
		Payeur:          args.Match.PersonName,
		Mode:            dossiers.Virement,
		Time:            args.Transaction.Date.Time(),
		Label:           args.Label,
		// the marker is computed from the original bank transaction, not from Label
		Details: virementTransactionID(args.Transaction),
	}.Insert(ct.db)
	if err != nil {
		return out, utils.SQLError(err)
	}
	return out, nil
}

func matchVirements(db dossiers.DB, transactions []virements.MatchedTransaction) ([]VirementImportRow, error) {
	allDossiers, err := dossiers.SelectAllDossiers(db)
	if err != nil {
		return nil, utils.SQLError(err)
	}
	responsables, err := personnes.SelectPersonnes(db, allDossiers.IdResponsables()...)
	if err != nil {
		return nil, utils.SQLError(err)
	}
	paiements, err := dossiers.SelectAllPaiements(db)
	if err != nil {
		return nil, utils.SQLError(err)
	}
	probablyMatched := probablyMatchedVirements(paiements)
	userMatched := userMatchedVirements(paiements)

	dossierIDsByName := make(map[string]utils.Set[dossiers.IdDossier])
	addName := func(name string, id dossiers.IdDossier) {
		name = search.Normalize(name)
		if name == "" {
			return
		}
		if dossierIDsByName[name] == nil {
			dossierIDsByName[name] = make(utils.Set[dossiers.IdDossier])
		}
		dossierIDsByName[name].Add(id)
	}
	for id, dossier := range allDossiers {
		responsable := responsables[dossier.IdResponsable]
		addName(responsable.Prenom+" "+responsable.Nom, id)
		addName(responsable.Nom+" "+responsable.Prenom, id)
	}

	rows := make([]VirementImportRow, len(transactions))
	matchedIDs := make([][]dossiers.IdDossier, len(transactions))
	candidateIDs := make(utils.Set[dossiers.IdDossier])
	for i, transaction := range transactions {
		state := virements.NotImported
		if probablyMatched.Has(newVirementFingerprint(transaction.Transaction)) {
			state = virements.ProbablyImported
		}
		if userMatched.Has(virementTransactionID(transaction.Transaction)) {
			state = virements.UserImported
		}
		row := VirementImportRow{
			Transaction:    transaction.Transaction,
			Match:          transaction.Match,
			MatchType:      virements.VirementNotMatched,
			AlreadyMatched: state,
		}
		// never propose a dossier for a donation
		if transaction.Donation {
			rows[i] = row
			continue
		}

		if id, ok := OffuscateurVirements.Unmask(transaction.Match.Reference); ok {
			if _, found := allDossiers[id]; found {
				matchedIDs[i] = []dossiers.IdDossier{id}
				row.MatchType = virements.VirementMatchedByIN
				candidateIDs.Add(id)
			}
		}
		if len(matchedIDs[i]) == 0 {
			candidates := dossierIDsByName[search.Normalize(transaction.Match.PersonName)]
			if len(candidates) != 0 {
				matchedIDs[i] = utils.MapKeysSorted(candidates)
				row.MatchType = virements.VirementMatchedByPersonName
				candidateIDs.AddAll(matchedIDs[i])
			}
		}
		rows[i] = row
	}

	headers := make(map[dossiers.IdDossier]DossierHeader)
	loaded, err := logic.LoadDossiers(db, candidateIDs.Keys())
	if err != nil {
		return nil, err
	}
	for id := range loaded.Dossiers {
		dossier := loaded.For(id)
		headers[id] = DossierHeader{
			Id:           id,
			Responsable:  dossier.Responsable().PrenomNOM(),
			Participants: dossier.ParticipantsLabels(),
		}
	}
	for i := range rows {
		rows[i].Dossiers = make([]DossierHeader, len(matchedIDs[i]))
		for j, id := range matchedIDs[i] {
			rows[i].Dossiers[j] = headers[id]
		}
	}

	slices.SortStableFunc(rows, func(a, b VirementImportRow) int { return int(b.MatchType) - int(a.MatchType) })

	return rows, nil
}

const virementDetailsPrefix = "virement-hash:"

// virementTransactionID identifies a bank transaction regardless of the label
// chosen by the backoffice when importing it.
func virementTransactionID(transaction virements.Transaction) string {
	raw := fmt.Sprintf("%s|%d|%d|%s",
		transaction.Date.String(), transaction.Montant, transaction.Currency, transaction.Libelle)
	sum := sha256.Sum256([]byte(raw))
	return virementDetailsPrefix + hex.EncodeToString(sum[:])
}

func userMatchedVirements(paiements dossiers.Paiements) utils.Set[string] {
	out := make(utils.Set[string], len(paiements))
	for _, paiement := range paiements {
		if paiement.Mode == dossiers.Virement && strings.HasPrefix(paiement.Details, virementDetailsPrefix) {
			out.Add(paiement.Details)
		}
	}
	return out
}

type virementFingerprint struct {
	date     shared.Date
	amount   int
	currency dossiers.Currency
}

func newVirementFingerprint(transaction virements.Transaction) virementFingerprint {
	return virementFingerprint{
		date:     transaction.Date,
		amount:   transaction.Montant,
		currency: transaction.Currency,
	}
}

func probablyMatchedVirements(paiements dossiers.Paiements) utils.Set[virementFingerprint] {
	existing := make(utils.Set[virementFingerprint], len(paiements))
	for _, paiement := range paiements {
		if paiement.Mode != dossiers.Virement {
			continue
		}
		amount := paiement.Montant.Cent
		if paiement.IsRemboursement {
			amount = -amount
		}
		existing.Add(virementFingerprint{
			date:     shared.NewDateFrom(paiement.Time),
			amount:   amount,
			currency: paiement.Montant.Currency,
		})
	}

	return existing
}
