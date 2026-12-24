package oauth

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"payssage/errs"
	"payssage/internal/apps"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/internal/events"
	"payssage/internal/seal"
	"payssage/internal/sqlc"
	"payssage/models"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/telemetry"
	"github.com/go-chi/chi/v5"
)

type Deps struct {
	DB     *sqlc.DB
	Authz  *authz.Service
	Apps   *apps.Apps
	Vault  *seal.Vault
	Tx     database.TxRunner
	Audit  *audit.Log
	Events *events.Emitter
	// Payments ends what a seller leaves open (intents.Operations).
	Payments interface {
		ReleaseSeller(ctx context.Context, sellerID uuid.UUID, app models.AppKey) error
	}
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ProviderCallback(ctx context.Context, provider, code, state string) (string, error) {
	oauthState, err := o.DB.TakeOAuthState(ctx, state)
	if err != nil {
		return "", err
	}
	if oauthState.Provider != provider {
		return "", errs.ErrInvalidProvider
	}
	if oauthState.WalletID == nil {
		return "", errs.ErrSellerFlowNeedsWallet
	}

	app, err := o.Apps.ByKey(ctx, models.AppKey{Sandbox: oauthState.Sandbox, CollectorID: oauthState.CollectorID})
	if err != nil {
		return "", err
	}
	oauthProvider, err := o.Apps.Provider(app)
	if err != nil {
		return "", err
	}
	account, err := oauthProvider.FinishConnect(ctx, code, oauthState.ProviderAccount)
	if err != nil {
		return "", err
	}
	err = o.saveSeller(ctx, app, account, oauthState)
	if err != nil {
		return "", err
	}
	return oauthState.FinalRedirectURL, nil // the app hears the rest from seller.connected
}

// saveSeller connects an account to the seller the app named, or to the one
// that already has it: the same account connected twice is one seller, however
// many things the app uses it for.
func (o *Operations) saveSeller(ctx context.Context, app models.ProviderApp, account *models.ProviderAccount, state *models.OAuthState) error {
	sealed, err := o.Vault.Seal(account.Credentials)
	if err != nil {
		return err
	}
	connection := models.Seller{
		WalletID: *state.WalletID, Provider: app.Provider, Sandbox: app.Sandbox, CollectorID: app.CollectorID,
		ProviderUserID: account.ID, PublicKey: account.PublicKey, Ready: account.Ready, Methods: account.Methods, Credentials: sealed,
	}
	var outbox events.Outbox
	event := audit.Event{Action: models.AuditSellerConnected, WalletID: state.WalletID, After: audit.Fields{"provider": app.Provider, "sandbox": app.Sandbox}}
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if state.SellerID != nil {
			connection.ID = *state.SellerID
			current, err := o.DB.GetSeller(ctx, sqlc.GetSellerParams{ID: connection.ID, Sandbox: connection.Sandbox, CollectorID: connection.CollectorID})
			if err != nil {
				return err
			}
			if current.ProviderUserID != "" && current.ProviderUserID != connection.ProviderUserID {
				return errs.ErrSellerHasAnotherAccount
			}
		} else {
			known, err := o.DB.FindSellerAccount(ctx, sqlc.FindSellerAccountParams{
				WalletID: connection.WalletID, Sandbox: connection.Sandbox, CollectorID: connection.CollectorID, ProviderUserID: connection.ProviderUserID,
			})
			if err != nil && !errors.Is(err, database.ErrNotFound) {
				return err
			}
			connection.ID = known // zero makes a new one
		}
		saved, err := o.connect(ctx, connection)
		if err != nil {
			return err
		}
		event.Target = &saved.ID
		what := "connected"
		if !saved.Ready {
			what = "signing_up"
		}
		err = o.Events.Save(ctx, &outbox, events.Seller(what, saved, state.Reference))
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	if err != nil {
		return err
	}
	o.Events.Send(ctx, &outbox)
	return nil
}

// connect saves a seller's connection, making the seller when it has no ID. It
// needs a transaction.
func (o *Operations) connect(ctx context.Context, seller models.Seller) (*models.Seller, error) {
	if seller.ID == uuid.Nil() {
		id, err := o.DB.CreateSeller(ctx, sqlc.CreateSellerParams{WalletID: seller.WalletID, Provider: seller.Provider})
		if err != nil {
			return nil, err
		}
		seller.ID = id
	}
	err := o.DB.SaveSellerConnection(ctx, sqlc.SaveSellerConnectionParams{
		SellerID: seller.ID, Sandbox: seller.Sandbox, CollectorID: seller.CollectorID, WalletID: seller.WalletID, ProviderUserID: seller.ProviderUserID,
		Credentials: seller.Credentials, PublicKey: seller.PublicKey, Ready: seller.Ready, Methods: append([]models.PaymentMethod{}, seller.Methods...),
	})
	if err != nil {
		return nil, err
	}
	return o.DB.GetSeller(ctx, sqlc.GetSellerParams{ID: seller.ID, Sandbox: seller.Sandbox, CollectorID: seller.CollectorID})
}

// ConnectProvider starts a seller's connection to the app its wallet uses, on
// the side the wallet is on.
func (o *Operations) ConnectProvider(ctx context.Context, payload models.ConnectInput) (string, error) {
	if payload.Flow != models.OAuthFlowSeller {
		return "", errs.ErrInvalidFlow
	}
	if payload.WalletID == nil {
		return "", errs.ErrSellerFlowNeedsWallet
	}
	wallet, err := o.DB.GetWalletByID(ctx, *payload.WalletID)
	if err != nil {
		return "", err
	}
	err = o.Authz.Payments(ctx, wallet.ID, models.OrganizationRoleAdmin)
	if err != nil {
		return "", err
	}
	app, _, err := o.Apps.ForWallet(ctx, wallet)
	if err != nil {
		return "", err
	}
	if app.Provider != payload.Provider {
		return "", errs.ErrProviderMismatch
	}
	var started string // the account of a seller who left halfway
	if payload.SellerID != nil {
		seller, err := o.DB.GetSeller(ctx, sqlc.GetSellerParams{ID: *payload.SellerID, Sandbox: app.Sandbox, CollectorID: app.CollectorID})
		if err != nil {
			return "", err
		}
		started = seller.ProviderUserID
		if seller.WalletID != wallet.ID || seller.Provider != app.Provider {
			return "", errs.ErrSellerNotFound
		}
	}

	provider, err := o.Apps.Provider(app)
	if err != nil {
		return "", err
	}
	stateToken, err := generateState()
	if err != nil {
		return "", err
	}
	state := models.OAuthState{
		State:            stateToken,
		WalletID:         &wallet.ID,
		OwnerID:          wallet.OwnerID,
		Provider:         app.Provider,
		Flow:             payload.Flow,
		FinalRedirectURL: payload.FinalRedirectURL,
		Sandbox:          app.Sandbox,
		CollectorID:      app.CollectorID,
		SellerID:         payload.SellerID,
		Reference:        *cmp.Or(payload.Reference, new("")),
		ProviderAccount:  started,
		ExpiresAt:        time.Now().Add(approvalTime),
	}
	if provider.Capabilities().SellerSignsUp {
		state.ExpiresAt = time.Now().Add(signUpTime)
	}
	page, made, err := provider.StartConnect(ctx, models.ConnectStart{State: stateToken, Account: started, Business: payload.Business})
	if err != nil {
		return "", err
	}
	if made != nil {
		// Saved before they go, so their sign-up counts even if the browser
		// never comes back.
		state.ProviderAccount = made.ID
		err = o.saveSeller(ctx, app, made, &state)
		if err != nil {
			return "", err
		}
	}
	_, err = o.DB.CreateOAuthState(ctx, sqlc.CreateOAuthStateParams{
		State: state.State, WalletID: state.WalletID, OrganizationID: state.OrganizationID, OwnerID: state.OwnerID, Provider: state.Provider,
		Flow: state.Flow, FinalRedirectUrl: state.FinalRedirectURL, Sandbox: state.Sandbox, SellerID: state.SellerID, CollectorID: state.CollectorID,
		Reference: state.Reference, ProviderAccount: state.ProviderAccount, ExpiresAt: state.ExpiresAt,
	})
	if err != nil {
		return "", err
	}
	// The browser that comes back says nothing about who asked for this.
	o.Audit.Observe(ctx, audit.Event{Action: models.AuditSellerConnecting, WalletID: &wallet.ID, Target: payload.SellerID, After: audit.Fields{"provider": app.Provider, "sandbox": app.Sandbox}})
	return page, nil
}

const (
	approvalTime = 5 * time.Minute
	signUpTime   = 7 * 24 * time.Hour // with documents to find
)

// ListProviders says what each provider can do.
func (o *Operations) ListProviders(context.Context) ([]models.ProviderCapabilities, error) {
	list := make([]models.ProviderCapabilities, 0, len(o.Apps.Providers))
	for name := range o.Apps.Providers {
		provider, err := o.Apps.Provider(models.ProviderApp{Provider: name})
		if err != nil {
			return nil, err
		}
		list = append(list, provider.Capabilities())
	}
	slices.SortFunc(list, func(a, b models.ProviderCapabilities) int { return strings.Compare(a.Provider, b.Provider) })
	return list, nil
}

// Return is where a provider's sign-up page sends the browser back to. It
// goes on to the app's page.
func (o *Operations) Return(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	if state == "" { // back from a buyer's bank, with no page of the app's to go to
		_, _ = w.Write([]byte("You can close this page and go back to the shop."))
		return
	}
	to, err := o.ProviderCallback(r.Context(), chi.URLParam(r, "provider"), "", state)
	if err != nil {
		httpserver.WriteError(w, r, err)
		return
	}
	http.Redirect(w, r, to, http.StatusFound) //nolint:gosec // the page the wallet's app named when it started this
}

// AccountChanged is the provider telling that a seller can sell now, or can't
// any more.
func (o *Operations) AccountChanged(ctx context.Context, app models.ProviderApp, account *models.ProviderAccount) error {
	sellers, err := o.DB.ListActiveSellersByProviderUserID(ctx, sqlc.ListActiveSellersByProviderUserIDParams{
		Provider: app.Provider, Sandbox: app.Sandbox, CollectorID: app.CollectorID, ProviderUserID: account.ID,
	})
	if err != nil {
		return err
	}
	for i := range sellers {
		was := sellers[i].Ready
		sellers[i].Ready, sellers[i].Methods, sellers[i].PublicKey = account.Ready, account.Methods, app.PublicKey
		var outbox events.Outbox
		err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
			saved, err := o.connect(ctx, sellers[i])
			if err != nil || was == account.Ready {
				return err
			}
			what := "connected"
			if !saved.Ready {
				what = "blocked"
			}
			return o.Events.Save(ctx, &outbox, events.Seller(what, saved, ""))
		})
		if err != nil {
			return events.Internal("save a seller's change", err)
		}
		o.Events.Send(ctx, &outbox)
	}
	return nil
}

