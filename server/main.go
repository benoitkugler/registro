package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"registro/config"
	"registro/controllers/backoffice"
	"registro/controllers/compta"
	"registro/controllers/directeurs"
	"registro/controllers/dons"
	equipiers "registro/controllers/equipier"
	"registro/controllers/espaceperso"
	fsAPI "registro/controllers/files"
	"registro/controllers/inscriptions"
	"registro/controllers/services"
	"registro/crypto"
	"registro/generators/pdfcreator"
	"registro/logic"
	"registro/onlinepay"
	"registro/onlinepay/ancv"
	"registro/recufiscal"
	cp "registro/sql/camps"
	"registro/sql/files"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

func main() {
	devPtr := flag.Bool("dev", false, "utilise un mode de développement (mail, localhost)")
	checkComptaDrivePtr := flag.Bool("checkComptaDrive", false, "error on empty Google Drive compta settings")
	flag.Parse()
	isDev, checkComptaDrive := *devPtr, *checkComptaDrivePtr

	asso, keys, dbCreds, smtp, directories, immich, comptaCfg := loadEnvs(isDev, checkComptaDrive)

	fmt.Println("Loading env. -> OK.")
	fmt.Println("\tASSO:", asso.ID)
	fmt.Println("\tFILES_DIR:", directories.Files)
	fmt.Println("\tASSETS_DIR:", directories.Assets)
	fmt.Println("\tCACHE_DIR:", directories.Cache)
	fmt.Println("\tMEDIA_DIR:", directories.Media)

	err := pdfcreator.Init(directories.Cache, directories.Assets)
	check(err)
	fmt.Println("Setting up pdfcreator -> OK.")

	if path := config.NewModeleRecuFiscal(); path != "" {
		err = recufiscal.Init(path)
		check(err)
		fmt.Println("Using model for recu fiscal:", path)
	}

	// TODO: setup Helloasso API
	helloasso := config.Helloasso{}

	var onlinePayProvider onlinepay.Provider
	if asso.SupportOnlinePay {
		provider, err := onlinepay.NewProvider(asso.OnlinePayProvider)
		check(err)
		onlinePayProvider = provider
		fmt.Println("OnlinePaiement provider:", asso.OnlinePayProvider)
	} else {
		fmt.Println("OnlinePaiement disabled")
	}

	fmt.Printf("Connecting to DB <%s> at <%s>...\n", dbCreds.Name, dbCreds.Host)
	db, err := dbCreds.ConnectPostgres()
	check(err)
	check(db.Ping())
	fmt.Println("Connecting: OK.")

	fs := files.NewFileSystem(directories.Files)

	e := echo.New()
	// Echo v5: `e.HideBanner` removed; banner is controlled by echo.StartConfig at startup.
	// Echo v5: HTTPErrorHandler signature is func(c *echo.Context, err error);
	// e.DefaultHTTPErrorHandler method removed -> top-level factory echo.DefaultHTTPErrorHandler(exposeError bool).
	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		err = echo.NewHTTPError(400, err.Error())
		echo.DefaultHTTPErrorHandler(true)(c, err)
	}

	encrypter := crypto.NewEncrypter(keys.EncryptKey)

	backofficeCt, err := backoffice.NewController(db, encrypter, keys.Backoffice, keys.FondSoutien, fs, smtp, asso, immich, helloasso)
	check(err)

	donsCt := dons.NewController(db, encrypter, keys.Dons, asso, smtp, helloasso)

	directeursCt, err := directeurs.NewController(db, keys.EncryptKey, keys.Directeurs, fs, smtp, asso, immich)
	check(err)

	equipiersCt := equipiers.NewController(db, asso.ID, encrypter, fs, immich)

	var ancvApi *ancv.Api
	if asso.SupportANCVConnect {
		cfg, err := config.NewANCV()
		check(err)
		ancvApi, err = ancv.NewApi(cfg)
		check(err)
		fmt.Printf("ANCV payment enabled (prod: %t)\n", cfg.Prod)
	}
	espacepersoCt := espaceperso.NewController(db, encrypter, smtp, asso, fs, immich, onlinePayProvider, ancvApi)

	inscriptionsCt := inscriptions.NewController(db, encrypter, smtp, asso)

	comptaCt, err := compta.NewController(db, encrypter, comptaCfg, smtp, asso)
	check(err)
	if comptaCfg.GoogleDriveKeyFile != "" {
		fmt.Printf("Google Drive acces for compta: OK.\n\tkey file: %s\n\troot folder: %s\n", comptaCfg.GoogleDriveKeyFile, comptaCfg.GoogleDriveFolderId)
	} else {
		fmt.Println("Google Drive acces for compta: missing.")
	}

	servicesCt := services.NewController(db, encrypter, smtp, asso)

	filesCt := fsAPI.NewController(db, encrypter, fs, asso)

	if isDev {
		fmt.Println("Running in dev mode :")

		// Echo v5: middleware.DefaultCORSConfig removed; CORSConfig.AllowOrigins is mandatory
		// (CORSWithConfig panics if empty); no DefaultCORSConfig.AllowMethods to append to.
		e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
			AllowOrigins:  []string{"*"},
			AllowMethods:  []string{http.MethodGet, http.MethodHead, http.MethodPut, http.MethodPatch, http.MethodPost, http.MethodDelete, http.MethodOptions},
			AllowHeaders:  []string{"Authorization", "Content-Type", "Access-Control-Allow-Origin"},
			ExposeHeaders: []string{"Content-Disposition"},
		}))
		fmt.Println("\tenabling CORS")

		// select and generate a directeur token
		camps, err := cp.SelectAllCamps(db)
		check(err)

		ids := camps.IDs()
		if len(ids) != 0 {
			camp := camps[ids[0]]
			tokenC, err := directeursCt.NewToken(camp.Id)
			check(err)
			b, _ := json.Marshal(logic.NewCampItem(camp))
			fmt.Println("\tdirecteurs dev env:")
			fmt.Printf("export const devCamp = %s;\nexport const devToken = %q\n", b, tokenC)
		}
	}

	setupRoutesBackoffice(e, backofficeCt)
	setupRoutesDirecteurs(e, directeursCt)
	setupRoutesDons(e, donsCt)
	setupRoutesEquipier(e, equipiersCt)
	setupRoutesEspaceperso(e, espacepersoCt)
	setupRoutesOnlinePay(e, espacepersoCt)
	setupRoutesInscription(e, inscriptionsCt)
	setupRoutesCompta(e, comptaCt)
	setupRoutesMisc(e, filesCt)
	setupRoutesServices(e, servicesCt, espacepersoCt)
	setupClientApps(e, asso.ID)

	if directories.Media != "" {
		// Echo v5: Group.Static route-prefix semantics changed; use "" (not "/*") for the prefix.
		e.Group("/media", cacheStatic).Static("", directories.Media)
	}

	fmt.Println("Setup done. Starting...")

	adress := getAdress(isDev)
	sc := echo.StartConfig{Address: adress, HideBanner: true}
	if err := sc.Start(context.Background(), e); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func loadEnvs(devMode, checkComptaDrive bool) (config.Asso, config.Keys, config.DB, config.SMTP, config.Directories, config.Immich, config.Compta) {
	asso, err := config.NewAsso()
	check(err)

	keys, err := config.NewKeys()
	check(err)

	db, err := config.NewDB()
	check(err)

	smtp, err := config.NewSMTP(!devMode)
	check(err)

	dirs, err := config.NewDirectories()
	check(err)

	immich, err := config.NewImmich()
	check(err)

	compta, err := config.NewCompta(checkComptaDrive)
	check(err)

	return asso, keys, db, smtp, dirs, immich, compta
}

