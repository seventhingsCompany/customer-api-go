package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/SeventhingsCompany/customer-api-go/client"
	"github.com/SeventhingsCompany/customer-api-go/models"
)

// isOlderServer reports whether err means the instance predates API v0.21728:
// the endpoint is missing (404) or the body has properties the old schema
// rejects (400 "additional properties").
func isOlderServer(err error) bool {
	var apiErr *models.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.StatusCode == 404 ||
		(apiErr.StatusCode == 400 && strings.Contains(apiErr.Body, "additional properties"))
}

// skipOlder logs a skip and returns true when err comes from an older server.
func skipOlder(tag, what string, err error) bool {
	if !isOlderServer(err) {
		return false
	}
	pf(tag, "%s not available on this server (older than API v0.21728); skipped", what)
	return true
}

// demoComments runs the comment lifecycle on an existing object.
func demoComments(ctx context.Context, c *client.Client, objectUUID string) error {
	section("Comments", "Creating, resolving, reopening and deleting an object comment…")
	commentUUID, err := c.ObjectCommentCreate(ctx, objectUUID, models.ObjectCommentInput{Text: "SDK demo comment"})
	if err != nil {
		if skipOlder("Comments", "Object comments", err) {
			return nil
		}
		return err
	}
	find := func() (*models.ObjectComment, int, error) {
		page, err := c.ObjectCommentsList(ctx, objectUUID, &models.PageOptions{Page: 1, PerPage: 10})
		if err != nil {
			return nil, 0, err
		}
		for i := range page.Items {
			if page.Items[i].UUID == commentUUID {
				return &page.Items[i], page.Total, nil
			}
		}
		return nil, page.Total, nil
	}
	check := func(step string, wantResolved, wantPresent bool) error {
		cm, total, err := find()
		if err != nil {
			return err
		}
		switch {
		case !wantPresent && cm != nil:
			return fmt.Errorf("comment still listed after %s", step)
		case wantPresent && cm == nil:
			return fmt.Errorf("comment missing after %s", step)
		case wantPresent && (cm.Resolution != nil) != wantResolved:
			return fmt.Errorf("comment resolved=%v after %s, want %v", cm.Resolution != nil, step, wantResolved)
		}
		pf("Comments", "After %s — total=%d, listed=%v, resolved=%v", step, total, cm != nil, cm != nil && cm.Resolution != nil)
		return nil
	}
	pf("Comments", "Created comment %s", commentUUID)
	if err := check("create", false, true); err != nil {
		return err
	}
	if err := c.ObjectCommentResolve(ctx, objectUUID, commentUUID); err != nil {
		return err
	}
	if err := check("resolve", true, true); err != nil {
		return err
	}
	if err := c.ObjectCommentReopen(ctx, objectUUID, commentUUID); err != nil {
		return err
	}
	if err := check("reopen", false, true); err != nil {
		return err
	}
	if err := c.ObjectCommentDelete(ctx, objectUUID, commentUUID); err != nil {
		return err
	}
	return check("delete", false, false)
}

// demoCategories lists the first page of object categories.
func demoCategories(ctx context.Context, c *client.Client) error {
	section("Categories", "Listing categories…")
	page, err := c.CategoriesList(ctx, &models.PageOptions{Page: 1, PerPage: 5})
	if err != nil {
		if skipOlder("Categories", "Categories list", err) {
			return nil
		}
		return err
	}
	pf("Categories", "Got %d of %d categor(ies) (page %d, per_page %d)", len(page.Items), page.Total, page.Page, page.PerPage)
	for i, cat := range page.Items[:min(3, len(page.Items))] {
		pf("Categories", "  %d. %s (position=%d)", i+1, cat.Name, cat.Position)
	}
	return nil
}

// demoFieldDefinitions counts the field kinds introduced with API v0.21728.
func demoFieldDefinitions(ctx context.Context, c *client.Client) error {
	section("Fields", "Inspecting field definitions (meta, CATEGORY, MULTI_SELECT)…")
	for _, tpl := range []models.AssetTrackingTemplate{
		models.AssetTrackingTemplateAsset, models.AssetTrackingTemplateRoom, models.AssetTrackingTemplatePerson,
	} {
		defs, err := c.FieldDefinitionsList(ctx, tpl)
		if err != nil {
			return err
		}
		var meta, category int
		var multi []models.FieldDefinition
		for _, d := range defs {
			if d.IsMetaField {
				meta++
			}
			switch d.FieldType.Name {
			case models.FieldTypeCategory:
				category++
			case models.FieldTypeMultiSelect:
				multi = append(multi, d)
			}
		}
		pf("Fields", "%s — %d field(s): %d meta, %d CATEGORY, %d MULTI_SELECT", tpl, len(defs), meta, category, len(multi))
		for _, d := range multi {
			def, ok := d.DefaultValueStrings()
			pf("Fields", "  MULTI_SELECT %s default=%v (string list=%v)", d.FieldKey, def, ok)
		}
	}
	return nil
}

