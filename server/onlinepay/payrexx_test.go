package onlinepay

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	ds "registro/sql/dossiers"
	pr "registro/sql/personnes"
	tu "registro/utils/testutils"
)

const (
	payrexxTestSecret = "test-webhook-secret"
	payrexxTestUUID   = "tx-uuid-1234"
	payrexxTestTime   = "2025-10-06T02:34:21+00:00"
)

type payrexxMockCapture struct {
	request *http.Request
	body    []byte
}

// mockPayrexx serves the gateway creation endpoint and records the request.
func mockPayrexx(t *testing.T, status int, response string) (*httptest.Server, *payrexxMockCapture) {
	t.Helper()
	capture := &payrexxMockCapture{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("failed to read mocked request: %v", err)
		}
		capture.request = r
		capture.body = body
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(server.Close)
	return server, capture
}

func withPayrexxBackend(t *testing.T, url string) {
	t.Helper()
	previous := payrexxAPIBaseURL
	payrexxAPIBaseURL = url
	t.Cleanup(func() { payrexxAPIBaseURL = previous })
}

func TestPayrexxInitGateway(t *testing.T) {
	const link = "https://demo.payrexx.com/fr/?payment=db8c618c87dc91f100292f6ffd9c5044"
	server, capture := mockPayrexx(t, http.StatusOK,
		`{"status":"success","data":[{"id":42,"link":"`+link+`"}]}`)
	withPayrexxBackend(t, server.URL)

	api := payrexx{Instance: "demo", ApiKey: "test-api-key", WebhookSecret: payrexxTestSecret}
	url, err := api.InitGateway(GatewayStart{
		IdDossier:       17,
		ResponsableMail: "jane@example.com",
		Montant:         ds.NewFrancsuisses(25.30),
		SuccesURL:       "https://example.org/success",
		CancelURL:       "https://example.org/cancel",
	})
	tu.AssertNoErr(t, err)
	if url != link {
		t.Fatalf("unexpected gateway URL %q, want %q", url, link)
	}

	gotRequest := capture.request
	if gotRequest == nil {
		t.Fatal("the Payrexx API was not called")
	}
	if gotRequest.Method != http.MethodPost || gotRequest.URL.Path != "/Gateway/" {
		t.Fatalf("unexpected request %s %s", gotRequest.Method, gotRequest.URL.Path)
	}
	if got := gotRequest.URL.Query().Get("instance"); got != "demo" {
		t.Fatalf("unexpected instance %q", got)
	}
	if got := gotRequest.Header.Get("X-API-KEY"); got != "test-api-key" {
		t.Fatalf("unexpected API key header %q", got)
	}
	if got := gotRequest.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("unexpected content type %q", got)
	}

	var body gatewayRequest
	err = json.Unmarshal(capture.body, &body)
	tu.AssertNoErr(t, err)
	if body.Amount != 2530 || body.Currency != "CHF" {
		t.Fatalf("unexpected amount/currency %d %q", body.Amount, body.Currency)
	}
	if body.ReferenceID != "17" || body.Language != "fr" || body.Purpose == "" {
		t.Fatalf("unexpected gateway parameters %+v", body)
	}
	if body.SuccessRedirectURL != "https://example.org/success" ||
		body.CancelRedirectURL != "https://example.org/cancel" ||
		body.FailedRedirectURL != "https://example.org/cancel" {
		t.Fatalf("unexpected redirect URLs %+v", body)
	}
	if got := body.Fields["email"].Value; got != "jane@example.com" {
		t.Fatalf("unexpected payer email %q", got)
	}
}

func TestPayrexxInitGatewayWithoutEmail(t *testing.T) {
	server, capture := mockPayrexx(t, http.StatusOK,
		`{"status":"success","data":[{"id":1,"link":"https://demo.payrexx.com/fr/?payment=abc"}]}`)
	withPayrexxBackend(t, server.URL)

	api := payrexx{Instance: "demo", ApiKey: "key", WebhookSecret: payrexxTestSecret}
	_, err := api.InitGateway(GatewayStart{IdDossier: 1, Montant: ds.NewEuros(2)})
	tu.AssertNoErr(t, err)

	var body map[string]any
	tu.AssertNoErr(t, json.Unmarshal(capture.body, &body))
	if _, has := body["fields"]; has {
		t.Fatal("fields must be omitted when no payer email is provided")
	}
	if body["currency"] != "EUR" {
		t.Fatalf("unexpected currency %v", body["currency"])
	}
}

func TestPayrexxInitGatewayAPIError(t *testing.T) {
	server, _ := mockPayrexx(t, http.StatusUnauthorized, `{"status":"error","message":"bad API key"}`)
	withPayrexxBackend(t, server.URL)

	api := payrexx{Instance: "demo", ApiKey: "bad", WebhookSecret: payrexxTestSecret}
	if _, err := api.InitGateway(GatewayStart{IdDossier: 1, Montant: ds.NewEuros(2)}); err == nil {
		t.Fatal("expected an error on an API failure")
	}
}

func payrexxTestNotification(reference, status, firstname, lastname string) []byte {
	body, _ := json.Marshal(map[string]any{
		"transaction": map[string]any{
			"id":          1234,
			"uuid":        payrexxTestUUID,
			"amount":      2530,
			"status":      status,
			"time":        payrexxTestTime,
			"referenceId": reference,
			"invoice": map[string]any{
				"referenceId": reference,
				"currency":    "CHF",
			},
			"contact": map[string]any{
				"firstname": firstname,
				"lastname":  lastname,
			},
		},
	})
	return body
}

