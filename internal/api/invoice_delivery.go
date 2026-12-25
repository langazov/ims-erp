package api

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/einvoice"
	"github.com/ims-erp/system/internal/httpapi"
	apperr "github.com/ims-erp/system/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
)

const (
	maxDeliveryAttempts = 10
	maxDeliveryWait     = time.Hour
	deliveryLease       = 5 * time.Minute // longer than a request to the provider can take
)

// queueDelivery marks an issued invoice to be sent by SendInvoices. Clients without an
// electronic address get their invoice in the usual way.
func (a *API) queueDelivery(i *domain.Invoice) {
	if a.provider != nil && i.CanDeliver() {
		i.Delivery = &domain.Delivery{Status: domain.DeliveryQueued, NextAttempt: now()}
	}
}

// deliverInvoice queues an invoice again, or one that was issued before a provider was set up.
func (a *API) deliverInvoice(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	if a.provider == nil {
		return nil, apperr.Conflict("no e-invoice provider is set up")
	}
	invoice, err := mutate(r.Context(), a.invoices, r.TenantID(), id, invoiceVersion, func(i *domain.Invoice) error {
		if i.Delivery != nil && i.Delivery.Status != domain.DeliveryFailed {
			return apperr.Conflict("this e-invoice is already %s", i.Delivery.Status)
		}
		if !i.CanDeliver() {
			return apperr.Conflict("the invoice must have been sent with the Peppol addresses of both sides and a buyer reference or purchase order")
		}
		a.queueDelivery(i)
		return nil
	})
	if err != nil {
		return nil, err
	}
	a.record(r, "invoice", "queued_for_delivery", invoice.ID, invoice.InvoiceNumber)
	return a.invoiceView(r.Context(), invoice)
}

// SendInvoices hands queued invoices to the e-invoice provider. It runs in the background.
func (a *API) SendInvoices(ctx context.Context) error {
	if a.provider == nil {
		return nil
	}
	due := bson.M{"delivery.status": domain.DeliveryQueued, "delivery.nextAttempt": bson.M{"$lte": now()}}
	invoices, err := a.invoices.FindInAllTenants(ctx, due, 50)
	if err != nil {
		return err
	}
	for _, invoice := range invoices {
		// Take it, so that another copy of the service does not send it as well
		taken, err := a.invoices.UpdateWhere(ctx, invoice.TenantID.String(), merge(due, bson.M{"_id": invoice.ID}),
			bson.M{"$set": bson.M{"delivery.nextAttempt": now().Add(deliveryLease)}, "$inc": bson.M{"delivery.attempts": 1, "version": 1}})
		if apperr.Is(err, apperr.CodeConflict) {
			continue
		}
		if err == nil {
			err = a.sendInvoice(ctx, taken)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *API) sendInvoice(ctx context.Context, i *domain.Invoice) error {
	var providerID string
	data, err := einvoice.UBL(i)
	if err != nil {
		err = &einvoice.RefusedError{Reason: err.Error()}
	} else {
		providerID, err = a.provider.Send(ctx, einvoice.Message{ID: i.ID.String(), Number: i.InvoiceNumber,
			Sender: i.Seller.ElectronicAddress, Receiver: i.Buyer.ElectronicAddress, Document: data})
	}
	if ctx.Err() != nil { // the service stops; the invoice is taken up again after the lease
		return ctx.Err()
	}
	result := bson.M{}
	action, detail := "", ""
	var refused *einvoice.RefusedError
	switch at := now(); {
	case err == nil:
		result = bson.M{"delivery.status": domain.DeliverySent, "delivery.providerId": providerID, "delivery.error": "", "delivery.sentAt": at}
		action, detail = "delivered", "to "+i.Buyer.ElectronicAddress
	case errors.As(err, &refused) || i.Delivery.Attempts >= maxDeliveryAttempts:
		result = bson.M{"delivery.status": domain.DeliveryFailed, "delivery.error": err.Error()}
		action, detail = "delivery_failed", err.Error()
	default:
		wait := min(time.Minute<<(i.Delivery.Attempts-1), maxDeliveryWait)
		result = bson.M{"delivery.nextAttempt": at.Add(wait), "delivery.error": err.Error()}
	}
	if err != nil {
		a.log.New(ctx).Error("Failed to deliver an invoice", "invoice", i.ID.String(), "attempt", i.Delivery.Attempts, "error", err)
	}
	if _, err := a.invoices.UpdateWhere(ctx, i.TenantID.String(), bson.M{"_id": i.ID}, bson.M{"$set": result, "$inc": bson.M{"version": 1}}); err != nil {
		return err
	}
	if action != "" {
		a.recordAs(ctx, i.TenantID, uuid.Nil, providerName, "invoice", action, i.ID, i.InvoiceNumber, detail)
	}
	return nil
}