// demoTaskTags exercises tag-aware task listing and updates. The task was
// created with the given tags and reference.
func demoTaskTags(ctx context.Context, c *client.Client, taskUUID string, base models.UpdateTask, tags []string) error {
	section("Tasks", "Filtering tasks by tag and clearing tags…")
	page, err := c.TaskListPaged(ctx, models.NewListOptions().
		WithPage(1).WithPerPage(5).
		Where(models.In("tags", tags...)).
		SortBy("deadline", models.SortDESC))
	if err != nil {
		if skipOlder("Tasks", "TaskListPaged", err) {
			return nil
		}
		return err
	}
	found := false
	for _, t := range page.Items {
		found = found || t.UUID == taskUUID
	}
	if !found {
		return fmt.Errorf("task %s not in tag-filtered list", taskUUID)
	}
	pf("Tasks", "TaskListPaged(tags in %v, deadline desc) → %d of %d task(s), sort=%v", tags, len(page.Items), page.Total, page.Sort)

	// A nil Tags slice is omitted from the PUT, so the stored tags are kept.
	base.Tags = nil
	if err := c.TaskUpdate(ctx, taskUUID, base); err != nil {
		return err
	}
	task, err := c.TaskGet(ctx, taskUUID)
	if err != nil {
		return err
	}
	if !slices.Equal(task.Tags, tags) {
		return fmt.Errorf("nil Tags changed stored tags: %v", task.Tags)
	}
	pf("Tasks", "Update with nil Tags keeps tags: %v", task.Tags)

	// An empty, non-nil slice clears them.
	base.Tags = []string{}
	if err := c.TaskUpdate(ctx, taskUUID, base); err != nil {
		return err
	}
	if task, err = c.TaskGet(ctx, taskUUID); err != nil {
		return err
	}
	if len(task.Tags) != 0 {
		return fmt.Errorf("empty Tags did not clear tags: %v", task.Tags)
	}
	pf("Tasks", "Update with Tags []string{} cleared tags: %v", task.Tags)
	return nil
}

// demoUsers lists users with a filter and sort.
func demoUsers(ctx context.Context, c *client.Client) error {
	section("Users", "Listing users (filtered, sorted by lastname)…")
	page, err := c.UserListPaged(ctx, models.NewUserListOptions().
		WithPage(1).WithPerPage(5).
		WithSort(models.UserSortByLastname, models.UserSortOrderAsc).
		Where(models.Like("email", "@")))
	if err != nil {
		if skipOlder("Users", "UserListPaged", err) {
			return nil
		}
		return err
	}
	pf("Users", "UserListPaged(email like \"@\", sort lastname asc) → %d of %d user(s)", len(page.Items), page.Total)
	for i, u := range page.Items {
		last := ""
		if u.Lastname != nil {
			last = *u.Lastname
		}
		pf("Users", "  %d. lastname=%q <%s>", i+1, last, u.Email)
	}
	return nil
}

// demoPersonSearch lists persons with a filter and with quick_search.
func demoPersonSearch(ctx context.Context, c *client.Client, uuid, email string) error {
	section("Persons", "Filtering persons and using quick_search…")
	filtered, err := c.PersonsList(ctx, models.NewPersonListOptions().WithPage(1).WithPerPage(5).Where(models.Eq("email", email)))
	if err != nil {
		if skipOlder("Persons", "Person filter", err) {
			return nil
		}
		return err
	}
	if !slices.ContainsFunc(filtered.Items, func(p models.Person) bool { return p.UUID == uuid }) {
		return fmt.Errorf("person %s not in filtered list", uuid)
	}
	pf("Persons", "Filter email eq %s → %d of %d person(s)", email, len(filtered.Items), filtered.Total)
	quick, err := c.PersonsList(ctx, models.NewPersonListOptions().WithPage(1).WithPerPage(5).WithQuickSearch(email))
	if err != nil {
		if skipOlder("Persons", "Person quick_search", err) {
			return nil
		}
		return err
	}
	if !slices.ContainsFunc(quick.Items, func(p models.Person) bool { return p.UUID == uuid }) {
		return fmt.Errorf("person %s not found by quick_search", uuid)
	}
	pf("Persons", "quick_search %q → %d of %d person(s)", email, len(quick.Items), quick.Total)
	return nil
}

// demoFilesListing lists files with paging and a name filter.
func demoFilesListing(ctx context.Context, c *client.Client, name string) error {
	section("Files", "Listing files (paged, filtered by name)…")
	page, err := c.FilesListPaged(ctx, models.NewListOptions().WithPage(1).WithPerPage(5).Where(models.Like("name", name)))
	if err != nil {
		if skipOlder("Files", "FilesListPaged", err) {
			return nil
		}
		return err
	}
	pf("Files", "FilesListPaged(name like %q) → %d of %d file(s) (page %d, per_page %d)", name, len(page.Items), page.Total, page.Page, page.PerPage)
	for i, f := range page.Items {
		pf("Files", "  %d. %s (%s, %d bytes)", i+1, f.Name, f.Type, f.Size)
	}
	return nil
}