func payrexxSignedHeaders(secret string, payload []byte) http.Header {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	headers := http.Header{}
	headers.Set("X-Webhook-Signature", hex.EncodeToString(mac.Sum(nil)))
	return headers
}

func payrexxTestDB(t *testing.T) (ds.DB, ds.IdDossier) {
	t.Helper()
	db := tu.NewTestDB(t, "../migrations/create_1_tables.sql",
		"../migrations/create_2_json_funcs.sql", "../migrations/create_3_constraints.sql",
		"../migrations/init.sql")
	t.Cleanup(db.Remove)

	p, err := pr.Personne{Identite: pr.Identite{Nom: "Doe", Prenom: "Jane"}}.Insert(db)
	tu.AssertNoErr(t, err)
	d, err := ds.Dossier{IdTaux: 1, IdResponsable: p.Id}.Insert(db)
	tu.AssertNoErr(t, err)
	return db, d.Id
}

func TestPayrexxReceivePayment(t *testing.T) {
	db, idDossier := payrexxTestDB(t)
	api := payrexx{Instance: "demo", ApiKey: "key", WebhookSecret: payrexxTestSecret}
	reference := strconv.Itoa(int(idDossier))
	payload := payrexxTestNotification(reference, "confirmed", "Alice", "Example")

	t.Run("missing signature", func(t *testing.T) {
		_, ok, err := api.ReceivePayment(db, io.NopCloser(bytes.NewReader(payload)), http.Header{})
		if err == nil || ok {
			t.Fatal("expected a signature error")
		}
	})

	t.Run("invalid signature", func(t *testing.T) {
		headers := http.Header{}
		headers.Set("X-Webhook-Signature", strings.Repeat("0", 64))
		_, ok, err := api.ReceivePayment(db, io.NopCloser(bytes.NewReader(payload)), headers)
		if err == nil || ok {
			t.Fatal("expected a signature error")
		}
	})

	t.Run("invalid payload", func(t *testing.T) {
		bad := []byte("not json")
		_, ok, err := api.ReceivePayment(db, io.NopCloser(bytes.NewReader(bad)), payrexxSignedHeaders(payrexxTestSecret, bad))
		if err == nil || ok {
			t.Fatal("expected a decoding error")
		}
	})

	t.Run("other status is ignored", func(t *testing.T) {
		other := payrexxTestNotification(reference, "cancelled", "", "")
		paiement, ok, err := api.ReceivePayment(db, io.NopCloser(bytes.NewReader(other)), payrexxSignedHeaders(payrexxTestSecret, other))
		tu.AssertNoErr(t, err)
		if ok || paiement != (ds.Paiement{}) {
			t.Fatalf("cancelled notification should be ignored, got %+v, %v", paiement, ok)
		}
	})

	t.Run("invalid dossier reference", func(t *testing.T) {
		bad := payrexxTestNotification("not-an-id", "confirmed", "", "")
		_, ok, err := api.ReceivePayment(db, io.NopCloser(bytes.NewReader(bad)), payrexxSignedHeaders(payrexxTestSecret, bad))
		if err == nil || ok {
			t.Fatal("expected an error for an invalid dossier reference")
		}
	})

	t.Run("no contact name falls back to dossier responsable", func(t *testing.T) {
		noName := payrexxTestNotification(reference, "confirmed", "", "")
		paiement, ok, err := api.ReceivePayment(db, io.NopCloser(bytes.NewReader(noName)), payrexxSignedHeaders(payrexxTestSecret, noName))
		tu.AssertNoErr(t, err)
		if !ok || paiement.Payeur != "DOE Jane" {
			t.Fatalf("unexpected paiement %+v, %v", paiement, ok)
		}
	})

	t.Run("confirmed payment", func(t *testing.T) {
		paiement, ok, err := api.ReceivePayment(db, io.NopCloser(bytes.NewReader(payload)), payrexxSignedHeaders(payrexxTestSecret, payload))
		tu.AssertNoErr(t, err)
		if !ok {
			t.Fatal("expected a paiement")
		}
		if paiement.IdDossier != idDossier || paiement.Label != payrexxTestUUID {
			t.Fatalf("unexpected paiement %+v", paiement)
		}
		if want := (ds.Montant{Cent: 2530, Currency: ds.FrancsSuisse}); paiement.Montant != want {
			t.Fatalf("unexpected amount %+v", paiement.Montant)
		}
		if paiement.Mode != ds.EnLigne || paiement.IsRemboursement {
			t.Fatalf("unexpected mode/refund flag %+v", paiement)
		}
		if want := time.Date(2025, 10, 6, 2, 34, 21, 0, time.UTC); !paiement.Time.Equal(want) {
			t.Fatalf("unexpected time %s, want %s", paiement.Time, want)
		}
		if paiement.Payeur != "Alice Example" {
			t.Fatalf("unexpected payeur %q", paiement.Payeur)
		}

		// The controller stores the paiement. Payrexx retries notifications:
		// once stored, the same payment must be ignored.
		_, err = paiement.Insert(db)
		tu.AssertNoErr(t, err)
		again, ok, err := api.ReceivePayment(db, io.NopCloser(bytes.NewReader(payload)), payrexxSignedHeaders(payrexxTestSecret, payload))
		tu.AssertNoErr(t, err)
		if ok || again != (ds.Paiement{}) {
			t.Fatalf("duplicate notification should be ignored, got %+v, %v", again, ok)
		}
	})
}
