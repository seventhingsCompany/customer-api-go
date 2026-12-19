package client

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"

	"github.com/SeventhingsCompany/customer-api-go/models"
)

func objectCommentsPath(objectUUID string) string {
	return "object/" + url.PathEscape(objectUUID) + "/comments"
}

func objectCommentPath(objectUUID, commentUUID string) string {
	return objectCommentsPath(objectUUID) + "/" + url.PathEscape(commentUUID)
}

// ObjectCommentsList returns one page of the comments on an object. A nil opts
// requests the first page with the API default page size.
func (c *Client) ObjectCommentsList(ctx context.Context, objectUUID string, opts *models.PageOptions) (*models.ObjectCommentListResponse, error) {
	p := objectCommentsPath(objectUUID)
	if qs := opts.Encode(); qs != "" {
		p += "?" + qs
	}
	resp, err := c.Get(ctx, p)
	if err != nil {
		return nil, err
	}
	var result models.ObjectCommentListResponse
	if err := DecodeJSON(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ObjectCommentCreate writes a comment on an object and returns the new
// comment's UUID (Location-UUID header of the 201 response). The text must not
// be empty.
func (c *Client) ObjectCommentCreate(ctx context.Context, objectUUID string, input models.ObjectCommentInput) (string, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	resp, err := c.Post(ctx, objectCommentsPath(objectUUID), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	return locationUUID(resp)
}

// ObjectCommentDelete deletes a comment on an object.
func (c *Client) ObjectCommentDelete(ctx context.Context, objectUUID, commentUUID string) error {
	_, err := c.Delete(ctx, objectCommentPath(objectUUID, commentUUID))
	return err
}

// ObjectCommentResolve marks a comment as resolved (PUT .../resolution).
func (c *Client) ObjectCommentResolve(ctx context.Context, objectUUID, commentUUID string) error {
	_, err := c.Put(ctx, objectCommentPath(objectUUID, commentUUID)+"/resolution", nil)
	return err
}

// ObjectCommentReopen reopens a resolved comment (DELETE .../resolution).
func (c *Client) ObjectCommentReopen(ctx context.Context, objectUUID, commentUUID string) error {
	_, err := c.Delete(ctx, objectCommentPath(objectUUID, commentUUID)+"/resolution")
	return err
}