func generateState() (string, error) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// RevokeProvider disconnects a seller from the app its wallet uses now.
func (o *Operations) RevokeProvider(ctx context.Context, input models.RevokeInput) error {
	if input.Flow != models.OAuthFlowSeller {
		return errs.ErrInvalidFlow
	}
	seller, err := o.DB.GetSeller(ctx, sqlc.GetSellerParams{ID: input.ID})
	if err != nil {
		return err
	}
	_, err = o.Authz.Wallet(ctx, seller.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}
	if seller.Provider != input.Provider {
		return errs.ErrProviderMismatch
	}
	wallet, err := o.DB.GetWalletByID(ctx, seller.WalletID)
	if err != nil {
		return err
	}
	app, _, err := o.Apps.ForWallet(ctx, wallet)
	if err != nil {
		return err
	}
	seller, err = o.DB.GetSeller(ctx, sqlc.GetSellerParams{ID: input.ID, Sandbox: app.Sandbox, CollectorID: app.CollectorID})
	if err != nil || !seller.Linked() {
		return err
	}
	return o.disconnect(ctx, seller, func() error { return o.leave(ctx, app, seller) })
}

func (o *Operations) sameAccount(ctx context.Context, app models.ProviderApp, providerUserID string) ([]models.Seller, error) {
	return o.DB.ListAccountConnections(ctx, sqlc.ListAccountConnectionsParams{
		Provider: app.Provider, Sandbox: app.Sandbox, ProviderUserID: providerUserID, SharedClientID: o.Apps.Shared(app.Sandbox).ClientID, ClientID: app.ClientID,
	})
}

