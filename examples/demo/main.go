// Command demo exercises the core seventhings SDK modules (Auth, Objects,
// Files, Tasks, Persons, Catalog, Rentals, History, PDF Reports) against a real instance. It also
// showcases the SDK ergonomics helpers: typed field access (models.Fields), auto-paginating
// iterators (ObjectsAll, PersonsAll, …), the fluent ListOptions builder with
// filter constructors (models.Eq/Like/…), mandatory-field discovery
// (MandatoryFieldDefinitions/MissingMandatoryFields), and error predicates
// (models.IsNotFound/…).
//
// Configure via environment variables:
//
//	SEVENTHINGS_BASE_URL   — e.g. https://example.seventhings.com
//	SEVENTHINGS_USERNAME   — login username
//	SEVENTHINGS_PASSWORD   — login password
//	SEVENTHINGS_CLIENT_ID  — OAuth client ID
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/SeventhingsCompany/customer-api-go/client"
	"github.com/SeventhingsCompany/customer-api-go/models"
)

func main() {
	// ── Configuration ────────────────────────────────────────────────────
	requestsPerMinute := flag.Int("rate-limit", client.DefaultRequestsPerMinute, "requests per minute per client (0 disables throttling)")
	flag.Parse()
	baseURL := requireEnv("SEVENTHINGS_BASE_URL")
	clientID := requireEnv("SEVENTHINGS_CLIENT_ID")

	ctx := context.Background()

	// ── Auth ─────────────────────────────────────────────────────────────
	section("Auth", "Logging in…")

	c := client.New(baseURL, client.WithClientID(clientID), client.WithRateLimit(*requestsPerMinute))
	tok, err := c.Login(ctx, requireEnv("SEVENTHINGS_USERNAME"), requireEnv("SEVENTHINGS_PASSWORD"), clientID)
	mustDo(err)
	pf("Auth", "Logged in — user_id=%d", tok.UserID)
	if *requestsPerMinute > 0 {
		pf("Rate", "Limit: %d requests/minute, evenly spaced; auth, uploads and downloads share it", *requestsPerMinute)
	} else {
		pf("Rate", "Request throttling disabled")
	}

	// ── Objects ──────────────────────────────────────────────────────────
	section("Objects", "Listing objects…")

	objs, err := c.ObjectsList(ctx, &models.ListOptions{Page: 1, PerPage: 5})
	mustDo(err)
	pf("Objects", "Listed %d object(s) (first page, max 5)", len(objs))

	// Create — first fail-fast check that the payload satisfies any
	// instance-configured mandatory fields (these vary per instance).
	ts := time.Now().UnixMilli()
	newObj := map[string]any{
		"inventory_name": "SDK Demo Object",
		"barcode":        fmt.Sprintf("SDK-DEMO-%d", ts),
	}
	missing, err := c.MissingMandatoryFields(ctx, models.AssetTrackingTemplateAsset, newObj)
	mustDo(err)
	if len(missing) > 0 {
		pf("Objects", "Heads up — instance requires unset mandatory field(s): %v", missing)
	} else {
		pf("Objects", "Payload satisfies all mandatory asset fields")
	}

	objUUID := must(c.ObjectCreate(ctx, newObj))
	pf("Objects", "Created object %s", objUUID)

	// Barcode lookup accepts the raw scancode and URL-encodes it for you.
	barcode := newObj["barcode"].(string)
	byBarcode := must(c.ObjectGetByBarcode(ctx, barcode))
	pf("Objects", "Found by barcode %s — inventory_name=%s", barcode, byBarcode["inventory_name"])

	// Patch
	mustDo(c.ObjectPatch(ctx, objUUID, map[string]any{"inventory_name": "SDK Demo Object (updated)"}))
	updated := must(c.ObjectGet(ctx, objUUID))
	pf("Objects", "Patched object — inventory_name=%s", updated["inventory_name"])

	// Archive / Unarchive
	mustDo(c.ObjectArchive(ctx, objUUID))
	pf("Objects", "Archived object %s", objUUID)

	mustDo(c.ObjectUnarchive(ctx, objUUID))
	pf("Objects", "Unarchived object %s", objUUID)

	// Paged history reports has_more instead of a total. Older servers
	// answer 404 for it, so fall back to the deprecated total-based endpoint.
	historyOpts := &models.HistoryListOptions{Page: 1, PerPage: 5}
	pagedHistory, err := c.ObjectPagedHistory(ctx, objUUID, historyOpts)
	switch {
	case err == nil:
		pf("History", "Objects — %d entries, page=%d per_page=%d has_more=%v", len(pagedHistory.Items), pagedHistory.Page, pagedHistory.PerPage, pagedHistory.HasMore)
		for _, entry := range pagedHistory.Items {
			// Object history is dynamic: merge events carry absorbedObjectData,
			// while asset/task/rental_case events carry properties.
			pf("History", "Object event: type=%v date=%v", entry["type"], entry["date"])
		}
	case models.IsNotFound(err):
		pf("History", "Paged object history not available on this server; using deprecated ObjectHistory")
		objectHistory := must(c.ObjectHistory(ctx, objUUID, historyOpts)) //nolint:staticcheck // fallback for older servers
		printHistory("Objects", objectHistory)
	default:
		log.Fatalf("[History] ObjectPagedHistory: %v", err)
	}

	mustDo(demoComments(ctx, c, objUUID))
	mustDo(demoCategories(ctx, c))
	mustDo(demoFieldDefinitions(ctx, c))

	// Render the temporary object before deleting it. ReportCreate returns
	// PDF bytes; the API does not store the generated document.
	section("Reports", "Listing PDF templates…")
	templates := must(c.ReportTemplatesList(ctx))
	pf("Reports", "Found %d template(s)", len(templates))
	if len(templates) > 0 {
		pdf := must(c.ReportCreate(ctx, models.CreateReport{
			ReportTemplateUUID: templates[0].UUID,
			ObjectUUIDs:        []string{objUUID},
		}))
		pf("Reports", "Rendered template %q — %d PDF bytes", templates[0].Name, len(pdf))
	} else {
		pf("Reports", "Skipping generation: no PDF templates configured")
	}

	// Delete + confirm 404
	mustDo(c.ObjectDelete(ctx, objUUID))
	pf("Objects", "Deleted object %s", objUUID)

	_, err = c.ObjectGet(ctx, objUUID)
	if models.IsNotFound(err) {
		pf("Objects", "Confirmed deletion (404)")
	} else {
		log.Fatalf("[Objects] Expected 404 after deletion, got: %v", err)
	}

	// ── Filtered listing ─────────────────────────────────────────────────
	section("Objects", "Fetching last 5 changed assets (sorted + filtered)…")

	// The fluent ListOptions builder makes sorting/paging readable, and
	// models.Fields gives type-safe access to the dynamic object map.
	recentObjs, err := c.ObjectsList(ctx, models.NewListOptions().
		WithPage(1).
		WithPerPage(5).
		SortBy("updated_at", models.SortDESC))
	mustDo(err)
	pf("Objects", "Got %d recently changed asset(s):", len(recentObjs))
	for i, obj := range recentObjs {
		f := models.Fields(obj)
		name, _ := f.String("inventory_name")
		updatedAt, _ := f.String("updated_at")
		pf("Objects", "  %d. %s (updated_at=%s)", i+1, name, updatedAt)
	}

	// Filter by name — find objects whose inventory_name contains "SDK".
	// Filter constructors (models.Like/Eq/In/…) replace raw FilterEntry literals.
	section("Objects", "Filtering assets by name containing \"SDK\"…")

	filtered, err := c.ObjectsList(ctx, models.NewListOptions().
		WithPage(1).
		WithPerPage(5).
		Where(models.Like("inventory_name", "SDK")))
	mustDo(err)
	pf("Objects", "Got %d asset(s) matching filter:", len(filtered))
	for i, obj := range filtered {
		name, _ := models.Fields(obj).String("inventory_name")
		pf("Objects", "  %d. %s", i+1, name)
	}

	// The *All iterators walk every page transparently. Cap the demo output
	// so we don't stream the whole instance.
	section("Objects", "Iterating all assets via ObjectsAll (capped at 10)…")

	seen := 0
	for obj, err := range c.ObjectsAll(ctx, models.NewListOptions().WithPerPage(50)) {
		mustDo(err)
		name, _ := obj.String("inventory_name")
		pf("Objects", "  • %s (%s)", name, resourceUUID(obj, "asset_uuid"))
		if seen++; seen >= 10 {
			break
		}
	}
	pf("Objects", "Iterated %d asset(s) before stopping", seen)

	// ── Files ────────────────────────────────────────────────────────────
	section("Files", "Uploading file…")

	fileContent := "Hello from the seventhings Go SDK demo!\n"
	fileUUID := must(c.FileUpload(ctx, "demo.txt", strings.NewReader(fileContent)))
	pf("Files", "Uploaded file %s (demo.txt, %d bytes)", fileUUID, len(fileContent))

	fileMeta := must(c.FileGet(ctx, fileUUID))
	pf("Files", "File metadata — name=%s, type=%s, size=%d", fileMeta.Name, fileMeta.Type, fileMeta.Size)
	mustDo(demoFilesListing(ctx, c, "demo"))

	// Create a temporary object to attach the file to
	tmpObjUUID := must(c.ObjectCreate(ctx, map[string]any{
		"inventory_name": "SDK Demo File Host",
		"barcode":        fmt.Sprintf("SDK-FILE-%d", ts),
	}))
	pf("Files", "Created temp object %s for file attachment", tmpObjUUID)

	attachment := []models.FileAttachment{{FieldKey: "documents", FileUUID: fileUUID}}

	_, err = c.ObjectAddFiles(ctx, tmpObjUUID, attachment)
	mustDo(err)
	pf("Files", "Attached file %s to object %s", fileUUID, tmpObjUUID)

	// Clean up: remove file from object, then delete the object
	_, err = c.ObjectRemoveFiles(ctx, tmpObjUUID, attachment)
	mustDo(err)
	pf("Files", "Removed file from object %s", tmpObjUUID)

	mustDo(c.ObjectDelete(ctx, tmpObjUUID))
	pf("Files", "Deleted temp object %s", tmpObjUUID)

	// ── Tasks ────────────────────────────────────────────────────────────
	section("Tasks", "Creating task…")

	// Look up current user UUID for task assignee
	currentUser := must(c.UserGetByID(ctx, tok.UserID))
	pf("Tasks", "Current user UUID: %s", currentUser.UUID)

	// Create a temporary object for the task reference
	taskObjUUID := must(c.ObjectCreate(ctx, map[string]any{
		"inventory_name": "SDK Demo Task Target",
		"barcode":        fmt.Sprintf("SDK-TASK-%d", ts),
	}))
	pf("Tasks", "Created reference object %s", taskObjUUID)

	deadline := time.Now().UTC().AddDate(1, 0, 0).Format("2006-01-02")
	taskTags := []string{"sdk-demo", "Summer festival"}
	notify := false
	createTask := models.CreateTask{
		Title:     "SDK Demo Task",
		Deadline:  &deadline,
		Assignees: []string{currentUser.UUID},
		References: []models.TaskReferenceInput{
			{Type: models.TaskReferenceTypeAsset, UUID: taskObjUUID},
		},
		// Nil reminders are omitted. Notify=false avoids notifying the assignee.
		Notify:            &notify,
		RecurringSchedule: nil,
		Tags:              taskTags,
	}
	taskUUID, err := c.TaskCreate(ctx, createTask)
	tagsSupported := true
	if skipOlder("Tasks", "Task tags", err) {
		// Older servers reject the tags key: create the task without tags.
		tagsSupported, createTask.Tags = false, nil
		taskUUID, err = c.TaskCreate(ctx, createTask)
	}
	mustDo(err)
	pf("Tasks", "Created task %s referencing object %s", taskUUID, taskObjUUID)
	if tagsSupported {
		created := must(c.TaskGet(ctx, taskUUID))
		pf("Tasks", "Task tags=%v created_at=%s", created.Tags, created.CreatedAt)
		for _, ref := range created.References {
			pf("Tasks", "  reference %s %q may_open=%v", ref.Type, ref.Name, ref.MayOpen)
		}
	}
	for _, reminders := range [][]models.TimeInterval{{{Unit: models.TimeIntervalDays, Value: 0}}, {}} {
		mustDo(c.TaskUpdate(ctx, taskUUID, models.UpdateTask{
			Title: "SDK Demo Task", Deadline: &deadline, Assignees: []string{currentUser.UUID},
			References: []models.TaskReferenceInput{{Type: models.TaskReferenceTypeAsset, UUID: taskObjUUID}},
			Reminders:  reminders, Notify: &notify,
		}))
		task := must(c.TaskGet(ctx, taskUUID))
		if len(task.Reminders) != len(reminders) || (len(reminders) > 0 && task.Reminders[0] != reminders[0]) {
			log.Fatalf("[Tasks] Unexpected reminders: %+v", task.Reminders)
		}
		pf("Tasks", "Verified reminders: %+v (empty disables reminders)", task.Reminders)
	}

	if tagsSupported {
		mustDo(demoTaskTags(ctx, c, taskUUID, models.UpdateTask{
			Title: "SDK Demo Task", Deadline: &deadline, Assignees: []string{currentUser.UUID},
			References: []models.TaskReferenceInput{{Type: models.TaskReferenceTypeAsset, UUID: taskObjUUID}},
			Reminders:  []models.TimeInterval{}, Notify: &notify,
		}, taskTags))
	}

	// Close the task
	mustDo(c.TaskUpdateStatus(ctx, taskUUID, models.TaskStatusClosed))
	pf("Tasks", "Updated task status to closed")
	printHistory("Tasks", must(c.TaskHistory(ctx, taskUUID, historyOpts)))

	// Delete the task + confirm 404
	mustDo(c.TaskDelete(ctx, taskUUID))
	pf("Tasks", "Deleted task %s", taskUUID)

	_, err = c.TaskGet(ctx, taskUUID)
	if models.IsNotFound(err) {
		pf("Tasks", "Confirmed deletion (404)")
	} else {
		log.Fatalf("[Tasks] Expected 404 after deletion, got: %v", err)
	}

	// Clean up reference object
	mustDo(c.ObjectDelete(ctx, taskObjUUID))
	pf("Tasks", "Deleted reference object %s", taskObjUUID)

	mustDo(demoUsers(ctx, c))

	// ── Persons ──────────────────────────────────────────────────────────
	section("Persons", "Counting and listing persons…")

	personCount := must(c.PersonsCount(ctx, nil))
	pf("Persons", "PersonsCount() → %d person(s)", personCount)

	personResp, err := c.PersonsList(ctx, models.NewPersonListOptions().
		WithPage(1).
		WithPerPage(5).
		WithSort("id", models.UserSortOrderAsc))
	mustDo(err)
	pf("Persons", "Got %d person(s) (page 1, max 5):", len(personResp.Items))
	for i, p := range personResp.Items {
		first, last := "", ""
		if p.Firstname != nil {
			first = *p.Firstname
		}
		if p.Lastname != nil {
			last = *p.Lastname
		}
		pf("Persons", "  %d. id=%d uuid=%s %s %s <%s>", i+1, p.ID, p.UUID, first, last, p.Email)
	}

	if len(personResp.Items) > 0 {
		first := personResp.Items[0]
		byUUID := must(c.PersonGet(ctx, first.UUID))
		pf("Persons", "PersonGet(%s) → id=%d email=%s", first.UUID, byUUID.ID, byUUID.Email)

		byID := must(c.PersonGetByID(ctx, first.ID))
		pf("Persons", "PersonGetByID(%d) → uuid=%s email=%s", first.ID, byID.UUID, byID.Email)
	}

	// Discover which person fields this instance marks mandatory (system-managed
	// keys are already excluded).
	personDefs, err := c.MandatoryFieldDefinitions(ctx, models.AssetTrackingTemplatePerson)
	mustDo(err)
	if len(personDefs) == 0 {
		pf("Persons", "No custom mandatory person fields configured")
	} else {
		keys := make([]string, len(personDefs))
		for i, d := range personDefs {
			keys[i] = d.FieldKey
		}
		pf("Persons", "Instance-required person field(s): %v", keys)
	}

	// Full lifecycle: create → patch → delete (with 404 confirmation).
	personEmail := fmt.Sprintf("sdk.demo+%d@example.com", ts)
	personUUID := must(c.PersonCreate(ctx, map[string]any{
		"email":      personEmail,
		"first_name": "SDK",
		"last_name":  "Demo",
	}))
	pf("Persons", "Created person %s <%s>", personUUID, personEmail)

	mustDo(c.PersonPatch(ctx, personUUID, map[string]any{"department": "IT"}))
	pf("Persons", "Patched person %s (department=IT)", personUUID)
	personHistory := must(c.PersonHistory(ctx, personUUID, historyOpts))
	printHistory("Persons", personHistory)
	for _, entry := range personHistory.Items {
		pf("History", "Person event: %s at %s", entry.EventName, entry.OccurredAt)
		// entry.Details is a JSON-encoded string (or empty), not a map.
	}

	mustDo(demoPersonSearch(ctx, c, personUUID, personEmail))

	mustDo(c.PersonDelete(ctx, personUUID))
	pf("Persons", "Deleted person %s", personUUID)

	_, err = c.PersonGet(ctx, personUUID)
	if models.IsNotFound(err) {
		pf("Persons", "Confirmed deletion (404)")
	} else {
		log.Fatalf("[Persons] Expected 404 after deletion, got: %v", err)
	}

	// PersonCreateUser turns a person into a login user (side-effecting; not run here):
	//   err = c.PersonCreateUser(ctx, models.FilterObject{
	//       Filter: map[string]map[models.FilterOperator]any{
	//           "email": {models.FilterEq: personEmail},
	//       },
	//   })

	// New API features use their own temporary resources and clean up on error.
	mustDo(demoCatalog(ctx, c))
	mustDo(demoTimedRental(ctx, c, currentUser.UUID))
	mustDo(demoThumbnail(ctx, c))

	// ── History for existing rooms, locations, and rental cases ───────────
	section("History", "Reading history for existing resources…")
	sampleOpts := &models.ListOptions{Page: 1, PerPage: 1}
	rooms := must(c.RoomsList(ctx, sampleOpts))
	if len(rooms) > 0 {
		printHistory("Rooms", must(c.RoomHistory(ctx, resourceUUID(rooms[0], "room_uuid"), historyOpts)))
	} else {
		pf("History", "Skipping room history: no rooms available")
	}
	locations := must(c.LocationsList(ctx, sampleOpts))
	if len(locations) > 0 {
		printHistory("Locations", must(c.LocationHistory(ctx, resourceUUID(locations[0], "location_uuid"), historyOpts)))
	} else {
		pf("History", "Skipping location history: no locations available")
	}
	rentals := must(c.RentalCasesList(ctx, sampleOpts))
	if len(rentals) > 0 {
		printHistory("Rentals", must(c.RentalCaseHistory(ctx, rentals[0].UUID, historyOpts)))
	} else {
		pf("History", "Skipping rental history: no rental cases available")
	}

	// ── Auth cleanup ─────────────────────────────────────────────────────
	section("Auth", "Revoking tokens…")

	mustDo(c.RevokeTokens(ctx))
	pf("Auth", "Tokens revoked")

	fmt.Println("\nDone — all steps completed successfully.")
}

