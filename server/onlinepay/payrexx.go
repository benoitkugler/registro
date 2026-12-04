package onlinepay

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"registro/config"
	"registro/logic"
	ds "registro/sql/dossiers"
	"registro/utils"
)

// https://developers.payrexx.com/reference/create-a-gateway
// https://developers.payrexx.com/developer/guides/webhook
type payrexx config.Payrexx

// payrexxAPIBaseURL (without trailing /) is a variable so tests can point the client at a mocked
// backend. Payrexx has no sandbox host: test and live calls use the same API,
// with credentials of a test or production instance.
var payrexxAPIBaseURL = "https://api.payrexx.com/v1.19"

const (
	payrexxMaxBody = 1 << 20

	payrexxSuccessStatus = "confirmed"
	payrexxPurpose       = "Séjour de vacances"
	payrexxLanguage      = "fr"
)

// gatewayRequest is the subset of POST /Gateway/ parameters we need.
// Amounts are in the smallest unit of the currency ( cents for CHF/EUR ).
type gatewayRequest struct {
	Amount             int                     `json:"amount"`
	Currency           string                  `json:"currency"`
	Purpose            string                  `json:"purpose"`
	SuccessRedirectURL string                  `json:"successRedirectUrl"`
	FailedRedirectURL  string                  `json:"failedRedirectUrl"`
	CancelRedirectURL  string                  `json:"cancelRedirectUrl"`
	ReferenceID        string                  `json:"referenceId"`
	Language           string                  `json:"language"`
	Fields             map[string]payrexxField `json:"fields,omitempty"`
}

type payrexxField struct {
	Value string `json:"value"`
}

type gatewayResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Data    []struct {
		ID          int    `json:"id"`
		Link        string `json:"link"`
		ReferenceID string `json:"referenceId"`
	} `json:"data"`
}

// webhookNotification is the JSON body sent by Payrexx when a transaction
// status changes. Only the fields needed to build a [ds.Paiement] are decoded.
type webhookNotification struct {
	Transaction payrexxTransaction `json:"transaction"`
}

type payrexxTransaction struct {
	ID          int    `json:"id"`
	UUID        string `json:"uuid"`
	Amount      int    `json:"amount"`
	Status      string `json:"status"`
	Time        string `json:"time"`
	ReferenceID string `json:"referenceId"`
	Invoice     struct {
		ReferenceID    string `json:"referenceId"`
		Currency       string `json:"currency"`
		CurrencyAlpha3 string `json:"currencyAlpha3"`
	} `json:"invoice"`
	Contact struct {
		Firstname string `json:"firstname"`
		Lastname  string `json:"lastname"`
	} `json:"contact"`
}

// InitGateway implements [Provider]. It creates a Payrexx gateway and returns
// the URL of the payment page the payer must be redirected to.
func (api payrexx) InitGateway(start GatewayStart) (string, error) {
	_, link, err := api.createGateway(start)
	return link, err
}

