package client

import (
	"context"

	"github.com/SeventhingsCompany/customer-api-go/models"
)

// CategoriesList returns one page of the categories an object can have. A nil
// opts requests the first page with the API default page size.
func (c *Client) CategoriesList(ctx context.Context, opts *models.PageOptions) (*models.CategoryListResponse, error) {
	p := "categories"
	if qs := opts.Encode(); qs != "" {
		p += "?" + qs
	}
	resp, err := c.Get(ctx, p)
	if err != nil {
		return nil, err
	}
	var result models.CategoryListResponse
	if err := DecodeJSON(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
