package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/notifications"
	"Informd/models"

	"github.com/TrieOH/ts/kit/jobs"
)

const (
	// redriveAfter is how old a delivery nobody tried must be to be queued
	// again. A younger one may only be waiting its turn.
	redriveAfter = 10 * time.Minute
	// maxAnswer is how much of an app's answer is kept.
	maxAnswer = 2000
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{
		jobs.On("webhook.deliver", o.Deliver, jobs.GiveUp(o.GiveUp)),
		jobs.Daily("webhooks.redrive", o.Redrive),
		jobs.Daily("webhooks.cleanup", o.DeleteOld),
	}
}

func (o *Operations) DeleteOld(ctx context.Context) error { return o.DB.DeleteOldDeliveries(ctx) }

// Redrive queues the deliveries whose job was lost.
func (o *Operations) Redrive(ctx context.Context) error {
	return o.unsent(ctx, nil, time.Now().Add(-redriveAfter))
}

// unsent queues the deliveries nobody tried yet, of one webhook or of all.
func (o *Operations) unsent(ctx context.Context, webhookID *uuid.UUID, before time.Time) error {
	after := uuid.Nil()
	for {
		waiting, err := o.DB.ListUnsentDeliveries(ctx, db.ListUnsentDeliveriesParams{WebhookID: webhookID, CreatedBefore: before, After: after})
		if err != nil || len(waiting) == 0 {
			return err
		}
		for i := range waiting {
			err = o.Events.Queue.WebhookDeliver(ctx, models.WebhookDeliveryJob{DeliveryID: waiting[i].ID})
			if err != nil {
				return err
			}
			after = waiting[i].ID
		}
	}
}

// GiveUp is what happens when the tries of a delivery run out: it failed, and
// the place's admins hear of it.
func (o *Operations) GiveUp(ctx context.Context, args models.WebhookDeliveryJob) error {
	delivery, err := o.DB.GetDelivery(ctx, args.DeliveryID)
	if errors.Is(err, errs.ErrDeliveryNotFound) {
		return nil
	}
	if err != nil || delivery.Status != models.DeliveryPending {
		return err
	}
	webhook, err := o.DB.GetWebhook(ctx, delivery.WebhookID)
	if err != nil {
		return err
	}
	err = o.DB.FailDelivery(ctx, delivery.ID)
	if err != nil {
		return err
	}
	notifications.Queued(ctx, o.Events.Queue.NotificationPlace(ctx, models.PlaceNotice{Place: webhook.Place(),
		Kind: models.NotificationWebhookFailing, ReferenceID: webhook.ID, Occasion: notifications.Today(), Details: models.NotificationDetails{Name: webhook.Name}}))
	return nil
}

// Deliver sends one. An error has the job try again later.
func (o *Operations) Deliver(ctx context.Context, args models.WebhookDeliveryJob) error {
	delivery, err := o.DB.GetDelivery(ctx, args.DeliveryID)
	if errors.Is(err, errs.ErrDeliveryNotFound) {
		return nil // its webhook was deleted
	}
	if err != nil || delivery.Status != models.DeliveryPending {
		return err
	}
	webhook, err := o.DB.GetWebhook(ctx, delivery.WebhookID)
	if errors.Is(err, errs.ErrWebhookNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if webhook.Paused && delivery.EventType != models.EventTest {
		return nil // it waits
	}

	status, answer := o.post(ctx, webhook, delivery)
	result := db.RecordDeliveryParams{ID: delivery.ID, Status: models.DeliveryPending, ResponseBody: &answer}
	if status != 0 {
		result.ResponseStatus = &status
	}
	delivered := status >= 200 && status < 300
	if delivered {
		result.Status = models.DeliveryDelivered
	}
	_, err = o.DB.RecordDelivery(ctx, result)
	if err == nil && !delivered {
		err = fmt.Errorf("the webhook answered with status %d", status)
	}
	return err
}

// post gives what the app answered, or a status of 0 and what went wrong.
func (o *Operations) post(ctx context.Context, webhook *models.Webhook, delivery *models.WebhookDelivery) (int, string) {
	mac := hmac.New(sha256.New, []byte(o.secret(webhook)))
	mac.Write(delivery.Body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhook.URL, bytes.NewReader(delivery.Body))
	if err != nil {
		return 0, err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Informd-Event-Type", delivery.EventType)
	req.Header.Set("X-Informd-Signature", hex.EncodeToString(mac.Sum(nil)))
	res, err := o.Client.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer func() { _ = res.Body.Close() }()
	answer, _ := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	// Postgres takes neither half a letter nor a zero byte.
	return res.StatusCode, strings.ReplaceAll(strings.ToValidUTF8(string(answer), ""), "\x00", "")
}
