package models

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// PageOptions configures plain page/per_page pagination for list endpoints that
// support nothing else (categories, object comments). Zero values use the API
// defaults (page 1, per_page 50).
type PageOptions struct {
	Page    int
	PerPage int
}

// Encode builds a query string. A nil receiver returns an empty string.
func (o *PageOptions) Encode() string {
	if o == nil {
		return ""
	}
	q := url.Values{}
	if o.Page != 0 {
		q.Set("page", strconv.Itoa(o.Page))
	}
	if o.PerPage != 0 {
		q.Set("per_page", strconv.Itoa(o.PerPage))
	}
	return q.Encode()
}

// Category is an object category (see Client.CategoriesList).
type Category struct {
	UUID     string `json:"uuid"`
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

// CategoryListResponse is a page of categories. Total counts all categories,
// not only those on this page.
type CategoryListResponse struct {
	Items   []Category `json:"items"`
	Page    int        `json:"page"`
	PerPage int        `json:"per_page"`
	Total   int        `json:"total"`
}

// FileListResponse is a page of files.
type FileListResponse struct {
	Items   []File `json:"items"`
	Page    int    `json:"page"`
	PerPage int    `json:"per_page"`
	Total   int    `json:"total"`
}

// TaskListResponse is a page of tasks. Sort maps each sorted field to its
// direction.
type TaskListResponse struct {
	Items   []Task  `json:"items"`
	Page    int     `json:"page"`
	PerPage int     `json:"per_page"`
	Total   int     `json:"total"`
	Sort    SortMap `json:"sort"`
}

// SortMap maps sorted field names to their direction. The PHP backend encodes
// an empty map as the JSON array [], which SortMap decodes to an empty map.
type SortMap map[string]string

// UnmarshalJSON decodes a JSON object, or an empty/null array, into the map.
func (m *SortMap) UnmarshalJSON(data []byte) error {
	var arr []json.RawMessage
	if err := json.Unmarshal(data, &arr); err == nil {
		if len(arr) != 0 {
			return fmt.Errorf("sort: unexpected non-empty array")
		}
		*m = SortMap{}
		return nil
	}
	var obj map[string]string
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	*m = obj
	return nil
}
