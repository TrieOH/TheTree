package models

import (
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
	Statement   string // what the buyer's card statement shows
	MercadoPago *MercadoPagoExtras
}

// Buyer is who pays. The more a provider knows, the better its fraud check
// can tell a real buyer.
type Buyer struct {
	Name     string        `json:"name"     validate:"max=200"`
	Email    string        `json:"email"    validate:"required,email"`
	Document string        `json:"document" validate:"required,max=20"`
	Phone    string        `json:"phone"    validate:"max=30"`
	Address  *BuyerAddress `json:"address"`
	// CustomerSince is when the buyer signed up in the app.
	CustomerSince *time.Time `json:"customer_since"`
	IP            string     `json:"ip"             validate:"omitempty,ip"`
}

type BuyerAddress struct {
	PostalCode string `json:"postal_code" validate:"max=20"`
	Street     string `json:"street"      validate:"max=200"`
	Number     string `json:"number"      validate:"max=20"`
	District   string `json:"district"    validate:"max=100"`
	City       string `json:"city"        validate:"max=100"`
	State      string `json:"state"       validate:"max=100"`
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
	Token        string `json:"token"        validate:"required,max=200"`
	Brand        string `json:"brand"        validate:"max=50"`
	Installments int    `json:"installments" validate:"min=0,max=48"`
	// ThreeDSecure lets the buyer's bank ask them to confirm the purchase.
	ThreeDSecure bool `json:"three_d_secure"`
	// ReturnURL is where the bank's page sends the buyer back to.
	ReturnURL string `json:"return_url" validate:"omitempty,url"`
}

// MercadoPagoExtras is what only MercadoPago asks for.
type MercadoPagoExtras struct {
	DeviceID string `json:"device_id" validate:"max=500"`
	IssuerID string `json:"issuer_id" validate:"max=50"`
}

// Item is one line of an order. Payssage keeps no catalog: it remembers what
// was in that order.
type Item struct {
	ID uuid.UUID `json:"id"`
	// ItemID is the app's own ID of it. It's a label: it can repeat.
	ItemID           *string `json:"item_id"           validate:"omitempty,max=200"`
	Name             string  `json:"name"              validate:"required,max=200"`
	Quantity         int     `json:"quantity"          validate:"min=1,max=1000000"`
	UnitPriceCents   int64   `json:"unit_price_cents"  validate:"min=0,max=100000000000"`
	RefundedQuantity int     `json:"refunded_quantity"`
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
type Pix struct {
	QRCode       string     `json:"qr_code"`
	QRCodeBase64 string     `json:"qr_code_base64"`
	ExpiresAt    *time.Time `json:"expires_at"`
}

// NextAction is something the buyer has to do before the payment goes on.
type NextAction struct {
	// Type is three_d_secure: show the bank's page at URL, sending Data to it
	// as a form when there is any.
	Type string            `json:"type"`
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
