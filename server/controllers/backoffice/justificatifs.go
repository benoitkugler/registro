package backoffice

import (
	fsAPI "registro/controllers/files"
	"registro/generators/pdfcreator"
	"registro/logic"
	"registro/logic/justificatifs"
	ds "registro/sql/dossiers"

	"github.com/labstack/echo/v5"
)

// JustificatifDownloadIn is the recipient used to generate a justificatif PDF.
// Empty fields are used as-is, without falling back to the responsable.
type JustificatifDownloadIn struct {
	IdDossier ds.IdDossier
	pdfcreator.Destinataire
}

// DossiersDownloadAttestationPresence generates an attestation de présence
// with the provided recipient, without storing it.
func (ct *Controller) DossiersDownloadAttestationPresence(c *echo.Context) error {
	var args JustificatifDownloadIn
	if err := c.Bind(&args); err != nil {
		return err
	}

	dossier, err := logic.LoadDossier(ct.db, args.IdDossier)
	if err != nil {
		return err
	}
	content, err := justificatifs.RenderAttestationPresence(ct.asso, dossier, args.Destinataire)
	if err != nil {
		return err
	}
	mimeType := fsAPI.SetBlobHeader(c, content, "Attestation de présence.pdf")
	return c.Blob(200, mimeType, content)
}

// DossiersDownloadFacture generates a facture with the provided recipient,
// without storing it.
func (ct *Controller) DossiersDownloadFacture(c *echo.Context) error {
	var args JustificatifDownloadIn
	if err := c.Bind(&args); err != nil {
		return err
	}

	dossier, err := logic.LoadDossiersFinance(ct.db, args.IdDossier)
	if err != nil {
		return err
	}
	content, err := justificatifs.RenderFacture(ct.key, ct.asso, dossier, args.Destinataire)
	if err != nil {
		return err
	}
	mimeType := fsAPI.SetBlobHeader(c, content, "Facture.pdf")
	return c.Blob(200, mimeType, content)
}
