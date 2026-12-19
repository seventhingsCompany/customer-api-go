//go:build integration

package seventhings_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/SeventhingsCompany/customer-api-go/client"
	"github.com/SeventhingsCompany/customer-api-go/models"
)

// skipIfNotDeployed skips the test when the instance does not serve an
// endpoint introduced in API v0.21728 (404), or rejects a v0.21728 request
// property as an unknown one (400 "additional properties"). Any other error
// fails the test.
func skipIfNotDeployed(t *testing.T, err error, what string) {
	t.Helper()
	if err == nil {
		return
	}
	var apiErr *models.APIError
	if errors.As(err, &apiErr) {
		if apiErr.StatusCode == 404 {
			t.Skipf("%s: not deployed on this instance (404): the instance predates API v0.21728", what)
		}
		if apiErr.StatusCode == 400 && strings.Contains(apiErr.Body, "additional properties") {
			t.Skipf("%s: instance predates API v0.21728 (%s)", what, apiErr.Body)
		}
	}
	t.Fatalf("%s: %v", what, err)
}

func v21728TempObject(t *testing.T, c *client.Client, prefix string) string {
	t.Helper()
	uuid, err := c.ObjectCreate(t.Context(), map[string]any{
		"inventory_name": prefix + "-" + uniqueSuffix(),
		"barcode":        "INT-" + strings.ToUpper(prefix) + "-" + uniqueSuffix(),
	})
	if err != nil {
		t.Fatalf("ObjectCreate: %v", err)
	}
	t.Cleanup(func() { _ = c.ObjectDelete(context.Background(), uuid) })
	return uuid
}

func v21728FirstUserUUID(t *testing.T, c *client.Client) string {
	t.Helper()
	perPage := 1
	users, err := c.UsersList(t.Context(), &models.UserListOptions{PerPage: &perPage}) //nolint:staticcheck // deprecated but available on every server
	if err != nil || len(users.Items) == 0 {
		t.Fatalf("UsersList: %v (items=%v)", err, users)
	}
	return users.Items[0].UUID
}

func TestIntegrationCategoriesList(t *testing.T) {
	c := integrationClient(t)
	resp, err := c.CategoriesList(t.Context(), &models.PageOptions{Page: 1, PerPage: 2})
	skipIfNotDeployed(t, err, "CategoriesList")
	if resp.Page != 1 || resp.PerPage != 2 || resp.Total < len(resp.Items) || len(resp.Items) > 2 {
		t.Fatalf("invalid page: %+v", resp)
	}
	for _, cat := range resp.Items {
		if cat.UUID == "" || cat.Name == "" {
			t.Errorf("incomplete category: %+v", cat)
		}
	}
}

func TestIntegrationObjectComments(t *testing.T) {
	c := integrationClient(t)
	ctx := t.Context()
	obj := v21728TempObject(t, c, "comment")

	empty, err := c.ObjectCommentsList(ctx, obj, nil)
	skipIfNotDeployed(t, err, "ObjectCommentsList")
	if empty.Total != 0 || len(empty.Items) != 0 {
		t.Fatalf("new object should have no comments: %+v", empty)
	}

	uuid, err := c.ObjectCommentCreate(ctx, obj, models.ObjectCommentInput{Text: "sdk integration comment"})
	if err != nil {
		t.Fatalf("ObjectCommentCreate: %v", err)
	}
	t.Cleanup(func() { _ = c.ObjectCommentDelete(context.Background(), obj, uuid) })

	find := func() *models.ObjectComment {
		t.Helper()
		resp, err := c.ObjectCommentsList(ctx, obj, &models.PageOptions{Page: 1, PerPage: 10})
		if err != nil {
			t.Fatalf("ObjectCommentsList: %v", err)
		}
		for i := range resp.Items {
			if resp.Items[i].UUID == uuid {
				return &resp.Items[i]
			}
		}
		return nil
	}

	got := find()
	if got == nil || got.Text != "sdk integration comment" || got.Resolution != nil || got.Author.UUID == "" || got.WrittenAt == "" {
		t.Fatalf("created comment not listed as open: %+v", got)
	}

	if err := c.ObjectCommentResolve(ctx, obj, uuid); err != nil {
		t.Fatalf("ObjectCommentResolve: %v", err)
	}
	if got = find(); got == nil || got.Resolution == nil || got.Resolution.At == "" || got.Resolution.By.UUID == "" {
		t.Fatalf("comment should be resolved: %+v", got)
	}

	if err := c.ObjectCommentReopen(ctx, obj, uuid); err != nil {
		t.Fatalf("ObjectCommentReopen: %v", err)
	}
	if got = find(); got == nil || got.Resolution != nil {
		t.Fatalf("comment should be open again: %+v", got)
	}

	if err := c.ObjectCommentDelete(ctx, obj, uuid); err != nil {
		t.Fatalf("ObjectCommentDelete: %v", err)
	}
	if find() != nil {
		t.Error("comment still listed after delete")
	}
	if err := c.ObjectCommentDelete(ctx, obj, uuid); !models.IsNotFound(err) {
		t.Errorf("second delete: want 404, got %v", err)
	}

	_, err = c.ObjectCommentCreate(ctx, obj, models.ObjectCommentInput{Text: ""})
	var apiErr *models.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 400 {
		t.Errorf("empty text: want 400, got %v", err)
	}
}

