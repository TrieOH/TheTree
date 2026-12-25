package models

import (
	"github.com/TrieOH/ts/kit/values"

	"strings"
	"time"
	"uuid"
)

type PaymentMethod string

const (
	PaymentMethodPix  PaymentMethod = "pix"
	PaymentMethodCard PaymentMethod = "card"
)

// Charge is a payment as an app asks for it, in words no provider owns. It is
// passed on to the provider and never saved or logged: it has the buyer in
// it.
type Charge struct {
	Method      PaymentMethod
	Buyer       Buyer
	Card        *Card
	Items       []Item
	MercadoPago *MercadoPagoExtras
}

// Buyer is who pays. The more a provider knows, the better its fraud check
// can tell a real buyer.
// @ Who pays. Passed on to the provider, never saved.
type Buyer struct {
	// @ Full name.
	Name  string       `json:"name,omitempty" validate:"max=200"  example:"Jane Doe"`
	Email values.Email `json:"email"          validate:"required" example:"buyer@example.com"`
	// @ CPF or CNPJ, with or without punctuation.
	Document string `json:"document" validate:"required,max=20" example:"12345678909"`
	// @ Brazilian phone, with area code.
	Phone   string        `json:"phone,omitempty" validate:"max=30" example:"+5511999998888"`
	Address *BuyerAddress `json:"address"`
	// CustomerSince is when the buyer signed up in the app.
	// @ When the buyer signed up in your app.
	CustomerSince *time.Time `json:"customer_since"`
	// @ The IP the buyer is paying from.
	IP string `json:"ip" validate:"omitempty,ip"`
}

type BuyerAddress struct {
	PostalCode string `json:"postal_code,omitempty" validate:"max=20"`
	Street     string `json:"street,omitempty"      validate:"max=200"`
	Number     string `json:"number,omitempty"      validate:"max=20"`
	District   string `json:"district,omitempty"    validate:"max=100"`
	City       string `json:"city,omitempty"        validate:"max=100"`
	State      string `json:"state,omitempty"       validate:"max=100"`
}

// DocumentType is CPF for a person and CNPJ for a company, or "" for
// anything else.
func (b *Buyer) DocumentType() string {
	switch len(b.DocumentDigits()) {
	case 11:
		return "CPF"
	case 14:
		return "CNPJ"
	}
	return ""
}

func (b *Buyer) DocumentDigits() string { return digits(b.Document) }

// FirstName and LastName split the full name, for providers that want them
// apart.
func (b *Buyer) FirstName() string {
	first, _, _ := strings.Cut(strings.TrimSpace(b.Name), " ")
	return first
}

func (b *Buyer) LastName() string {
	_, last, _ := strings.Cut(strings.TrimSpace(b.Name), " ")
	return last
}

// PhoneParts are a Brazilian phone's area code and number.
func (b *Buyer) PhoneParts() (area, number string) {
	phone := digits(b.Phone)
	if len(phone) > 11 {
		phone = strings.TrimPrefix(phone, "55")
	}
	if len(phone) < 10 {
		return "", phone
	}
	return phone[:2], phone[2:]
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, s)
}

// Card is a one-time token from the provider's own form in the browser.
// Payssage never sees the card.
type Card struct {
	// @ The one-time token from the provider's form. After a refused try, make a new
	// @ one.
	Token string `json:"token" validate:"required,max=200"`
	// @ The card's brand as the provider's form names it, like `visa`. MercadoPago
	// @ needs it, and Stripe ignores it.
	Brand string `json:"brand,omitempty" validate:"max=50"`
	// @ 1 when left out.
	Installments int `json:"installments,omitempty" validate:"min=0,max=48"`
	// ThreeDSecure lets the buyer's bank ask them to confirm the purchase.
	// @ Lets the buyer's bank ask them to confirm. The answer can then carry
	// @ `next_action`.
	ThreeDSecure bool `json:"three_d_secure,omitempty"`
	// ReturnURL is where the bank's page sends the buyer back to.
	// @ Your page for the buyer to come back to from the bank's. Stripe uses it.
	ReturnURL values.URL `json:"return_url" validate:"omitempty"`
}

// MercadoPagoExtras is what only MercadoPago asks for.
// @ What only MercadoPago asks for. Other providers ignore it.
type MercadoPagoExtras struct {
	// @ The device ID its fraud check makes in the browser.
	DeviceID string `json:"device_id,omitempty" validate:"max=500"`
	// @ The card's bank, from its form.
	IssuerID string `json:"issuer_id,omitempty" validate:"max=50"`
}

// Item is one line of an order. Payssage keeps no catalog: it remembers what
// was in that order.
type Item struct {
	// @ Made by Payssage. Refunds name the item by it. Ignored in a checkout.
	ID uuid.UUID `json:"id" validate:"omitempty"`
	// ItemID is the app's own ID of it. It's a label: it can repeat.
	// @ Your own ID of it. A label only.
	ItemID         *string `json:"item_id"          validate:"omitempty,max=200"`
	Name           string  `json:"name"             validate:"required,max=200"`
	Quantity       int     `json:"quantity"         validate:"min=1,max=1000000"`
	UnitPriceCents int64   `json:"unit_price_cents" validate:"min=0,max=100000000000"`
	// @ How many were refunded. Ignored in a checkout.
	RefundedQuantity int `json:"refunded_quantity" validate:"omitempty"`
}

// AddUp reports whether the items cost amountCents together.
func AddUp(items []Item, amountCents int64) bool {
	var total int64
	for _, item := range items {
		total += int64(item.Quantity) * item.UnitPriceCents
	}
	return total == amountCents
}

// Pix is what the buyer needs to pay one.
// @ What the buyer needs to pay a Pix.
type Pix struct {
	// @ The code to copy and paste.
	QRCode string `json:"qr_code"`
	// @ The QR code as a PNG, in base64. Empty when the provider doesn't draw one.
	QRCodeBase64 string     `json:"qr_code_base64"`
	ExpiresAt    *time.Time `json:"expires_at"`
}

// NextAction is something the buyer has to do before the payment goes on.
// @ Something the buyer has to do before the payment goes on.
// @ `three_d_secure` is their bank asking them to confirm: show `url`,
// @ sending `data` to it as a form when there is any.
type NextAction struct {
	// Type is three_d_secure: show the bank's page at URL, sending Data to it
	// as a form when there is any.
	Type string            `json:"type"           validate:"oneof=three_d_secure"`
	URL  string            `json:"url"`
	Data map[string]string `json:"data,omitempty"`
}

const NextActionThreeDSecure = "three_d_secure"

// RefusalStep is what an app can offer a buyer whose card was refused.
type RefusalStep string

const (
	RefusalCheckDetails   RefusalStep = "check_details"
	RefusalTryAnotherCard RefusalStep = "try_another_card"
	RefusalOfferPix       RefusalStep = "offer_pix"
)

// refusalSteps are what to offer, the best first. It isn't the reason: a wrong
// security code was once answered as high risk, so that one starts with
// checking the details too.
func refusalSteps(detail *IntentStatusDetail) []RefusalStep {
	if detail != nil {
		switch *detail {
		case StatusDetailInvalidCard, StatusDetailExpiredCard, StatusDetailInvalidSecurityCode, StatusDetailHighRisk:
			return []RefusalStep{RefusalCheckDetails, RefusalTryAnotherCard, RefusalOfferPix}
		}
	}
	return []RefusalStep{RefusalTryAnotherCard, RefusalOfferPix}
}
