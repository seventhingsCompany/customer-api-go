package client

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/SeventhingsCompany/customer-api-go/models"
)

// recorded is the request seen by a stub server.
type recorded struct {
	Method string
	Path   string
	Query  string
	Body   string
	Header http.Header
}

// stub starts a server answering every request with status, extra headers and
// body, and records the (single) request it receives.
func stub(t *testing.T, status int, headers map[string]string, body string) (*Client, *recorded) {
	t.Helper()
	rec := &recorded{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		rec.Method, rec.Path, rec.Query, rec.Body, rec.Header = r.Method, r.URL.Path, r.URL.RawQuery, string(b), r.Header.Clone()
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	c := newTestClient(t, server)
	c.SetToken("tok")
	return c, rec
}

func wantAPIError(t *testing.T, err error, status int) {
	t.Helper()
	var apiErr *models.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != status {
		t.Fatalf("expected APIError %d, got %v", status, err)
	}
}

func TestCategoriesList(t *testing.T) {
	c, rec := stub(t, 200, nil, `{"items":[{"uuid":"c1","id":3,"name":"Chairs","position":1}],"page":2,"per_page":1,"total":5}`)
	got, err := c.CategoriesList(t.Context(), &models.PageOptions{Page: 2, PerPage: 1})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Method != "GET" || rec.Path != "/customer-api/v1/categories" || rec.Query != "page=2&per_page=1" {
		t.Errorf("unexpected request: %+v", rec)
	}
	want := &models.CategoryListResponse{Items: []models.Category{{UUID: "c1", ID: 3, Name: "Chairs", Position: 1}}, Page: 2, PerPage: 1, Total: 5}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestCategoriesListNilOptionsAndError(t *testing.T) {
	c, rec := stub(t, 200, nil, `{"items":[],"page":1,"per_page":50,"total":0}`)
	if _, err := c.CategoriesList(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if rec.Query != "" {
		t.Errorf("query = %q, want empty", rec.Query)
	}
	c, _ = stub(t, 400, nil, `{"message":"bad"}`)
	_, err := c.CategoriesList(t.Context(), &models.PageOptions{Page: -1})
	wantAPIError(t, err, 400)
}

const commentJSON = `{"uuid":"k1","text":"Drawer jams","written_at":"2026-11-26T10:48:00+00:00","author":{"uuid":"u1","name":null},"resolution":null}`

func TestObjectCommentsList(t *testing.T) {
	resolved := `{"uuid":"k2","text":"Fixed","written_at":"2026-11-26T10:48:00+00:00","author":{"uuid":"u1","name":"Jane"},"resolution":{"at":"2026-11-27T08:12:00+00:00","by":{"uuid":"u2","name":"John"}}}`
	c, rec := stub(t, 200, nil, `{"items":[`+commentJSON+`,`+resolved+`],"page":1,"per_page":50,"total":2}`)
	got, err := c.ObjectCommentsList(t.Context(), "obj 1", &models.PageOptions{PerPage: 50})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Method != "GET" || rec.Path != "/customer-api/v1/object/obj 1/comments" || rec.Query != "per_page=50" {
		t.Errorf("unexpected request: %+v", rec)
	}
	if got.Total != 2 || len(got.Items) != 2 {
		t.Fatalf("unexpected response: %+v", got)
	}
	open, done := got.Items[0], got.Items[1]
	if open.Resolution != nil || open.Author.Name != nil || open.Text != "Drawer jams" {
		t.Errorf("open comment decoded wrong: %+v", open)
	}
	if done.Resolution == nil || done.Resolution.At != "2026-11-27T08:12:00+00:00" || *done.Resolution.By.Name != "John" || *done.Author.Name != "Jane" {
		t.Errorf("resolved comment decoded wrong: %+v", done)
	}
}

func TestObjectCommentsListErrors(t *testing.T) {
	c, _ := stub(t, 404, nil, `{"message":"nf"}`)
	_, err := c.ObjectCommentsList(t.Context(), "x", nil)
	wantAPIError(t, err, 404)
	c, _ = stub(t, 200, nil, `{`)
	if _, err := c.ObjectCommentsList(t.Context(), "x", nil); err == nil {
		t.Fatal("expected decode error")
	}
}

func TestObjectCommentCreate(t *testing.T) {
	t.Run("Location-UUID preferred", func(t *testing.T) {
		c, rec := stub(t, 201, map[string]string{"Location-UUID": "new-uuid", "Location": "/customer-api/v1/object/o1/comments/other"}, "")
		got, err := c.ObjectCommentCreate(t.Context(), "o1", models.ObjectCommentInput{Text: "hello"})
		if err != nil {
			t.Fatal(err)
		}
		if got != "new-uuid" {
			t.Errorf("uuid = %q", got)
		}
		if rec.Method != "POST" || rec.Path != "/customer-api/v1/object/o1/comments" || rec.Body != `{"text":"hello"}` {
			t.Errorf("unexpected request: %+v", rec)
		}
		if rec.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content type = %q", rec.Header.Get("Content-Type"))
		}
	})
	t.Run("Location fallback", func(t *testing.T) {
		c, _ := stub(t, 201, map[string]string{"Location": "/customer-api/v1/object/o1/comments/from-location"}, "")
		got, err := c.ObjectCommentCreate(t.Context(), "o1", models.ObjectCommentInput{Text: "x"})
		if err != nil || got != "from-location" {
			t.Fatalf("got %q, %v", got, err)
		}
	})
	t.Run("missing headers", func(t *testing.T) {
		c, _ := stub(t, 201, nil, "")
		if _, err := c.ObjectCommentCreate(t.Context(), "o1", models.ObjectCommentInput{Text: "x"}); err == nil {
			t.Fatal("expected error for missing Location")
		}
	})
	t.Run("400", func(t *testing.T) {
		c, _ := stub(t, 400, nil, `{"message":"empty"}`)
		_, err := c.ObjectCommentCreate(t.Context(), "o1", models.ObjectCommentInput{})
		wantAPIError(t, err, 400)
	})
}

func TestObjectCommentDeleteResolveReopen(t *testing.T) {
	tests := []struct {
		name   string
		call   func(*Client) error
		method string
		path   string
	}{
		{"delete", func(c *Client) error { return c.ObjectCommentDelete(t.Context(), "o1", "k1") }, "DELETE", "/customer-api/v1/object/o1/comments/k1"},
		{"resolve", func(c *Client) error { return c.ObjectCommentResolve(t.Context(), "o1", "k1") }, "PUT", "/customer-api/v1/object/o1/comments/k1/resolution"},
		{"reopen", func(c *Client) error { return c.ObjectCommentReopen(t.Context(), "o1", "k1") }, "DELETE", "/customer-api/v1/object/o1/comments/k1/resolution"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, rec := stub(t, 204, nil, "")
			if err := tc.call(c); err != nil {
				t.Fatal(err)
			}
			if rec.Method != tc.method || rec.Path != tc.path || rec.Body != "" {
				t.Errorf("unexpected request: %+v", rec)
			}
			c, _ = stub(t, 404, nil, `{"message":"nf"}`)
			wantAPIError(t, tc.call(c), 404)
		})
	}
}

func TestObjectPagedHistory(t *testing.T) {
	c, rec := stub(t, 200, nil, `{"items":[{"type":"asset","occurred_at":"x"}],"page":2,"per_page":1,"has_more":true}`)
	got, err := c.ObjectPagedHistory(t.Context(), "o1", &models.HistoryListOptions{Page: 2, PerPage: 1})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Path != "/customer-api/v1/object/o1/paged-history" || rec.Query != "page=2&per_page=1" {
		t.Errorf("unexpected request: %+v", rec)
	}
	if !got.HasMore || got.Page != 2 || got.PerPage != 1 || len(got.Items) != 1 || got.Items[0]["type"] != "asset" {
		t.Errorf("unexpected response: %+v", got)
	}
	c, _ = stub(t, 400, nil, `{}`)
	_, err = c.ObjectPagedHistory(t.Context(), "o1", &models.HistoryListOptions{PerPage: 999})
	wantAPIError(t, err, 400)
	c, _ = stub(t, 200, nil, `{`)
	if _, err := c.ObjectPagedHistory(t.Context(), "o1", nil); err == nil {
		t.Fatal("expected decode error")
	}
}

func TestTaskListPaged(t *testing.T) {
	body := `{"items":[{"uuid":"t1","title":"T","status":"open","tags":["a","B"],"created_at":"2026-10-14T09:12:21+00:00","references":[{"type":"asset","uuid":"o","name":"n","id":1,"status":"open","may_open":true}]}],"page":1,"per_page":10,"total":1,"sort":{"deadline":"asc"}}`
	c, rec := stub(t, 200, nil, body)
	opts := models.NewListOptions().WithPage(1).WithPerPage(10).
		SortBy("deadline", models.SortASC).SortBy("created_at", models.SortDESC).
		Where(models.In("tags", "Summer festival", "x")).Where(models.Eq("status", "open"))
	got, err := c.TaskListPaged(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Path != "/customer-api/v1/task-management/task-list" {
		t.Errorf("path = %s", rec.Path)
	}
	wantQ := "page=1&per_page=10&sort[created_at]=desc&sort[deadline]=asc" +
		"&filter[tags][in][]=Summer+festival&filter[tags][in][]=x&filter[status][eq]=open"
	if rec.Query != wantQ {
		t.Errorf("query = %q\nwant    %q", rec.Query, wantQ)
	}
	if got.Total != 1 || got.Sort["deadline"] != "asc" || !reflect.DeepEqual(got.Items[0].Tags, []string{"a", "B"}) ||
		got.Items[0].CreatedAt != "2026-10-14T09:12:21+00:00" || !got.Items[0].References[0].MayOpen {
		t.Errorf("unexpected response: %+v", got)
	}
	if opts.Sort["deadline"] != models.SortASC {
		t.Error("caller's options were mutated")
	}
}

func TestTaskListPagedEmptySortArray(t *testing.T) {
	// The PHP backend encodes an empty map as [].
	c, _ := stub(t, 200, nil, `{"items":[],"page":1,"per_page":50,"total":0,"sort":[]}`)
	got, err := c.TaskListPaged(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Sort == nil || len(got.Sort) != 0 {
		t.Errorf("Sort = %#v, want empty map", got.Sort)
	}
}

func TestTaskListPagedNilOptionsAndErrors(t *testing.T) {
	c, rec := stub(t, 200, nil, `{"items":[],"page":1,"per_page":50,"total":0}`)
	if _, err := c.TaskListPaged(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if rec.Query != "" {
		t.Errorf("query = %q", rec.Query)
	}
	c, _ = stub(t, 400, nil, `{"message":"unknown field"}`)
	_, err := c.TaskListPaged(t.Context(), models.NewListOptions().Where(models.Eq("bogus", "1")))
	wantAPIError(t, err, 400)
}

func TestUserListPaged(t *testing.T) {
	body := `{"items":[{"uuid":"u1","id":1,"email":"a@b.c","firstname":"A","lastname":"B","display_name":"A B (a@b.c)"}],"page":1,"per_page":5,"total":1,"sort_by":"lastname","order":"desc"}`
	c, rec := stub(t, 200, nil, body)
	opts := models.NewUserListOptions().WithPage(1).WithPerPage(5).WithSort(models.UserSortByLastname, models.UserSortOrderDesc).
		Where(models.Like("lastname", "Mil")).Where(models.Eq("email", "a@b.c"))
	got, err := c.UserListPaged(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Path != "/customer-api/v1/user-list" {
		t.Errorf("path = %s", rec.Path)
	}
	wantQ := "page=1&per_page=5&sort_by=lastname&order=desc&filter[lastname][like][]=Mil&filter[email][eq]=a%40b.c"
	if rec.Query != wantQ {
		t.Errorf("query = %q\nwant    %q", rec.Query, wantQ)
	}
	if got.SortBy != "lastname" || got.Order != "desc" || got.Total != 1 || got.Items[0].Email != "a@b.c" {
		t.Errorf("unexpected response: %+v", got)
	}
	c, _ = stub(t, 400, nil, `{}`)
	_, err = c.UserListPaged(t.Context(), nil)
	wantAPIError(t, err, 400)
}

func TestFilesListPaged(t *testing.T) {
	c, rec := stub(t, 200, nil, `{"items":[{"uuid":"f1","name":"a.pdf","type":"application/pdf","size":1}],"page":2,"per_page":1,"total":4,"sort":[]}`)
	opts := models.NewListOptions().WithPage(2).WithPerPage(1).SortBy("name", models.SortASC).
		Where(models.Eq("type", "application/pdf")).Where(models.Like("name", "inv"))
	got, err := c.FilesListPaged(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	wantQ := "page=2&per_page=1&filter[type][eq]=application%2Fpdf&filter[name][like][]=inv"
	if rec.Path != "/customer-api/v1/files" || rec.Query != wantQ {
		t.Errorf("unexpected request: %s ? %s", rec.Path, rec.Query)
	}
	if got.Total != 4 || got.Page != 2 || got.Items[0].UUID != "f1" {
		t.Errorf("unexpected response: %+v", got)
	}
	if len(opts.Sort) != 1 {
		t.Error("caller's options were mutated")
	}
	c, _ = stub(t, 400, nil, `{}`)
	_, err = c.FilesListPaged(t.Context(), nil)
	wantAPIError(t, err, 400)
}

func TestPersonsListFilterAndQuickSearch(t *testing.T) {
	c, rec := stub(t, 200, nil, `{"items":[],"page":1,"per_page":50,"total":0}`)
	opts := models.NewPersonListOptions().WithPage(1).Where(models.Like("email", "@x.de")).WithQuickSearch("Max Miller")
	if _, err := c.PersonsList(t.Context(), opts); err != nil {
		t.Fatal(err)
	}
	want := "page=1&filter[email][like][]=%40x.de&quick_search=Max+Miller"
	if rec.Path != "/customer-api/v1/persons" || rec.Query != want {
		t.Errorf("unexpected request: %s ? %s", rec.Path, rec.Query)
	}
	// Count shares the options type.
	c, rec = stub(t, 200, nil, `{"count":3}`)
	n, err := c.PersonsCount(t.Context(), models.NewPersonListOptions().WithQuickSearch("a"))
	if err != nil || n != 3 || rec.Query != "quick_search=a" {
		t.Errorf("count = %d, %v, query %q", n, err, rec.Query)
	}
	c, _ = stub(t, 400, nil, `{}`)
	_, err = c.PersonsList(t.Context(), opts)
	wantAPIError(t, err, 400)
}

func rentalInput() models.CreateRentalCase {
	return models.CreateRentalCase{
		Title:      "R",
		Renter:     &models.RentalCaseRenter{Type: models.RenterTypePlain, Value: "me"},
		References: []models.RentalCaseReferenceInput{{Type: models.RentalCaseReferenceTypeAsset, UUID: "o1"}},
	}
}

func TestRentalCaseCreateWithResult(t *testing.T) {
	t.Run("skipped objects", func(t *testing.T) {
		c, rec := stub(t, 201, map[string]string{"Location-UUID": "rc1", "Content-Type": "application/json"}, `{"skipped_object_uuids":["o2","o3"]}`)
		in := rentalInput()
		notify := true
		in.Tags = []string{"x", "y"}
		in.Notify = &notify
		got, err := c.RentalCaseCreateWithResult(t.Context(), in)
		if err != nil {
			t.Fatal(err)
		}
		if got.UUID != "rc1" || !reflect.DeepEqual(got.SkippedObjectUUIDs, []string{"o2", "o3"}) {
			t.Errorf("unexpected result: %+v", got)
		}
		var sent map[string]any
		if err := json.Unmarshal([]byte(rec.Body), &sent); err != nil {
			t.Fatal(err)
		}
		if sent["notify"] != true || !reflect.DeepEqual(sent["tags"], []any{"x", "y"}) {
			t.Errorf("tags/notify not sent: %s", rec.Body)
		}
	})
	t.Run("empty body", func(t *testing.T) {
		c, rec := stub(t, 201, map[string]string{"Location": "/customer-api/v1/rental-management/rental-case/rc2"}, "")
		got, err := c.RentalCaseCreateWithResult(t.Context(), rentalInput())
		if err != nil {
			t.Fatal(err)
		}
		if got.UUID != "rc2" || got.SkippedObjectUUIDs == nil || len(got.SkippedObjectUUIDs) != 0 {
			t.Errorf("unexpected result: %+v", got)
		}
		var sent map[string]any
		_ = json.Unmarshal([]byte(rec.Body), &sent)
		if _, ok := sent["tags"]; ok {
			t.Errorf("tags should be omitted when empty: %s", rec.Body)
		}
		if _, ok := sent["notify"]; ok {
			t.Errorf("notify should be omitted when nil: %s", rec.Body)
		}
	})
	t.Run("unreadable body keeps uuid", func(t *testing.T) {
		c, _ := stub(t, 201, map[string]string{"Location-UUID": "rc3"}, "not json")
		got, err := c.RentalCaseCreateWithResult(t.Context(), rentalInput())
		if err != nil || got.UUID != "rc3" || len(got.SkippedObjectUUIDs) != 0 {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	t.Run("null skipped", func(t *testing.T) {
		c, _ := stub(t, 201, map[string]string{"Location-UUID": "rc4"}, `{"skipped_object_uuids":null}`)
		got, err := c.RentalCaseCreateWithResult(t.Context(), rentalInput())
		if err != nil || got.SkippedObjectUUIDs == nil {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	t.Run("renter required", func(t *testing.T) {
		c, rec := stub(t, 201, nil, "")
		in := rentalInput()
		in.Renter = nil
		if _, err := c.RentalCaseCreateWithResult(t.Context(), in); !errors.Is(err, ErrRentalCaseRenterRequired) {
			t.Fatalf("err = %v", err)
		}
		if rec.Method != "" {
			t.Error("request should not be sent")
		}
	})
	t.Run("api error", func(t *testing.T) {
		c, _ := stub(t, 422, nil, `{}`)
		_, err := c.RentalCaseCreateWithResult(t.Context(), rentalInput())
		wantAPIError(t, err, 422)
	})
	t.Run("RentalCaseCreate unchanged", func(t *testing.T) {
		c, _ := stub(t, 201, map[string]string{"Location-UUID": "rc5"}, `{"skipped_object_uuids":["o2"]}`)
		got, err := c.RentalCaseCreate(t.Context(), rentalInput())
		if err != nil || got != "rc5" {
			t.Fatalf("got %q, %v", got, err)
		}
	})
}

func TestTaskTagsRoundTrip(t *testing.T) {
	c, rec := stub(t, 201, map[string]string{"Location": "/x/t1"}, "")
	if _, err := c.TaskCreate(t.Context(), models.CreateTask{Title: "T", Tags: []string{"a"}}); err != nil {
		t.Fatal(err)
	}
	var sent map[string]any
	_ = json.Unmarshal([]byte(rec.Body), &sent)
	if !reflect.DeepEqual(sent["tags"], []any{"a"}) {
		t.Errorf("create tags: %s", rec.Body)
	}
	c, rec = stub(t, 204, nil, "")
	if err := c.TaskUpdate(t.Context(), "t1", models.UpdateTask{Title: "T"}); err != nil {
		t.Fatal(err)
	}
	sent = nil
	_ = json.Unmarshal([]byte(rec.Body), &sent)
	if _, ok := sent["tags"]; ok {
		t.Errorf("nil update tags should be omitted: %s", rec.Body)
	}
	if err := c.TaskUpdate(t.Context(), "t1", models.UpdateTask{Title: "T", Tags: []string{}}); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal([]byte(rec.Body), &sent)
	if v, ok := sent["tags"].([]any); !ok || len(v) != 0 {
		t.Errorf("empty update tags should be []: %s", rec.Body)
	}
}

func TestDeprecatedEndpointsStillWork(t *testing.T) {
	c, rec := stub(t, 200, nil, `{"items":[],"page":1,"per_page":50,"total":0}`)
	if _, err := c.ObjectHistory(t.Context(), "o1", nil); err != nil || rec.Path != "/customer-api/v1/object/o1/history" {
		t.Errorf("ObjectHistory: %v %s", err, rec.Path)
	}
	if _, err := c.UsersList(t.Context(), nil); err != nil || rec.Path != "/customer-api/v1/users" {
		t.Errorf("UsersList: %v %s", err, rec.Path)
	}
	c, rec = stub(t, 200, nil, `[]`)
	if _, err := c.TasksList(t.Context(), nil); err != nil || rec.Path != "/customer-api/v1/task-management/tasks" {
		t.Errorf("TasksList: %v %s", err, rec.Path)
	}
}

func TestFilesListDecodesNewShape(t *testing.T) {
	c, rec := stub(t, 200, nil, `{"items":[{"uuid":"f1"}],"page":1,"per_page":50,"total":184,"sort":[]}`)
	files, err := c.FilesList(t.Context())
	if err != nil || len(files) != 1 || rec.Query != "" {
		t.Fatalf("files=%v err=%v query=%q", files, err, rec.Query)
	}
}

func TestUsersAllUsesUserList(t *testing.T) {
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	defer server.Close()
	for _, err := range newTestClient(t, server).UsersAll(t.Context(), nil) {
		t.Fatal(err)
	}
	if path != "/customer-api/v1/user-list" {
		t.Errorf("path=%s", path)
	}
}