func TestIntegrationObjectPagedHistory(t *testing.T) {
	c := integrationClient(t)
	ctx := t.Context()
	obj := v21728TempObject(t, c, "phist")
	for i := 0; i < 2; i++ {
		if err := c.ObjectPatch(ctx, obj, map[string]any{"inventory_name": "phist-renamed-" + uniqueSuffix()}); err != nil {
			t.Fatal(err)
		}
	}

	first, err := c.ObjectPagedHistory(ctx, obj, &models.HistoryListOptions{Page: 1, PerPage: 1})
	skipIfNotDeployed(t, err, "ObjectPagedHistory")
	if first.Page != 1 || first.PerPage != 1 || len(first.Items) != 1 || !first.HasMore {
		t.Fatalf("invalid first page: %+v", first)
	}
	both, err := c.ObjectPagedHistory(ctx, obj, &models.HistoryListOptions{Page: 1, PerPage: 2})
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.ObjectPagedHistory(ctx, obj, &models.HistoryListOptions{Page: 2, PerPage: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(both.Items) != 2 || len(second.Items) != 1 || second.Page != 2 {
		t.Fatalf("unexpected pages: both=%d second=%+v", len(both.Items), second)
	}
	if both.Items[0]["type"] != first.Items[0]["type"] || both.Items[1]["type"] != second.Items[0]["type"] {
		t.Error("page contents do not match the two-entry page")
	}
}

func TestIntegrationTaskListPaged(t *testing.T) {
	c := integrationClient(t)
	ctx := t.Context()
	ref := v21728TempObject(t, c, "tlref")
	user := v21728FirstUserUUID(t, c)
	suffix := uniqueSuffix()
	deadline := "2099-12-31"

	tag := "sdk-tag-" + suffix
	uuid, err := c.TaskCreate(ctx, models.CreateTask{
		Title:      "sdk-tasklist-" + suffix,
		Deadline:   &deadline,
		Assignees:  []string{user},
		References: []models.TaskReferenceInput{{Type: models.TaskReferenceTypeAsset, UUID: ref}},
		Reminders:  []models.TimeInterval{},
		Tags:       []string{tag, strings.ToUpper(tag)},
	})
	skipIfNotDeployed(t, err, "TaskCreate with tags")
	t.Cleanup(func() { _ = c.TaskDelete(context.Background(), uuid) })

	task, err := c.TaskGet(ctx, uuid)
	if err != nil {
		t.Fatal(err)
	}
	if len(task.Tags) != 1 || !strings.EqualFold(task.Tags[0], tag) {
		t.Errorf("tags should be deduplicated case-insensitively: %v", task.Tags)
	}

	list, err := c.TaskListPaged(ctx, models.NewListOptions().WithPage(1).WithPerPage(5).
		SortBy("deadline", models.SortDESC).Where(models.In("tags", strings.ToUpper(tag))))
	skipIfNotDeployed(t, err, "TaskListPaged")
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].UUID != uuid || list.Page != 1 || list.PerPage != 5 {
		t.Fatalf("tag filter should match exactly the new task: %+v", list)
	}
	if !strings.EqualFold(list.Sort["deadline"], "desc") || list.Items[0].CreatedAt == "" || !list.Items[0].References[0].MayOpen {
		t.Errorf("unexpected sort/created_at/may_open: sort=%v item=%+v", list.Sort, list.Items[0])
	}

	byTitle, err := c.TaskListPaged(ctx, models.NewListOptions().Where(models.Like("title", "sdk-tasklist-"+suffix)).Where(models.Eq("status", "open")))
	if err != nil || byTitle.Total != 1 {
		t.Fatalf("title filter: total=%v err=%v", byTitle, err)
	}

	// Update tags: replacing them works.
	if err := c.TaskUpdate(ctx, uuid, models.UpdateTask{
		Title: task.Title, Deadline: task.Deadline, Assignees: task.Assignees,
		References: []models.TaskReferenceInput{{Type: models.TaskReferenceTypeAsset, UUID: ref}},
		Reminders:  []models.TimeInterval{}, Tags: []string{"other-" + suffix},
	}); err != nil {
		t.Fatalf("TaskUpdate tags: %v", err)
	}
	if task, err = c.TaskGet(ctx, uuid); err != nil || !slices.Equal(task.Tags, []string{"other-" + suffix}) {
		t.Fatalf("tags after update: %v, %v", task, err)
	}
	// nil tags are omitted and keep the stored tags; [] clears them.
	if err := c.TaskUpdate(ctx, uuid, models.UpdateTask{
		Title: task.Title, Deadline: task.Deadline, Assignees: task.Assignees,
		References: []models.TaskReferenceInput{{Type: models.TaskReferenceTypeAsset, UUID: ref}},
		Reminders:  []models.TimeInterval{},
	}); err != nil {
		t.Fatalf("TaskUpdate without tags: %v", err)
	}
	if task, err = c.TaskGet(ctx, uuid); err != nil || !slices.Equal(task.Tags, []string{"other-" + suffix}) {
		t.Fatalf("nil tags must keep the stored tags: %v, %v", task, err)
	}
	if err := c.TaskUpdate(ctx, uuid, models.UpdateTask{
		Title: task.Title, Deadline: task.Deadline, Assignees: task.Assignees,
		References: []models.TaskReferenceInput{{Type: models.TaskReferenceTypeAsset, UUID: ref}},
		Reminders:  []models.TimeInterval{}, Tags: []string{},
	}); err != nil {
		t.Fatalf("TaskUpdate clearing tags: %v", err)
	}
	if task, err = c.TaskGet(ctx, uuid); err != nil || len(task.Tags) != 0 {
		t.Fatalf("[] must clear tags: %v, %v", task, err)
	}

	_, err = c.TaskListPaged(ctx, models.NewListOptions().Where(models.Eq("bogus", "1")))
	var apiErr *models.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 400 {
		t.Errorf("unknown filter field: want 400, got %v", err)
	}
}

func TestIntegrationUserListPaged(t *testing.T) {
	c := integrationClient(t)
	ctx := t.Context()
	all, err := c.UserListPaged(ctx, models.NewUserListOptions().WithPage(1).WithPerPage(2).WithSort(models.UserSortByEmail, models.UserSortOrderDesc))
	skipIfNotDeployed(t, err, "UserListPaged")
	if all.Page != 1 || all.PerPage != 2 || all.SortBy != "email" || all.Order != "desc" || all.Total < len(all.Items) || len(all.Items) == 0 {
		t.Fatalf("invalid page: %+v", all)
	}
	for i := 1; i < len(all.Items); i++ {
		if all.Items[i-1].Email < all.Items[i].Email {
			t.Errorf("not sorted by email desc: %q before %q", all.Items[i-1].Email, all.Items[i].Email)
		}
	}
	want := all.Items[0]
	got, err := c.UserListPaged(ctx, models.NewUserListOptions().Where(models.Eq("email", want.Email)))
	if err != nil || got.Total != 1 || got.Items[0].UUID != want.UUID {
		t.Fatalf("email filter: %+v, %v", got, err)
	}
	like, err := c.UserListPaged(ctx, models.NewUserListOptions().Where(models.Like("email", want.Email[:3])))
	if err != nil || like.Total < 1 {
		t.Fatalf("like filter: %+v, %v", like, err)
	}
	_, err = c.UserListPaged(ctx, models.NewUserListOptions().Where(models.Eq("bogus", "1")))
	var apiErr *models.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 400 {
		t.Errorf("unknown filter field: want 400, got %v", err)
	}
}

func TestIntegrationFilesListPaged(t *testing.T) {
	c := integrationClient(t)
	ctx := t.Context()
	name := "sdk-files-paged-" + uniqueSuffix() + ".txt"
	uuid, err := c.FileUpload(ctx, name, strings.NewReader("files paged integration"))
	if err != nil {
		t.Fatal(err) // files cannot be deleted through the API; they remain on the test instance
	}

	first, err := c.FilesListPaged(ctx, models.NewListOptions().WithPage(1).WithPerPage(2))
	if err != nil {
		t.Fatal(err)
	}
	if first.Page != 1 || first.PerPage != 2 || len(first.Items) != 2 || first.Total < 3 {
		t.Fatalf("invalid first page: page=%d per_page=%d items=%d total=%d", first.Page, first.PerPage, len(first.Items), first.Total)
	}
	second, err := c.FilesListPaged(ctx, models.NewListOptions().WithPage(2).WithPerPage(2))
	if err != nil {
		t.Fatal(err)
	}
	if second.Page != 2 || len(second.Items) == 0 || second.Items[0].UUID == first.Items[0].UUID {
		t.Errorf("second page must differ from the first: %+v", second)
	}

	byName, err := c.FilesListPaged(ctx, models.NewListOptions().Where(models.Eq("name", name)))
	if err != nil || byName.Total != 1 || len(byName.Items) != 1 || byName.Items[0].UUID != uuid {
		t.Fatalf("name filter: %+v, %v", byName, err)
	}
	byLike, err := c.FilesListPaged(ctx, models.NewListOptions().Where(models.Like("name", "sdk-files-paged-")))
	if err != nil || byLike.Total < 1 {
		t.Fatalf("like filter: %+v, %v", byLike, err)
	}
	byType, err := c.FilesListPaged(ctx, models.NewListOptions().WithPerPage(50).Where(models.Eq("type", "text/plain")))
	if err != nil || byType.Total < 1 {
		t.Fatalf("type filter: %+v, %v", byType, err)
	}
	for _, f := range byType.Items {
		if f.Type != "text/plain" {
			t.Errorf("type filter returned %q", f.Type)
		}
	}

	// The unpaged helper is no longer capped at 20 and honours the page size.
	files, err := c.FilesList(ctx)
	if err != nil || len(files) == 0 {
		t.Fatalf("FilesList: %d, %v", len(files), err)
	}
	t.Logf("FilesList returned %d files (total %d)", len(files), first.Total)
}

func TestIntegrationPersonsFilterAndQuickSearch(t *testing.T) {
	c := integrationClient(t)
	ctx := t.Context()
	perPage := 5
	base, err := c.PersonsList(ctx, &models.PersonListOptions{PerPage: &perPage})
	if err != nil || len(base.Items) == 0 {
		t.Skipf("no persons to search: %v", err)
	}
	var email string
	for _, p := range base.Items {
		if p.Email != "" {
			email = p.Email
			break
		}
	}
	if email == "" {
		t.Skip("no person with an e-mail")
	}

	eq, err := c.PersonsList(ctx, models.NewPersonListOptions().Where(models.Eq("email", email)))
	if err != nil || eq.Total < 1 || !slices.ContainsFunc(eq.Items, func(p models.Person) bool { return p.Email == email }) {
		t.Fatalf("eq filter: %+v, %v", eq, err)
	}
	none, err := c.PersonsList(ctx, models.NewPersonListOptions().Where(models.Eq("email", "nobody-"+uniqueSuffix()+"@example.invalid")))
	if err != nil || none.Total != 0 || len(none.Items) != 0 {
		t.Fatalf("non-matching filter should be empty: %+v, %v", none, err)
	}

	quick, err := c.PersonsList(ctx, models.NewPersonListOptions().WithQuickSearch(email))
	if err != nil || !slices.ContainsFunc(quick.Items, func(p models.Person) bool { return p.Email == email }) {
		t.Fatalf("quick_search by e-mail: %+v, %v", quick, err)
	}
	// quick_search takes the place of filter: a non-matching filter is ignored.
	both, err := c.PersonsList(ctx, models.NewPersonListOptions().
		Where(models.Eq("email", "nobody@example.invalid")).WithQuickSearch(email))
	if err != nil || !slices.ContainsFunc(both.Items, func(p models.Person) bool { return p.Email == email }) {
		t.Fatalf("quick_search must override filter: %+v, %v", both, err)
	}
	if n, err := c.PersonsCount(ctx, models.NewPersonListOptions().WithQuickSearch("zzz-no-such-person-"+uniqueSuffix())); err != nil || n != 0 {
		t.Errorf("count with quick_search: %d, %v", n, err)
	}

	// Spec: unknown filter field -> 400. Live servers have answered 500.
	_, err = c.PersonsList(ctx, models.NewPersonListOptions().Where(models.Eq("bogus_field", "1")))
	var apiErr *models.APIError
	if !errors.As(err, &apiErr) || (apiErr.StatusCode != 400 && apiErr.StatusCode != 500) {
		t.Errorf("unknown filter field: want 400 (or 500 on older servers), got %v", err)
	} else if apiErr.StatusCode == 500 {
		t.Logf("quirk: unknown persons filter field answered %d instead of 400", apiErr.StatusCode)
	}
}

func TestIntegrationRentalCaseCreateWithResult(t *testing.T) {
	c := integrationClient(t)
	ctx := t.Context()
	ref := v21728TempObject(t, c, "rcres")
	user := v21728FirstUserUUID(t, c)

	input := func(tags []string, notify *bool) models.CreateRentalCase {
		return models.CreateRentalCase{
			Title:               "sdk-rental-result-" + uniqueSuffix(),
			Renter:              &models.RentalCaseRenter{Type: models.RenterTypePlain, Value: "Integration Tester"},
			References:          []models.RentalCaseReferenceInput{{Type: models.RentalCaseReferenceTypeAsset, UUID: ref}},
			IssueDate:           "2099-01-01",
			DueDate:             "2099-01-05",
			Comment:             "integration",
			ResponsibleUserUUID: user,
			Attachments:         []string{},
			Tags:                tags,
			Notify:              notify,
		}
	}

	res, err := c.RentalCaseCreateWithResult(ctx, input(nil, nil))
	if err != nil {
		t.Fatalf("RentalCaseCreateWithResult: %v", err)
	}
	t.Cleanup(func() { _ = c.RentalCaseDelete(context.Background(), res.UUID) })
	if res.UUID == "" || res.SkippedObjectUUIDs == nil || len(res.SkippedObjectUUIDs) != 0 {
		t.Fatalf("reservable object must not be skipped: %+v", res)
	}
	rc, err := c.RentalCaseGet(ctx, res.UUID)
	if err != nil || rc.UUID != res.UUID {
		t.Fatalf("RentalCaseGet: %+v, %v", rc, err)
	}

	// An overlapping rental case on the same object may report it as skipped
	// (not reservable) on servers that implement v0.21728.
	second, err := c.RentalCaseCreateWithResult(ctx, input(nil, nil))
	if err != nil {
		t.Logf("overlapping rental case rejected: %v", err)
	} else {
		t.Cleanup(func() { _ = c.RentalCaseDelete(context.Background(), second.UUID) })
		t.Logf("overlapping rental case: uuid=%s skipped=%v", second.UUID, second.SkippedObjectUUIDs)
	}

	notify := true
	tagged, err := c.RentalCaseCreateWithResult(ctx, func() models.CreateRentalCase {
		in := input([]string{"sdk-tag-" + uniqueSuffix()}, &notify)
		in.IssueDate, in.DueDate = "2099-03-01", "2099-03-05"
		return in
	}())
	skipIfNotDeployed(t, err, "RentalCaseCreateWithResult with tags/notify")
	t.Cleanup(func() { _ = c.RentalCaseDelete(context.Background(), tagged.UUID) })
	got, err := c.RentalCaseGet(ctx, tagged.UUID)
	if err != nil || len(got.Tags) != 1 || !got.Notify {
		t.Fatalf("tags/notify not stored: %+v, %v", got, err)
	}

	// Update: nil tags are omitted and keep the stored tags; [] clears them;
	// notify can be switched off.
	update := func(tags []string, notify *bool) models.UpdateRentalCase {
		in := input(nil, nil)
		return models.UpdateRentalCase{
			Title: in.Title, Renter: in.Renter, References: in.References,
			IssueDate: "2099-03-01", DueDate: "2099-03-05", Comment: in.Comment,
			ResponsibleUserUUID: in.ResponsibleUserUUID, Attachments: in.Attachments,
			Tags: tags, Notify: notify,
		}
	}
	wantTags := got.Tags
	if err := c.RentalCaseUpdate(ctx, tagged.UUID, update(nil, nil)); err != nil {
		t.Fatalf("RentalCaseUpdate without tags: %v", err)
	}
	if got, err = c.RentalCaseGet(ctx, tagged.UUID); err != nil || !slices.Equal(got.Tags, wantTags) {
		t.Fatalf("nil tags must keep the stored tags: %+v, %v", got, err)
	}
	off := false
	if err := c.RentalCaseUpdate(ctx, tagged.UUID, update([]string{}, &off)); err != nil {
		t.Fatalf("RentalCaseUpdate clearing tags: %v", err)
	}
	if got, err = c.RentalCaseGet(ctx, tagged.UUID); err != nil || len(got.Tags) != 0 || got.Notify {
		t.Fatalf("[] must clear tags and notify=false must stick: %+v, %v", got, err)
	}
}

func TestIntegrationFieldDefinitionsNewFields(t *testing.T) {
	c := integrationClient(t)
	defs, err := c.FieldDefinitionsList(t.Context(), models.AssetTrackingTemplateAsset)
	if err != nil || len(defs) == 0 {
		t.Fatalf("FieldDefinitionsList: %d, %v", len(defs), err)
	}
	meta, multi, category := 0, 0, 0
	for _, d := range defs {
		if d.IsMetaField {
			meta++
		}
		switch d.FieldType.Name {
		case models.FieldTypeMultiSelect:
			multi++
			if _, ok := d.DefaultValueStrings(); d.DefaultValue != nil && !ok {
				t.Errorf("MULTI_SELECT default is not a string list: %#v", d.DefaultValue)
			}
		case models.FieldTypeCategory:
			category++
		}
	}
	t.Logf("%d definitions: is_meta_field=%d MULTI_SELECT=%d CATEGORY=%d", len(defs), meta, multi, category)
	if meta == 0 {
		t.Log("no is_meta_field=true in response (instance predates API v0.21728 or has no meta fields)")
	}
}

func TestIntegrationDeprecatedEndpointsStillWork(t *testing.T) {
	c := integrationClient(t)
	ctx := t.Context()
	obj := v21728TempObject(t, c, "dep")
	if _, err := c.ObjectHistory(ctx, obj, nil); err != nil { //nolint:staticcheck // deprecated, must keep working
		t.Errorf("ObjectHistory: %v", err)
	}
	if _, err := c.TasksList(ctx, nil); err != nil { //nolint:staticcheck // deprecated, must keep working
		t.Errorf("TasksList: %v", err)
	}
	if _, err := c.UsersList(ctx, nil); err != nil { //nolint:staticcheck // deprecated, must keep working
		t.Errorf("UsersList: %v", err)
	}
}
