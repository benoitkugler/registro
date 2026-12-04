package main

import (
	"registro/controllers/backoffice"

	"github.com/labstack/echo/v4"
)

//go:generate ../../../go/src/github.com/benoitkugler/gomacro/cmd/gomacro routes_backoffice.go typescript/api:../registro-web/src/clients/backoffice/logic/api.ts

func setupRoutesBackoffice(e *echo.Echo, ct *backoffice.Controller) {
	// no token yet for the loggin route
	e.GET("/api/v1/backoffice/loggin", ct.Loggin)

	gr := e.Group("", ct.JWTMiddleware())

	// Shared

	gr.POST("/api/v1/backoffice/shared/camps", ct.GetCamps)
	gr.GET("/api/v1/backoffice/shared/personne", ct.SelectPersonne)

	// Onglet Camps

	gr.GET("/api/v1/backoffice/camps", ct.CampsGet)
	gr.PUT("/api/v1/backoffice/camps", ct.CampsCreate)
	gr.PUT("/api/v1/backoffice/camps-many", ct.CampsCreateMany)
	gr.POST("/api/v1/backoffice/camps", ct.CampsUpdate)
	gr.DELETE("/api/v1/backoffice/camps", ct.CampsDelete)
	gr.GET("/api/v1/backoffice/camps-taux", ct.CampsGetTaux)
	gr.POST("/api/v1/backoffice/camps-taux", ct.CampsSetTaux)

	gr.POST("/api/v1/backoffice/camps/open", ct.CampsOuvreInscriptions)

	gr.GET("/api/v1/backoffice/camps/load", ct.CampsLoad)
	gr.GET("/api/v1/backoffice/camps/documents", ct.CampsDocuments)

	gr.GET("/api/v1/backoffice/camps/sondages", ct.CampsLoadSondages)

	gr.GET("/api/v1/backoffice/camps/projet-spi", ct.CampsLoadProjetSpi)

	gr.PUT("/api/v1/backoffice/participants", ct.ParticipantsCreate)
	gr.POST("/api/v1/backoffice/participants", ct.ParticipantsUpdate)
	gr.DELETE("/api/v1/backoffice/participants", ct.ParticipantsDelete)

	gr.POST("/api/v1/backoffice/participants/move", ct.ParticipantsMove)
	gr.POST("/api/v1/backoffice/participants/place-liberee", ct.ParticipantsSetPlaceLiberee)

	gr.GET("/api/v1/backoffice/camps/photos", ct.CampsLoadAlbums)
	gr.PUT("/api/v1/backoffice/camps/photos", ct.CampsCreateAlbums)
	gr.DELETE("/api/v1/backoffice/camps/photos", ct.CampsDeleteAlbum)

	e.GET("/api/v1/backoffice/camps/download-participants", ct.CampsDownloadParticipants, ct.JWTMiddlewareForQuery()) // url-only
	e.GET("/api/v1/backoffice/camps/download-equipiers", ct.CampsDownloadEquipiers, ct.JWTMiddlewareForQuery())       // url-only

	gr.PUT("/api/v1/backoffice/camps/equipiers", ct.CampsCreateEquipier)

	// Onglet Inscriptions/Dossiers
	gr.GET("/api/v1/backoffice/pending-inscriptions", ct.InscriptionsGetPending)
	gr.POST("/api/v1/backoffice/pending-inscriptions", ct.InscriptionsUpdatePending)
	gr.DELETE("/api/v1/backoffice/pending-inscriptions", ct.InscriptionsDeletePending)
	gr.POST("/api/v1/backoffice/pending-inscriptions/relance", ct.InscriptionsRelancePending)

	gr.GET("/api/v1/backoffice/inscriptions", ct.InscriptionsGet)
	gr.GET("/api/v1/backoffice/inscriptions/search-similaires", ct.InscriptionsSearchSimilaires)
	gr.POST("/api/v1/backoffice/inscriptions/identifie", ct.InscriptionsIdentifiePersonne)
	gr.POST("/api/v1/backoffice/inscriptions/valide/hint", ct.InscriptionsHintValide)
	gr.POST("/api/v1/backoffice/inscriptions/valide", ct.InscriptionsValide)
	gr.GET("/api/v1/backoffice/inscriptions/doublons", ct.InscriptionsSearchDoublons)
	gr.POST("/api/v1/backoffice/inscriptions/doublons", ct.InscriptionsMarkDoublon)

	gr.POST("/api/v1/backoffice/dossiers/search", ct.DossiersSearch)
	gr.GET("/api/v1/backoffice/dossiers", ct.DossiersLoad)
	gr.PUT("/api/v1/backoffice/dossiers", ct.DossiersCreate)
	gr.POST("/api/v1/backoffice/dossiers", ct.DossiersUpdate)
	gr.DELETE("/api/v1/backoffice/dossiers", ct.DossiersDelete)
	gr.POST("/api/v1/backoffice/dossiers/download/attestation", ct.DossiersDownloadAttestationPresence)
	gr.POST("/api/v1/backoffice/dossiers/download/facture", ct.DossiersDownloadFacture)

	gr.PUT("/api/v1/backoffice/dossiers/remises-hints", ct.DossiersRemisesHint)
	gr.POST("/api/v1/backoffice/dossiers/remises-hints", ct.DossiersApplyRemisesHints)
	gr.POST("/api/v1/backoffice/dossiers/solde", ct.DossierSolde)

	gr.POST("/api/v1/backoffice/dossiers/merge", ct.DossiersMerge)
	gr.POST("/api/v1/backoffice/dossiers/quotient-familial", ct.DossiersValidateQuotientFamilial)

	gr.POST("/api/v1/backoffice/virements/import", ct.VirementsImport)
	gr.POST("/api/v1/backoffice/virements/import/validate", ct.VirementImportValidated)

	gr.GET("/api/v1/backoffice/structureaides", ct.StructureaidesGet)
	gr.PUT("/api/v1/backoffice/structureaides", ct.StructureaideCreate)
	gr.POST("/api/v1/backoffice/structureaides", ct.StructureaideUpdate)
	gr.DELETE("/api/v1/backoffice/structureaides", ct.StructureaideDelete)

	gr.PUT("/api/v1/backoffice/aides", ct.AidesCreate)
	gr.POST("/api/v1/backoffice/aides", ct.AidesUpdate)
	gr.DELETE("/api/v1/backoffice/aides", ct.AidesDelete)
	gr.POST("/api/v1/backoffice/aides/justificatif", ct.AidesJustificatifUpload)
	gr.DELETE("/api/v1/backoffice/aides/justificatif", ct.AidesJustificatifDelete)

	gr.GET("/api/v1/backoffice/paiements", ct.PaiementsCreate)
	gr.POST("/api/v1/backoffice/paiements", ct.PaiementsUpdate)
	gr.DELETE("/api/v1/backoffice/paiements", ct.PaiementsDelete)

	gr.POST("/api/v1/backoffice/events/message", ct.EventsSendMessage)
	gr.DELETE("/api/v1/backoffice/events", ct.EventsDelete)
	gr.POST("/api/v1/backoffice/events/message/seen", ct.EventsMarkMessagesSeen)
	gr.POST("/api/v1/backoffice/events/facture", ct.EventsSendFacture)
	gr.GET("/api/v1/backoffice/events/documents-camp", ct.EventsSendDocumentsCampPreview)
	gr.POST("/api/v1/backoffice/events/documents-camp", ct.EventsSendDocumentsCamp)
	gr.POST("/api/v1/backoffice/events/sondage", ct.EventsSendSondages)
	gr.GET("/api/v1/backoffice/events/relance-paiement", ct.EventsSendRelancePaiementPreview)
	gr.POST("/api/v1/backoffice/events/relance-paiement", ct.EventsSendDemandePaiement)

	// Onglet Annuaire

	gr.GET("/api/v1/backoffice/personnes/search", ct.PersonnesGet)
	gr.GET("/api/v1/backoffice/personnes", ct.PersonnesLoad)
	gr.PUT("/api/v1/backoffice/personnes", ct.PersonnesCreate)
	gr.POST("/api/v1/backoffice/personnes", ct.PersonnesUpdate)

	gr.GET("/api/v1/backoffice/personnes/fiche-sanitaire", ct.PersonnesLoadFichesanitaire)
	gr.POST("/api/v1/backoffice/personnes/fiche-sanitaire", ct.PersonnesUpdateFichesanitaireAccess)
}