// leave ends a connection at the provider. That ends every connection of the
// account to the app, so while another one is active, in any wallet, only
// Payssage forgets this one.
func (o *Operations) leave(ctx context.Context, app models.ProviderApp, seller *models.Seller) error {
	active, err := o.sameAccount(ctx, app, seller.ProviderUserID)
	if err != nil {
		return err
	}
	for _, other := range active {
		if other.ID != seller.ID || !other.App().Is(seller.App()) {
			return nil
		}
	}
	provider, err := o.Apps.Provider(app)
	if err != nil {
		return err
	}
	return provider.Disconnect(ctx, seller)
}

// LeaveWallet ends all of a wallet's connections before it is erased. The
// provider failing doesn't stop that: it's logged.
func (o *Operations) LeaveWallet(ctx context.Context, walletID uuid.UUID) error {
	sellers, err := o.DB.ListWalletConnections(ctx, walletID)
	if err != nil {
		return err
	}
	for i := range sellers {
		seller := &sellers[i]
		app, failed := o.Apps.ByKey(ctx, seller.App())
		if failed == nil {
			failed = o.leave(ctx, app, seller)
		}
		if failed != nil {
			telemetry.Log().ErrorContext(ctx, "seller not disconnected at the provider", slog.String("seller_id", seller.ID.String()), telemetry.Err(failed))
		}
		err = errors.Join(err, o.DB.RevokeSeller(ctx, sqlc.RevokeSellerParams{SellerID: seller.ID, Sandbox: seller.Sandbox, CollectorID: seller.CollectorID}))
	}
	return err
}

