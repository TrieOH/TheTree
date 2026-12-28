package purchases

import (
	"context"

	"univents/gen/db"
	"univents/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
)

type Deps struct {
	DB    *db.DB
	Email email.Sender
	// Changes tells the open pages.
	Changes database.Publisher
	AppURL  string
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListMyPurchases(ctx context.Context, caller *idx.Identity) ([]models.PurchaseView, error) {
	list, err := o.DB.ListPurchasesByPurchaser(ctx, caller.Sub.ID)
	if err != nil {
		return nil, err
	}
	items, err := Items(ctx, o.DB, list)
	if err != nil {
		return nil, err
	}
	out := make([]models.PurchaseView, 0, len(list))
	for i := range list {
		out = append(out, View(&list[i], items[list[i].ID]))
	}
	return out, nil
}
