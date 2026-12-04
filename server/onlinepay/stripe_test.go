package onlinepay

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"testing"

	"registro/config"
	"registro/sql/dossiers"
	ds "registro/sql/dossiers"
	pr "registro/sql/personnes"
	tu "registro/utils/testutils"

	"github.com/stripe/stripe-go/v87"
)

func TestInitGateway(t *testing.T) {
	tu.LoadEnv(t, "../env.sh")
	cfg, err := config.NewStripe()
	tu.AssertNoErr(t, err)

	api := stripeApi(cfg)
	id, err := api.InitGateway(GatewayStart{
		IdDossier: 1,
		Montant:   dossiers.NewFrancsuisses(2.53),
		SuccesURL: "http://test.fr",
		CancelURL: "http://test.fr",
	})
	tu.AssertNoErr(t, err)
	fmt.Println(id)
}

func TestStripeReceivePayment(t *testing.T) {
	// this test requires stripe CLI forwarding, setup with
	// stripe listen --all-thin --forward-to localhost:1324/stripe_test -l
	t.Skip("requires stripe CLI")

	// initial setup
	tu.LoadEnv(t, "../env.sh")
	cfg, err := config.NewStripe()
	tu.AssertNoErr(t, err)

	db := tu.NewTestDB(t, "../migrations/create_1_tables.sql",
		"../migrations/create_2_json_funcs.sql", "../migrations/create_3_constraints.sql",
		"../migrations/init.sql")
	defer db.Remove()

	p, err := pr.Personne{}.Insert(db)
	tu.AssertNoErr(t, err)
	d, err := ds.Dossier{IdTaux: 1, IdResponsable: p.Id}.Insert(db)
	tu.AssertNoErr(t, err)
	tu.Assert(t, d.Id == 1)

	api := stripeApi(cfg)

	_, _, err = api.ReceivePayment(db, io.NopCloser(bytes.NewReader(nil)), http.Header{})
	tu.AssertErr(t, err)

	type stripePayload struct {
		Payload []byte
		Headers http.Header
	}
	events := make(chan stripePayload)
	http.HandleFunc("/stripe_test", func(w http.ResponseWriter, r *http.Request) {
		content, err := io.ReadAll(r.Body)
		if err != nil {
			panic(err)
		}
		events <- stripePayload{content, r.Header}
	})

	go func() {
		fmt.Println("Setting up go test endpoint...")
		err := http.ListenAndServe(":1324", nil)
		if err != nil {
			panic(err)
		}
	}()

	testCurrency := func(t *testing.T, c ds.Currency) {
		go func() {
			currency := c.IsoLower()
			fmt.Println("Triggering event with currency", currency, "...")
			err := exec.Command("stripe", "trigger", "checkout.session.completed", "--override", fmt.Sprintf("price:currency=%s", currency), "--override", fmt.Sprintf("checkout_session:currency=%s", currency), "--override", "checkout_session:metadata.id_dossier=1").Run()
			if err != nil {
				panic(err)
			}
		}()

		for {
			event := <-events
			isSessionCompleted := bytes.Contains(event.Payload, []byte("checkout.session.completed"))

			_, _, err = api.ReceivePayment(db, io.NopCloser(bytes.NewReader(event.Payload)), http.Header{}) // missing signature
			tu.AssertErr(t, err)

			paiement, ok, err := api.ReceivePayment(db, io.NopCloser(bytes.NewReader(event.Payload)), event.Headers)
			tu.AssertNoErr(t, err) // all event should success
			tu.Assert(t, ok == isSessionCompleted)
			if isSessionCompleted {
				tu.Assert(t, paiement.Montant == ds.Montant{Cent: 3000, Currency: c})
				tu.Assert(t, !paiement.IsRemboursement)
				tu.Assert(t, paiement.Label != "")
				break // we assume this is the last event send
			}
		}
	}
	testCurrency(t, ds.Euros)
	testCurrency(t, ds.FrancsSuisse)
}

// TestStripeParsePaiement checks that the name collected by Checkout takes
// precedence over the dossier responsable, with no Stripe CLI required.
func TestStripeParsePaiement(t *testing.T) {
	db, idDossier := payrexxTestDB(t)
	session := &stripe.CheckoutSession{
		Currency:    "chf",
		AmountTotal: 2530,
		Metadata: map[string]string{
			metadataKey: strconv.Itoa(int(idDossier)),
		},
		CustomerDetails: &stripe.CheckoutSessionCustomerDetails{Name: "Alice Example"},
		PaymentIntent:   &stripe.PaymentIntent{ID: "pi_test"},
	}

	paiement, err := parseStripePaiement(db, session)
	tu.AssertNoErr(t, err)
	if paiement.Payeur != "Alice Example" {
		t.Fatalf("unexpected payeur %q", paiement.Payeur)
	}

	session.CustomerDetails = nil
	paiement, err = parseStripePaiement(db, session)
	tu.AssertNoErr(t, err)
	if paiement.Payeur != "DOE Jane" {
		t.Fatalf("unexpected fallback payeur %q", paiement.Payeur)
	}
}
