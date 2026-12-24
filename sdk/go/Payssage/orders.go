package payssage

import (
	"context"
	"fmt"
	"net/url"
	"uuid"
)

func orderPath(walletID uuid.UUID, orderID string) string {
	return fmt.Sprintf("/wallets/%s/orders/%s", walletID, url.PathEscape(orderID))
}

// GetOrder finds a payment by your own order ID, the ExternalID of its
// checkout. Use it when a checkout's answer was lost.
func (c *Client) GetOrder(ctx context.Context, walletID uuid.UUID, orderID string) (*Intent, error) {
	return call[Intent](ctx, c, "GET", orderPath(walletID, orderID), nil)
}

func (c *Client) CancelOrder(ctx context.Context, walletID uuid.UUID, orderID string) (*Intent, error) {
	return call[Intent](ctx, c, "POST", orderPath(walletID, orderID)+"/cancel", nil)
}

func (c *Client) RefundOrder(ctx context.Context, walletID uuid.UUID, orderID string, req RefundRequest) (*Refund, error) {
	return call[Refund](ctx, c, "POST", orderPath(walletID, orderID)+"/refunds", req)
}

// CreateRefund gives back some items, an amount, or with neither everything
// left. The same IdempotencyKey again returns the same refund.
func (c *Client) CreateRefund(ctx context.Context, intentID uuid.UUID, req RefundRequest) (*Refund, error) {
	return call[Refund](ctx, c, "POST", fmt.Sprintf("/intents/%s/refunds", intentID), req)
}

func (c *Client) ListRefunds(ctx context.Context, intentID uuid.UUID) ([]Refund, error) {
	out, err := call[list[Refund]](ctx, c, "GET", fmt.Sprintf("/intents/%s/refunds", intentID), nil)
	if err != nil {
		return nil, err
	}
	return out.Items, nil
}

func call[T any](ctx context.Context, c *Client, method, path string, body any) (*T, error) {
	var out T
	err := c.do(ctx, method, path, body, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}
