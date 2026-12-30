package models

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestFieldDefinitionNewFields(t *testing.T) {
	var d FieldDefinition
	in := `{"uuid":"u","field_key":"k","field_type":{"name":"MULTI_SELECT","constraints":[{"type":"allowed_values","value":["a","b"]}]},"label":"L","attributes":[],"comment":null,"default_value":["a","b"],"possible_values":null,"is_meta_field":true}`
	if err := json.Unmarshal([]byte(in), &d); err != nil {
		t.Fatal(err)
	}
	if d.FieldType.Name != FieldTypeMultiSelect || string(FieldTypeMultiSelect) != "MULTI_SELECT" || string(FieldTypeCategory) != "CATEGORY" {
		t.Errorf("field type constants wrong: %q", d.FieldType.Name)
	}
	if !d.IsMetaField {
		t.Error("is_meta_field not decoded")
	}
	got, ok := d.DefaultValueStrings()
	if !ok || !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("DefaultValueStrings = %v, %v", got, ok)
	}
	vals, ok := d.FieldType.AllowedValues()
	if !ok || len(vals) != 2 {
		t.Errorf("AllowedValues = %v, %v", vals, ok)
	}
}

func TestDefaultValueStrings(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want []string
		ok   bool
	}{
		{"[]string", []string{"x"}, []string{"x"}, true},
		{"[]any strings", []any{"x", "y"}, []string{"x", "y"}, true},
		{"empty list", []any{}, []string{}, true},
		{"mixed", []any{"x", 1.0}, nil, false},
		{"string", "x", nil, false},
		{"bool", true, nil, false},
		{"nil", nil, nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := FieldDefinition{DefaultValue: tc.in}.DefaultValueStrings()
			if ok != tc.ok || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, %v; want %v, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
	// A string-list default marshals as a JSON array on create.
	b, _ := json.Marshal(CreateFieldDefinition{DefaultValue: []string{"a"}})
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	if !reflect.DeepEqual(m["default_value"], []any{"a"}) {
		t.Errorf("default_value = %v", m["default_value"])
	}
}

func TestRentalCaseNewFields(t *testing.T) {
	var rc RentalCase
	in := `{"uuid":"r","tags":["a"],"notify":true,"references":[{"type":"asset","uuid":"o","name":"n","id":1,"may_open":true}]}`
	if err := json.Unmarshal([]byte(in), &rc); err != nil {
		t.Fatal(err)
	}
	if !rc.Notify || !reflect.DeepEqual(rc.Tags, []string{"a"}) || !rc.References[0].MayOpen {
		t.Errorf("unexpected: %+v", rc)
	}
}

func TestTaskNewFields(t *testing.T) {
	var task Task
	in := `{"uuid":"t","tags":["x","Y"],"created_at":"2026-10-14T09:12:21+00:00","references":[{"type":"asset","uuid":"o","may_open":false}]}`
	if err := json.Unmarshal([]byte(in), &task); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(task.Tags, []string{"x", "Y"}) || task.CreatedAt == "" || task.References[0].MayOpen {
		t.Errorf("unexpected: %+v", task)
	}
}

func TestPageOptionsEncode(t *testing.T) {
	var nilOpts *PageOptions
	if nilOpts.Encode() != "" || (&PageOptions{}).Encode() != "" {
		t.Error("empty options must encode to empty string")
	}
	if got := (&PageOptions{Page: 3, PerPage: 20}).Encode(); got != "page=3&per_page=20" {
		t.Errorf("got %q", got)
	}
}

func TestSortMapUnmarshal(t *testing.T) {
	tests := []struct {
		in      string
		want    SortMap
		wantErr bool
	}{
		{`{"a":"asc"}`, SortMap{"a": "asc"}, false},
		{`{}`, SortMap{}, false},
		{`[]`, SortMap{}, false},
		{`["x"]`, nil, true},
		{`"s"`, nil, true},
	}
	for _, tc := range tests {
		var r TaskListResponse
		err := json.Unmarshal([]byte(`{"sort":`+tc.in+`}`), &r)
		if (err != nil) != tc.wantErr || (!tc.wantErr && !reflect.DeepEqual(r.Sort, tc.want)) {
			t.Errorf("%s: got %#v, %v", tc.in, r.Sort, err)
		}
	}
	var r TaskListResponse
	if err := json.Unmarshal([]byte(`{"sort":null}`), &r); err != nil {
		t.Errorf("null sort: %v", err)
	}
}

func TestListOptionsEncodeDeterministicAndLowercase(t *testing.T) {
	o := NewListOptions().SortBy("b", SortDESC).SortBy("a", SortASC)
	if got := o.Encode(); got != "sort[a]=ASC&sort[b]=DESC" {
		t.Errorf("Encode = %q", got)
	}
	if got := o.EncodeLowercaseSort(); got != "sort[a]=asc&sort[b]=desc" {
		t.Errorf("EncodeLowercaseSort = %q", got)
	}
	var nilOpts *ListOptions
	if nilOpts.EncodeLowercaseSort() != "" {
		t.Error("nil receiver must encode to empty")
	}
}

func TestPersonAndUserOptionsFilters(t *testing.T) {
	p := NewPersonListOptions().Where(In("department", "A", "B")).WithQuickSearch("a b&c")
	if got := p.Encode(); got != "filter[department][in][]=A&filter[department][in][]=B&quick_search=a+b%26c" {
		t.Errorf("person: %q", got)
	}
	u := NewUserListOptions().WithSort(UserSortByFirstname, UserSortOrderAsc).Where(Like("display_name", "x"))
	if got := u.Encode(); got != "sort_by=firstname&order=asc&filter[display_name][like][]=x" {
		t.Errorf("user: %q", got)
	}
}

func TestCreateTaskTagsOmittedWhenEmpty(t *testing.T) {
	b, _ := json.Marshal(CreateTask{Title: "t"})
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	if _, ok := m["tags"]; ok {
		t.Errorf("tags should be omitted: %s", b)
	}
}

func TestUpdateRentalCaseStatus(t *testing.T) {
	keep, _ := json.Marshal(UpdateRentalCase{})
	if strings.Contains(string(keep), "status") {
		t.Errorf("empty status must be omitted: %s", keep)
	}
	set, _ := json.Marshal(UpdateRentalCase{Status: RentalCaseStatusBorrowed})
	if !strings.Contains(string(set), `"status":"borrowed"`) {
		t.Errorf("status missing: %s", set)
	}
}

func TestUpdateTaskAttachmentsAndReferenceStatus(t *testing.T) {
	keep, _ := json.Marshal(UpdateTask{References: []TaskReferenceInput{{Type: "asset", UUID: "o"}}})
	if strings.Contains(string(keep), "attachments") || strings.Contains(string(keep), "status") {
		t.Errorf("unset values must be omitted: %s", keep)
	}
	set, _ := json.Marshal(UpdateTask{
		Attachments: []string{},
		References:  []TaskReferenceInput{{Type: "asset", UUID: "o", Status: "done"}},
	})
	if !strings.Contains(string(set), `"attachments":[]`) || !strings.Contains(string(set), `"status":"done"`) {
		t.Errorf("got %s", set)
	}
	var task Task
	if err := json.Unmarshal([]byte(`{"slug":"TASK-1"}`), &task); err != nil || task.Slug != "TASK-1" {
		t.Errorf("slug=%q err=%v", task.Slug, err)
	}
}

func TestPersonSortAndResponse(t *testing.T) {
	order := UserSortOrderDesc
	if got := (&PersonListOptions{Order: &order}).Encode(); got != "sort[id]=DESC" {
		t.Errorf("got %q", got)
	}
	var resp PersonListResponse
	if err := json.Unmarshal([]byte(`{"items":[],"sort":{"id":"DESC"}}`), &resp); err != nil || resp.Sort["id"] != "DESC" {
		t.Errorf("sort=%v err=%v", resp.Sort, err)
	}
}