// ── Helpers ──────────────────────────────────────────────────────────────────

func printHistory[T any](resource string, page *models.HistoryResponse[T]) {
	pf("History", "%s — %d entries, page=%d per_page=%d total=%d", resource, len(page.Items), page.Page, page.PerPage, page.Total)
}

func resourceUUID(fields models.Fields, key string) string {
	if uuid, ok := fields.String(key); ok && uuid != "" {
		return uuid
	}
	if uuid, ok := fields.String("uuid"); ok && uuid != "" {
		return uuid
	}
	log.Fatalf("Resource is missing %s/uuid", key)
	return ""
}

func requireEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("Missing required environment variable: %s", key)
	}
	return v
}

func must[T any](val T, err error) T {
	mustDo(err)
	return val
}

func mustDo(err error) {
	if err != nil {
		var apiErr *models.APIError
		if errors.As(err, &apiErr) && apiErr.IsRateLimited() {
			if delay, ok := apiErr.RetryAfter(time.Now()); ok {
				pf("Rate", "HTTP 429: retry no earlier than %s from now; this demo does not retry automatically", delay)
			}
		}
		log.Fatalf("ERROR: %v", err)
	}
}

func section(tag, msg string) {
	fmt.Printf("\n── %s ──────────────────────────────────────────\n", tag)
	fmt.Printf("[%-7s] %s\n", tag, msg)
}

func pf(tag, format string, args ...any) {
	fmt.Printf("[%-7s] "+format+"\n", append([]any{tag}, args...)...)
}
