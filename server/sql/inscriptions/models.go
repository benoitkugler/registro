package inscriptions

import (
	"database/sql"
	"time"

	"registro/sql/camps"
	"registro/sql/dossiers"
	pr "registro/sql/personnes"
	"registro/sql/shared"
)

//go:generate ../../../../../go/src/github.com/benoitkugler/gomacro/cmd/gomacro models.go go/sqlcrud:gen_scans.go sql:gen_create.sql go/randdata:gen_randdata_test.go

type (
	IdInscription            int64
	IdInscriptionParticipant int64
)

// Inscription enregistre l'inscription faite via le formulaire publique.
//
// L'inscription publique est transformée en [Dossier] dès réception,
// cette table sert donc essentiellement à garder une trace en cas de problème.
//
// gomacro:SQL ADD UNIQUE(Id, IdTaux)
// gomacro:QUERY SwitchInscriptionDossier UPDATE Inscription SET ConfirmedAsDossier = $to$ WHERE ConfirmedAsDossier = $from$;
type Inscription struct {
	Id IdInscription

	IdTaux dossiers.IdTaux // for consistency

	Responsable ResponsableLegal

	Message            string
	CopiesMails        pr.Mails
	PartageAdressesOK  bool
	DemandeFondSoutien bool

	DateHeure time.Time

	// ConfirmedAsDossier is set when the
	// mail has been confirmed and the [Dossier] has been created.
	ConfirmedAsDossier dossiers.OptIdDossier `gomacro-sql-on-delete:"SET NULL" gomacro-sql-foreign:"Dossier"`
}

// InscriptionParticipant
// gomacro:SQL ADD FOREIGN KEY (IdCamp, IdTaux) REFERENCES Camp (Id,IdTaux) ON DELETE CASCADE
// gomacro:SQL ADD FOREIGN KEY (IdInscription, IdTaux) REFERENCES Inscription (Id,IdTaux) ON DELETE CASCADE
type InscriptionParticipant struct {
	Id IdInscriptionParticipant

	IdInscription IdInscription `gomacro-sql-on-delete:"CASCADE"`

	IdCamp camps.IdCamp `gomacro-sql-on-delete:"CASCADE"`

	IdTaux dossiers.IdTaux // for consistency

	Nom                   string
	Prenom                string
	DateNaissance         shared.Date
	Sexe                  pr.Sexe
	Nationnalite          pr.Nationnalite
	Mail                  string
	AllergiesAlimentaires bool

	// IsDoublon may be checked to mark this inscription
	// and ignore it in later processing.
	IsDoublon bool
}

func (part InscriptionParticipant) Identite() pr.Identite {
	return pr.Identite{
		Nom:           part.Nom,
		Prenom:        part.Prenom,
		Sexe:          part.Sexe,
		DateNaissance: part.DateNaissance,
		Nationnalite:  part.Nationnalite,
		Mail:          part.Mail,
	}
}

// Create insert [insc], then update [participants] id's and insert them
func Create(tx *sql.Tx, insc Inscription, participants []InscriptionParticipant) (Inscription, error) {
	insc, err := insc.Insert(tx)
	if err != nil {
		return insc, err
	}
	for _, p := range participants {
		p.IdInscription = insc.Id
		_, err = p.Insert(tx)
		if err != nil {
			return insc, err
		}
	}
	return insc, nil
}

func (inscs Inscriptions) RestrictByConfirmed(confirmed bool) {
	for k, insc := range inscs {
		if insc.ConfirmedAsDossier.Valid != confirmed {
			delete(inscs, k)
		}
	}
}
