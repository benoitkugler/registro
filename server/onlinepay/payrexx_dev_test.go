//go:build payrexx_integration

// Payrexx dev integration tests. These call the API of the dev instance
// configured in server/env.sh (or in the process environment) and replay a
// captured webhook. They are excluded from normal test runs. From server/, run:
//
//	go test -tags payrexx_integration ./onlinepay -run TestPayrexxDev -count=1 -v
//
// Required environment variables (see README.md):
//   - PAYREXX_INSTANCE
//   - PAYREXX_API_KEY
//   - PAYREXX_WEBHOOK_SECRET
//   - PAYREXX_DEV_WEBHOOK_PAYLOAD: path to a JSON file containing a capture of
//     a real transaction webhook (the "transaction" object at the root).
package onlinepay

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"registro/config"
	ds "registro/sql/dossiers"
	pr "registro/sql/personnes"
	tu "registro/utils/testutils"
)

const payrexxDevWebhookEnv = "PAYREXX_DEV_WEBHOOK_PAYLOAD"

func payrexxDevConfig(t *testing.T) config.Payrexx {
	t.Helper()
	tu.LoadEnv(t, "../env.sh")
	cfg, err := config.NewPayrexx()
	tu.AssertNoErr(t, err)
	return cfg
}

func payrexxDevDB(t *testing.T) (ds.DB, ds.IdDossier) {
	t.Helper()
	db := tu.NewTestDB(t, "../migrations/create_1_tables.sql",
		"../migrations/create_2_json_funcs.sql", "../migrations/create_3_constraints.sql",
		"../migrations/init.sql")
	t.Cleanup(db.Remove)

	p, err := pr.Personne{Identite: pr.Identite{Nom: "Payrexx", Prenom: "Dev"}}.Insert(db)
	tu.AssertNoErr(t, err)
	d, err := ds.Dossier{IdTaux: 1, IdResponsable: p.Id}.Insert(db)
	tu.AssertNoErr(t, err)
	return db, d.Id
}

// retrieveGateway verifies through the API that the gateway was really created.
func retrieveGateway(t *testing.T, cfg config.Payrexx, id int) gatewayResponse {
	t.Helper()
	u, err := url.Parse(strings.TrimRight(payrexxAPIBaseURL, "/") + "/Gateway/" + strconv.Itoa(id) + "/")
	tu.AssertNoErr(t, err)
	query := u.Query()
	query.Set("instance", cfg.Instance)
	u.RawQuery = query.Encode()

	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	tu.AssertNoErr(t, err)
	req.Header.Set("X-API-KEY", cfg.ApiKey)

	resp, err := http.DefaultClient.Do(req)
	tu.AssertNoErr(t, err)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET gateway %d: HTTP %d", id, resp.StatusCode)
	}

	var out gatewayResponse
	tu.AssertNoErr(t, json.NewDecoder(io.LimitReader(resp.Body, payrexxMaxBody)).Decode(&out))
	if out.Status != "success" || len(out.Data) == 0 {
		t.Fatalf("unexpected gateway response: %+v", out)
	}
	if out.Data[0].ID != id {
		t.Fatalf("retrieved gateway %d, want %d", out.Data[0].ID, id)
	}
	return out
}

// TestPayrexxDev exercises gateway creation against the dev instance and
// replays a captured transaction webhook through ReceivePayment.
func TestPayrexxDev(t *testing.T) {
	cfg := payrexxDevConfig(t)
	db, idDossier := payrexxDevDB(t)
	api := payrexx(cfg)

	id, link, err := api.createGateway(GatewayStart{
		IdDossier:       idDossier,
		ResponsableMail: "payrexx-dev@example.org",
		Montant:         ds.NewFrancsuisses(12.34),
		SuccesURL:       "https://example.org/success",
		CancelURL:       "https://example.org/cancel",
	})
	tu.AssertNoErr(t, err)
	if !strings.HasPrefix(link, "https://") || !strings.Contains(link, cfg.Instance) {
		t.Fatalf("unexpected gateway link %q", link)
	}
	t.Logf("created Payrexx gateway %d: %s", id, link)

	created := retrieveGateway(t, cfg, id)
	if created.Data[0].ReferenceID != strconv.Itoa(int(idDossier)) {
		t.Fatalf("unexpected referenceId %q", created.Data[0].ReferenceID)
	}

	path := os.Getenv(payrexxDevWebhookEnv)
	if path == "" {
		t.Skipf("set %s to a captured Payrexx webhook JSON file to test the notification", payrexxDevWebhookEnv)
	}
	raw, err := os.ReadFile(path)
	tu.AssertNoErr(t, err)

	var expected webhookNotification
	tu.AssertNoErr(t, json.Unmarshal(raw, &expected))
	if expected.Transaction.Status != payrexxSuccessStatus {
		t.Skipf("captured webhook status is %q, want %q", expected.Transaction.Status, payrexxSuccessStatus)
	}

	// Point the capture at the dossier created for this test, keeping all the
	// other fields (including unknown ones) untouched.
	var notification map[string]any
	tu.AssertNoErr(t, json.Unmarshal(raw, &notification))
	tx, ok := notification["transaction"].(map[string]any)
	if !ok {
		t.Fatal("captured webhook has no transaction object")
	}
	tx["referenceId"] = strconv.Itoa(int(idDossier))
	payload, err := json.Marshal(notification)
	tu.AssertNoErr(t, err)

	headers := http.Header{}
	mac := hmacSHA256(cfg.WebhookSecret, payload)
	headers.Set("X-Webhook-Signature", mac)

	paiement, ok, err := api.ReceivePayment(db, io.NopCloser(bytes.NewReader(payload)), headers)
	tu.AssertNoErr(t, err)
	if !ok {
		t.Fatal("expected a paiement from the captured webhook")
	}
	if paiement.IdDossier != idDossier || paiement.Label == "" || paiement.Payeur == "" {
		t.Fatalf("unexpected paiement %+v", paiement)
	}
	currency, err := ds.ParseCurrency(expected.Transaction.Invoice.Currency)
	tu.AssertNoErr(t, err)
	if want := (ds.Montant{Cent: expected.Transaction.Amount, Currency: currency}); paiement.Montant != want {
		t.Fatalf("unexpected amount %+v, want %+v", paiement.Montant, want)
	}
	if expected.Transaction.Time != "" {
		want, err := time.Parse(time.RFC3339, expected.Transaction.Time)
		tu.AssertNoErr(t, err)
		if !paiement.Time.Equal(want.Truncate(time.Second)) {
			t.Fatalf("unexpected time %s, want %s", paiement.Time, want)
		}
	}
	t.Logf("recorded payment %+v", paiement)
}

// hmacSHA256 returns the lowercase hex HMAC used by Payrexx webhooks.
func hmacSHA256(secret string, payload []byte) string {
	// Mirrors the signature Payrexx computes from the webhook signing key.
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}