// createGateway returns both the gateway ID and its payment-page URL. The ID
// is not part of the [Provider] interface, but lets integration tests retrieve
// the gateway from Payrexx to verify the creation.
func (api payrexx) createGateway(start GatewayStart) (int, string, error) {
	req := gatewayRequest{
		Amount:             start.Montant.Cent,
		Currency:           strings.ToUpper(start.Montant.Currency.IsoLower()),
		Purpose:            payrexxPurpose,
		SuccessRedirectURL: start.SuccesURL,
		FailedRedirectURL:  start.CancelURL,
		CancelRedirectURL:  start.CancelURL,
		// The webhook echoes this reference: it identifies the dossier.
		ReferenceID: strconv.Itoa(int(start.IdDossier)),
		Language:    payrexxLanguage,
	}
	if start.ResponsableMail != "" {
		// Prefilled contact data, not shown to the payer.
		req.Fields = map[string]payrexxField{
			"email": {Value: start.ResponsableMail},
		}
	}

	body, err := json.Marshal(req)
	if err != nil {
		return 0, "", err
	}

	u, err := url.Parse(payrexxAPIBaseURL + "/Gateway/")
	if err != nil {
		return 0, "", err
	}
	query := u.Query()
	query.Set("instance", api.Instance)
	u.RawQuery = query.Encode()

	httpReq, err := http.NewRequest(http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-API-KEY", api.ApiKey)

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return 0, "", fmt.Errorf("failed to create Payrexx gateway: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, payrexxMaxBody))
	if err != nil {
		return 0, "", fmt.Errorf("failed to read Payrexx gateway response: %w", err)
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return 0, "", fmt.Errorf("Payrexx gateway creation failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}

	var out gatewayResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return 0, "", fmt.Errorf("invalid Payrexx gateway response: %w", err)
	}
	if out.Status != "success" || len(out.Data) == 0 || out.Data[0].Link == "" {
		return 0, "", fmt.Errorf("Payrexx did not return a gateway link: %s", out.Message)
	}
	return out.Data[0].ID, out.Data[0].Link, nil
}

// ReceivePayment implements [Provider]. It verifies the webhook signature,
// then builds a [ds.Paiement] for successful transactions. Other status
// changes are ignored (as [stripeApi] does for other Stripe events).
func (api payrexx) ReceivePayment(db ds.DB, body io.ReadCloser, headers http.Header) (ds.Paiement, bool, error) {
	payload, err := io.ReadAll(io.LimitReader(body, payrexxMaxBody))
	_ = body.Close()
	if err != nil {
		return ds.Paiement{}, false, fmt.Errorf("error reading request body from Payrexx notification: %w", err)
	}

	if !api.validSignature(payload, headers.Get("X-Webhook-Signature")) {
		return ds.Paiement{}, false, fmt.Errorf("invalid signature on Payrexx notification")
	}

	var notif webhookNotification
	if err := json.Unmarshal(payload, &notif); err != nil {
		return ds.Paiement{}, false, fmt.Errorf("invalid request on Payrexx notification endpoint: %w", err)
	}
	trans := notif.Transaction
	if trans.Status != payrexxSuccessStatus {
		return ds.Paiement{}, false, nil
	}

	reference := trans.ReferenceID
	if reference == "" {
		reference = trans.Invoice.ReferenceID
	}
	idDossier, err := utils.ParseInt[ds.IdDossier](reference)
	if err != nil {
		return ds.Paiement{}, false, fmt.Errorf("invalid dossier reference in Payrexx notification: %w", err)
	}

	iso := trans.Invoice.Currency
	if iso == "" {
		iso = trans.Invoice.CurrencyAlpha3
	}
	currency, err := ds.ParseCurrency(iso)
	if err != nil {
		return ds.Paiement{}, false, err
	}

	t := time.Now().Truncate(time.Second)
	if trans.Time != "" {
		if parsed, err := time.Parse(time.RFC3339, trans.Time); err == nil {
			t = parsed.Truncate(time.Second)
		}
	}

	dossier, err := logic.LoadDossier(db, idDossier)
	if err != nil {
		return ds.Paiement{}, false, err
	}

	label := trans.UUID
	if label == "" {
		label = strconv.Itoa(trans.ID)
	}
	// Payrexx reports the name entered on the payment page in the contact
	// object; prefer it over the dossier responsable when available.
	providerName := strings.TrimSpace(trans.Contact.Firstname + " " + trans.Contact.Lastname)
	paiement := ds.Paiement{
		IdDossier: dossier.Dossier.Id,
		Payeur:    payeurName(providerName, dossier.Responsable().NOMPrenom()),
		Mode:      ds.EnLigne,
		Label:     label,
		Montant:   ds.Montant{Cent: trans.Amount, Currency: currency},
		Time:      t,
	}

	// Payrexx retries notifications: avoid creating the paiement twice.
	existings, err := ds.SelectPaiementsByIdDossiers(db, paiement.IdDossier)
	if err != nil {
		return ds.Paiement{}, false, utils.SQLError(err)
	}
	for _, p := range existings {
		if p.Label == paiement.Label && p.Mode == paiement.Mode && p.Montant == paiement.Montant {
			return ds.Paiement{}, false, nil
		}
	}

	return paiement, true, nil
}

// validSignature checks the X-Webhook-Signature header. Payrexx uses a
// lowercase hex-encoded HMAC-SHA256 of the raw request body, keyed with the
// webhook signing key (a plain UTF-8 string, not a Base64 secret).
func (api payrexx) validSignature(payload []byte, signature string) bool {
	if api.WebhookSecret == "" || signature == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(api.WebhookSecret))
	_, _ = mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(expected), []byte(strings.ToLower(strings.TrimSpace(signature)))) == 1
}
