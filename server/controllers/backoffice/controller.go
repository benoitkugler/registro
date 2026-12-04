// Package backoffice implémente la logique
// du client central, qui permet notament de :
//   - créer et gérer des séjours
//   - suivre les inscriptions
//   - gérer les équipiers
//   - gérer les dons
package backoffice

import (
	"database/sql"
	"time"

	"registro/config"
	"registro/crypto"
	"registro/logic"
	"registro/utils"

	cps "registro/sql/camps"
	ds "registro/sql/dossiers"
	fs "registro/sql/files"
	pr "registro/sql/personnes"

	"github.com/golang-jwt/jwt/v5"
	echojwt "github.com/labstack/echo-jwt/v5"
	"github.com/labstack/echo/v5"
)

type Controller struct {
	db *sql.DB

	key       crypto.Encrypter
	files     fs.FileSystem
	smtp      config.SMTP
	asso      config.Asso
	immich    config.Immich
	helloasso config.Helloasso

	password            string // backoffice client key
	passwordFondsoutien string // backoffice client key, with Fonds de soutien role

	builtins fs.Builtins
}

func NewController(db *sql.DB, key crypto.Encrypter, password, passwordFondsoutien string, files fs.FileSystem, smtp config.SMTP, asso config.Asso, immich config.Immich, helloasso config.Helloasso) (*Controller, error) {
	builtins, err := fs.LoadBuiltins(db)
	if err != nil {
		return nil, err
	}
	return &Controller{
		db,
		key,
		files,
		smtp,
		asso,
		immich,
		helloasso,
		password,
		passwordFondsoutien,
		builtins,
	}, nil
}

// customClaims are custom claims extending default ones.
type customClaims struct {
	IsAdmin       bool
	IsFondSoutien bool
	jwt.RegisteredClaims
}

func (ct *Controller) JWTMiddleware() echo.MiddlewareFunc {
	config := echojwt.Config{
		SigningKey:    ct.key[:],
		NewClaimsFunc: func(c *echo.Context) jwt.Claims { return new(customClaims) },
	}
	return echojwt.WithConfig(config)
}

// expects the token to be in the `token` query parameters
func (ct *Controller) JWTMiddlewareForQuery() echo.MiddlewareFunc {
	config := echojwt.Config{
		SigningKey:    ct.key[:],
		NewClaimsFunc: func(c *echo.Context) jwt.Claims { return new(customClaims) },
		TokenLookup:   "query:token",
	}
	return echojwt.WithConfig(config)
}

const deltaToken = 3 * 24 * time.Hour

// NewToken generate a connection token.
//
// It may also be used to setup a dev. token.
func (ct *Controller) NewToken(isAdmin, isFondSoutien bool) (string, error) {
	// Set custom claims
	claims := &customClaims{
		IsAdmin:       isAdmin,
		IsFondSoutien: isFondSoutien,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(deltaToken)),
		},
	}

	// Create token with claims
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	// Generate encoded token and send it as response.
	return token.SignedString(ct.key[:])
}

func (ct *Controller) verifyToken(token string) LogginOut {
	meta, ok := crypto.VerifyJWT[customClaims](ct.key, token)
	if !ok {
		return LogginOut{IsValid: false} // not a valid token
	}
	// the token is valid here
	return LogginOut{IsValid: true, IsFondSoutien: meta.IsFondSoutien, Token: token}
}

// JWTUser expects a JWT authentified request, and must
// only be used in routes protected by [Controller.JWTMiddleware] or [Controller.JWTMiddlewareForQuery]
func JWTUser(c *echo.Context) (isAdmin, isFondSoutien bool) {
	meta := c.Get("user").(*jwt.Token).Claims.(*customClaims) // the token is valid here
	return meta.IsAdmin, meta.IsFondSoutien
}

type LogginOut struct {
	IsValid       bool
	IsFondSoutien bool
	Token         string
}

// Loggin is called to enter the web app,
// and returns a token if the password is valid.
// If a valid token is used instead of the password, it is
// accepted and return as is.
func (ct *Controller) Loggin(c *echo.Context) error {
	password := c.QueryParam("password")
	out, err := ct.loggin(password)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

func (ct *Controller) loggin(password string) (LogginOut, error) {
	// first try to interpret password as a cached token
	out := ct.verifyToken(password)
	if out.IsValid {
		return out, nil
	}

	var isFondSoutien bool
	switch password {
	case ct.password:
		isFondSoutien = false
	case ct.passwordFondsoutien:
		isFondSoutien = true
	default:
		return LogginOut{}, nil
	}
	token, err := ct.NewToken(false, isFondSoutien)
	if err != nil {
		return LogginOut{}, err
	}
	return LogginOut{IsValid: true, IsFondSoutien: isFondSoutien, Token: token}, nil
}

// Redirection to Directeur with quick loggin
type BackofficeToDirecteurKey struct {
	IdCamp cps.IdCamp
	Time   time.Time
}

func directeurURL(key crypto.Encrypter, host string, id cps.IdCamp) string {
	token, _ := key.EncryptJSON(BackofficeToDirecteurKey{id, time.Now()})
	return utils.BuildUrl(host, "/directeurs", utils.QP("backoffice-token", token), utils.QPInt("idCamp", id))
}

// ---------------------------------- Shared API ----------------------------------

func (ct *Controller) GetCamps(c *echo.Context) error {
	out, err := logic.LoadCamps(ct.db)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

func (ct *Controller) SelectPersonne(c *echo.Context) error {
	search := c.QueryParam("search")
	out, err := logic.SelectPersonne(ct.db, search, true)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

// errors are wrapped
func dossierAndResp(db ds.DB, id ds.IdDossier) (ds.Dossier, pr.Personne, error) {
	dossier, err := ds.SelectDossier(db, id)
	if err != nil {
		return ds.Dossier{}, pr.Personne{}, utils.SQLError(err)
	}
	responsable, err := pr.SelectPersonne(db, dossier.IdResponsable)
	if err != nil {
		return ds.Dossier{}, pr.Personne{}, utils.SQLError(err)
	}
	return dossier, responsable, nil
}
