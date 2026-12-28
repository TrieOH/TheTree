package purchases

import (
	"context"
	"univents/gen/db"
	"univents/internal/purchasing"
	"univents/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	DB *db.DB
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListMyPurchases(ctx context.Context, caller *idx.Identity) ([]models.PurchaseView, error) {
	list, err := o.DB.ListPurchasesByPurchaser(ctx, caller.Sub.ID)
	if err != nil {
		return nil, err
	}
	items, err := purchasing.Items(ctx, o.DB, list)
	if err != nil {
		return nil, err
	}
	out := make([]models.PurchaseView, 0, len(list))
	for i := range list {
		out = append(out, purchasing.View(&list[i], items[list[i].ID]))
	}
	return out, nil
}
