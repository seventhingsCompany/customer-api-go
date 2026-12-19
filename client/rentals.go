package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/SeventhingsCompany/customer-api-go/models"
)

// ErrRentalCaseRenterRequired is returned before sending a rental create or
// update without a renter. Although the API description marks renter optional,
// the current server rejects null and fails with HTTP 500 when it is omitted.
var ErrRentalCaseRenterRequired = errors.New("rental case renter is required: provide a renter with type and value; the current API fails when renter is omitted")

// RentalCasesList returns a list of rental cases.
func (c *Client) RentalCasesList(ctx context.Context, opts *models.ListOptions) ([]models.RentalCase, error) {
	p := "rental-management/rental-cases"
	if qs := opts.Encode(); qs != "" {
		p += "?" + qs
	}
	resp, err := c.Get(ctx, p)
	if err != nil {
		return nil, err
	}
	var wrapper struct {
		Items []models.RentalCase `json:"items"`
	}
	if err := DecodeJSON(resp, &wrapper); err != nil {
		return nil, err
	}
	return wrapper.Items, nil
}

// RentalCaseCreate creates a new rental case and returns its UUID.
// A nil Renter returns ErrRentalCaseRenterRequired without sending a request.
//
// The API may skip referenced objects that are not reservable; this method
// discards that information. Use RentalCaseCreateWithResult to learn which
// objects were skipped.
func (c *Client) RentalCaseCreate(ctx context.Context, input models.CreateRentalCase) (string, error) {
	res, err := c.RentalCaseCreateWithResult(ctx, input)
	if err != nil {
		return "", err
	}
	return res.UUID, nil
}

// RentalCaseCreateWithResult creates a new rental case and returns its UUID
// together with the UUIDs of referenced objects the API skipped because they
// are not reservable (the 201 response body may carry skipped_object_uuids).
// A nil Renter returns ErrRentalCaseRenterRequired without sending a request.
func (c *Client) RentalCaseCreateWithResult(ctx context.Context, input models.CreateRentalCase) (*models.RentalCaseCreateResult, error) {
	if input.Renter == nil {
		return nil, ErrRentalCaseRenterRequired
	}
	body, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	resp, err := c.Post(ctx, "rental-management/rental-case", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	uuid, err := locationUUID(resp)
	if err != nil {
		return nil, err
	}
	res := &models.RentalCaseCreateResult{UUID: uuid, SkippedObjectUUIDs: []string{}}
	if len(bytes.TrimSpace(resp.Body)) > 0 {
		// The rental case exists once the 201 arrived, so an unreadable body
		// must not turn the call into an error; the skipped list stays empty.
		if err := json.Unmarshal(resp.Body, res); err != nil || res.SkippedObjectUUIDs == nil {
			res.SkippedObjectUUIDs = []string{}
		}
	}
	return res, nil
}

// RentalCaseGet returns a single rental case by UUID.
func (c *Client) RentalCaseGet(ctx context.Context, uuid string) (*models.RentalCase, error) {
	resp, err := c.Get(ctx, "rental-management/rental-case/"+uuid)
	if err != nil {
		return nil, err
	}
	var result models.RentalCase
	if err := DecodeJSON(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// RentalCaseUpdate replaces a rental case by UUID (PUT, returns 204).
// Send the complete state, not a partial patch: omitted values may be cleared.
// A nil Renter returns ErrRentalCaseRenterRequired without sending a request.
func (c *Client) RentalCaseUpdate(ctx context.Context, uuid string, input models.UpdateRentalCase) error {
	if input.Renter == nil {
		return ErrRentalCaseRenterRequired
	}
	body, err := json.Marshal(input)
	if err != nil {
		return err
	}
	_, err = c.Put(ctx, "rental-management/rental-case/"+uuid, bytes.NewReader(body))
	return err
}

// RentalCaseDelete deletes a rental case by UUID.
func (c *Client) RentalCaseDelete(ctx context.Context, uuid string) error {
	_, err := c.Delete(ctx, "rental-management/rental-case/"+uuid)
	return err
}
