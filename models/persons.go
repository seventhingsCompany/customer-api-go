package models

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

// Person represents a person in the seventhings asset-tracking system.
//
// Responses are flat maps of template-defined field keys to values.
type Person struct {
	UUID      string  `json:"person_uuid"`
	ID        int     `json:"id"`
	UserUUID  string  `json:"user_uuid"`
	Email     string  `json:"email"`
	Firstname *string `json:"first_name"`
	Lastname  *string `json:"last_name"`

	Department *string `json:"department"`
	// Picture and Documents are ATTACHMENT field values. They may be
	// returned as null, [], or arrays of file objects depending on
	// whether values are set; left untyped for now.
	Picture   any `json:"picture,omitempty"`
	Documents any `json:"documents,omitempty"`

	UpdatedByUserID *int    `json:"updated_by_user_id"`
	UpdatedAt       *string `json:"updated_at"`
	CreatedAt       *string `json:"created_at"`

	ImportedByUserID              *int    `json:"imported_by_user_id"`
	ImportedWithTemplateID        *int    `json:"imported_with_template_id"`
	ImportedAt                    *string `json:"imported_at"`
	CreatedOnImportWithTemplateID *int    `json:"created_on_import_with_template_id"`

	// Fields holds the complete, untouched field map as returned by the API
	// including instance-defined custom fields that have no typed property
	// above. Person schemas are template-defined and vary per instance, so the
	// typed fields cover only the common columns; read custom values (and the
	// common ones) from Fields using its typed accessors. Populated on decode
	// by every SDK read (PersonGet/PersonGetByID/PersonsList).
	Fields Fields `json:"-"`
}

// UnmarshalJSON decodes a person, populating both the typed convenience fields
// and the full raw Fields map so instance-defined custom fields are never lost.
func (p *Person) UnmarshalJSON(data []byte) error {
	// personAlias avoids recursing into this method while decoding the typed
	// fields. The Fields tag is json:"-", so it is not touched here.
	type personAlias Person
	var typed personAlias
	if err := json.Unmarshal(data, &typed); err != nil {
		return err
	}

	// Capture the complete payload verbatim, including unmapped custom fields.
	var raw Fields
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	typed.Fields = raw
	*p = Person(typed)
	return nil
}

// PersonListResponse is the paginated response for listing persons.
type PersonListResponse struct {
	Items   []Person `json:"items"`
	Page    int      `json:"page"`
	PerPage int      `json:"per_page"`
	SortBy  string   `json:"sort_by"`
	Order   string   `json:"order"`
	Total   int      `json:"total"`
	// Sort is the applied sort. SortBy and Order stay empty: the server does
	// not send them for persons.
	Sort SortMap `json:"sort"`
}

// PersonListOptions configures pagination and sorting for person list requests.
// SortBy is a free-form field key (see field definitions) and defaults to "id";
// Order reuses UserSortOrder. They are sent as sort[field]=ASC, because the
// server ignores sort_by and order on persons.
type PersonListOptions struct {
	Page    *int
	PerPage *int
	SortBy  *string
	Order   *UserSortOrder
	// Filters narrow the list (deep-object filter, e.g. models.Like("email", "@example.com")).
	Filters []FilterEntry
	// QuickSearch searches name and e-mail fields for the given text (e.g. a
	// first and last name together). When set, the server ignores Filters.
	QuickSearch *string
}

// NewPersonListOptions returns an empty *PersonListOptions ready for fluent configuration.
func NewPersonListOptions() *PersonListOptions {
	return &PersonListOptions{}
}

// WithPage sets the page number and returns o for chaining.
func (o *PersonListOptions) WithPage(p int) *PersonListOptions {
	o.Page = &p
	return o
}

// WithPerPage sets the page size and returns o for chaining.
func (o *PersonListOptions) WithPerPage(n int) *PersonListOptions {
	o.PerPage = &n
	return o
}

// WithSort sets the sort field (a person field key) and direction and returns o
// for chaining.
func (o *PersonListOptions) WithSort(fieldKey string, order UserSortOrder) *PersonListOptions {
	o.SortBy = &fieldKey
	o.Order = &order
	return o
}

// Where appends a filter condition and returns o for chaining.
func (o *PersonListOptions) Where(f FilterEntry) *PersonListOptions {
	o.Filters = append(o.Filters, f)
	return o
}

// WithQuickSearch sets the quick-search text and returns o for chaining. The
// server uses it instead of any filter.
func (o *PersonListOptions) WithQuickSearch(q string) *PersonListOptions {
	o.QuickSearch = &q
	return o
}

// Encode builds a query string from the PersonListOptions. A nil receiver returns "".
func (o *PersonListOptions) Encode() string {
	if o == nil {
		return ""
	}

	var parts []string

	if o.Page != nil {
		parts = append(parts, "page="+strconv.Itoa(*o.Page))
	}
	if o.PerPage != nil {
		parts = append(parts, "per_page="+strconv.Itoa(*o.PerPage))
	}
	if o.SortBy != nil || o.Order != nil {
		field, dir := "id", string(SortASC)
		if o.SortBy != nil {
			field = *o.SortBy
		}
		if o.Order != nil {
			dir = strings.ToUpper(string(*o.Order))
		}
		parts = append(parts, "sort["+field+"]="+dir)
	}
	parts = append(parts, encodeFilters(o.Filters)...)
	if o.QuickSearch != nil {
		parts = append(parts, "quick_search="+url.QueryEscape(*o.QuickSearch))
	}

	return strings.Join(parts, "&")
}