// AccountGone is the provider telling that an account disconnected from an
// app, on its own site or because Payssage asked. It ended every connection of
// the account to that app.
func (o *Operations) AccountGone(ctx context.Context, app models.ProviderApp, providerUserID string) error {
	sellers, err := o.sameAccount(ctx, app, providerUserID)
	if err != nil {
		return err
	}
	for i := range sellers {
		o.Events.SellerLost(ctx, sellers[i].WalletID, sellers[i].ID, app.Sandbox)
		err = errors.Join(err, o.disconnect(ctx, &sellers[i], func() error { return nil }))
	}
	return err
}

// disconnect ends a seller's open payments while the token may still work,
// then the connection at the provider, and then here. The provider failing
// doesn't keep the seller connected here.
func (o *Operations) disconnect(ctx context.Context, seller *models.Seller, atProvider func() error) error {
	err := o.Payments.ReleaseSeller(ctx, seller.ID, seller.App())
	if err != nil {
		return err
	}
	failed := atProvider()
	if failed != nil {
		telemetry.Log().ErrorContext(ctx, "seller not disconnected at the provider", slog.String("seller_id", seller.ID.String()), telemetry.Err(failed))
	}
	var outbox events.Outbox
	event := audit.Event{Action: models.AuditSellerDisconnected, WalletID: &seller.WalletID, Target: &seller.ID, After: audit.Fields{"provider": seller.Provider, "sandbox": seller.Sandbox}}
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.DB.RevokeSeller(ctx, sqlc.RevokeSellerParams{SellerID: seller.ID, Sandbox: seller.Sandbox, CollectorID: seller.CollectorID})
		if err != nil {
			return err
		}
		gone := *seller
		gone.Connected = false
		err = o.Events.Save(ctx, &outbox, events.Seller("disconnected", &gone, ""))
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	if err != nil {
		return err
	}
	o.Events.Send(ctx, &outbox)
	return nil
}
