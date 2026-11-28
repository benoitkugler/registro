// Package justificatifs renders the PDF documents shared by the
// espaceperso and backoffice clients.
package justificatifs

import (
	"fmt"
	"slices"

	"registro/config"
	"registro/crypto"
	"registro/generators/pdfcreator"
	"registro/logic"
	ds "registro/sql/dossiers"
)

// RenderAttestationPresence generates the "attestation de présence" for a dossier.
func RenderAttestationPresence(asso config.Asso, dossier logic.Dossier, destinataire pdfcreator.Destinataire) ([]byte, error) {
	filtered, allStarted := dossier.ParticipantsExtReal() // restrict to inscrits with started camp
	if !allStarted {
		return nil, fmt.Errorf("internal error: some camps have not started")
	}
	return pdfcreator.CreateAttestationPresence(asso, destinataire, filtered)
}

// RenderFacture generates the "facture" for a dossier.
func RenderFacture(key crypto.Encrypter, asso config.Asso, dossier logic.DossierFinance, destinataire pdfcreator.Destinataire) ([]byte, error) {
	filtered, allStarted := dossier.ParticipantsExtReal() // restrict to inscrits with started camp
	if !allStarted {
		return nil, fmt.Errorf("internal error: some camps have not started")
	}

	// sort by time
	finances := dossier.Publish(key, asso.AcomptePercent)
	var paiements []ds.Paiement
	for _, p := range finances.Paiements {
		paiements = append(paiements, p)
	}
	slices.SortFunc(paiements, func(a, b ds.Paiement) int { return a.Time.Compare(b.Time) })

	return pdfcreator.CreateFacture(asso, destinataire, filtered, finances.Bilan, paiements)
}