func getAdress(devMode bool) string {
	var adress string
	if devMode {
		// also enable connection over WIFI
		adress = "0.0.0.0:1323"
	} else {
		// alwaysdata use IP and PORT env var
		host := os.Getenv("IP")
		port, err := strconv.Atoi(os.Getenv("PORT"))
		if err != nil {
			log.Fatal("no valid PORT found", err)
		}
		if strings.Count(host, ":") >= 2 { // ipV6 -> besoin de crochet
			host = "[" + host + "]"
		}
		adress = fmt.Sprintf("%s:%d", host, port)
	}
	return adress
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// Empêche le navigateur de mettre en cache
// pour avoir les dernières versions des fichiers statiques
// (essentiellement les builds .js)
func noCache(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		c.Response().Header().Set("Expires", "0")
		return next(c)
	}
}

// désactive le référencement
func noIndex(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("X-Robots-Tag", "noindex")
		return next(c)
	}
}

// cacheStatic adopt a very aggressive caching policy, suitable
// for immutable content
func cacheStatic(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "max-age=31536000")
		return next(c)
	}
}

func setupClientApps(e *echo.Echo, asso string) {
	// path must be relative to static/<asso>
	serveStaticAsso := func(path string) echo.HandlerFunc {
		return func(c *echo.Context) error { return c.File("static/" + asso + path) }
	}

	e.GET("/backoffice", serveStaticAsso("/backoffice/index.html"), middleware.Gzip(), noCache)
	e.GET("/backoffice/*", serveStaticAsso("/backoffice/index.html"), middleware.Gzip(), noCache)

	e.GET("/dons", serveStaticAsso("/dons/index.html"), middleware.Gzip(), noCache)
	e.GET("/dons/*", serveStaticAsso("/dons/index.html"), middleware.Gzip(), noCache)

	e.GET(directeurs.EndpointDirecteur, serveStaticAsso("/directeurs/index.html"), middleware.Gzip(), noCache)
	e.GET(directeurs.EndpointDirecteur+"/*", serveStaticAsso("/directeurs/index.html"), middleware.Gzip(), noCache)

	e.GET(directeurs.EndpointEquipier, serveStaticAsso("/equipier/index.html"), middleware.Gzip(), noCache, noIndex)
	e.GET(directeurs.EndpointEquipier+"/*", serveStaticAsso("/equipier/index.html"), middleware.Gzip(), noCache, noIndex)

	e.GET(logic.EndpointEspacePerso, serveStaticAsso("/espaceperso/index.html"), middleware.Gzip(), noCache, noIndex)
	e.GET(logic.EndpointEspacePerso+"/*", serveStaticAsso("/espaceperso/index.html"), middleware.Gzip(), noCache, noIndex)

	e.GET(inscriptions.EndpointInscription, serveStaticAsso("/inscription/index.html"), middleware.Gzip(), noCache)
	e.GET(inscriptions.EndpointInscription+"/*", serveStaticAsso("/inscription/index.html"), middleware.Gzip(), noCache)

	e.GET("/compta", serveStaticAsso("/compta/index.html"), middleware.Gzip(), noCache)
	e.GET("/compta/*", serveStaticAsso("/compta/index.html"), middleware.Gzip(), noCache)

	e.GET("/static/sw.js", func(c *echo.Context) error {
		c.Response().Header().Set("Service-Worker-Allowed", "/compta/")
		return serveStaticAsso("/sw.js")(c)
	}, middleware.Gzip(), noCache)

	// services also contains the index page and the CGUs
	e.GET("/", serveStaticAsso("/services/index.html"), middleware.Gzip(), noCache)
	e.GET("/cgu", serveStaticAsso("/services/index.html"), middleware.Gzip(), noCache)
	e.GET("/cgu/*", serveStaticAsso("/services/index.html"), middleware.Gzip(), noCache)
	e.GET("/services", serveStaticAsso("/services/index.html"), middleware.Gzip(), noCache)
	e.GET("/services/*", serveStaticAsso("/services/index.html"), middleware.Gzip(), noCache)

	// global static files used by frontend apps
	// Echo v5: Group.Static route-prefix semantics changed; use "" (not "/*") for the prefix.
	e.Group("/static", middleware.Gzip(), cacheStatic).Static("", "static/"+asso)
}
