package cmd

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SeventhingsCompany/customer-api-cli/internal/exitcode"
	"github.com/SeventhingsCompany/customer-api-cli/internal/input"
	"github.com/SeventhingsCompany/customer-api-cli/internal/listflags"
	"github.com/SeventhingsCompany/customer-api-go/client"
	"github.com/SeventhingsCompany/customer-api-go/models"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// taskInputFlags are convenience flags layered over --data/--set. They map to
// the JSON keys of models.CreateTask / models.UpdateTask.
type taskInputFlags struct {
	data      string
	sets      []string
	title     string
	deadline  string
	comment   string
	assignees []string
	objects   []string
	notify    bool
	tags      []string
	clearTags bool
}

func (f *taskInputFlags) register(c *cobra.Command) {
	addBodyFlags(c, &f.data, &f.sets)
	c.Flags().StringVar(&f.title, "title", "", "task title")
	c.Flags().StringVar(&f.deadline, "deadline", "", "deadline (ISO 8601, e.g. 2026-12-31 or 2026-12-31T17:00:00Z)")
	c.Flags().StringVar(&f.comment, "comment", "", "comment")
	c.Flags().StringArrayVar(&f.assignees, "assignee", nil, "assignee user UUID (repeatable)")
	c.Flags().StringArrayVar(&f.objects, "object", nil, "referenced object UUID (repeatable)")
	c.Flags().BoolVar(&f.notify, "notify", false, "notify assignees")
	registerTagFlags(c, &f.tags, &f.clearTags)
}

func (f *taskInputFlags) body(a *App, cmd *cobra.Command) (map[string]any, error) {
	body, err := input.Body(f.data, f.sets, a.io.In)
	if err != nil {
		return nil, err
	}
	fl := cmd.Flags()
	if fl.Changed("title") {
		body["title"] = f.title
	}
	if fl.Changed("deadline") {
		body["deadline"] = f.deadline
	}
	if fl.Changed("comment") {
		body["comment"] = f.comment
	}
	if fl.Changed("assignee") {
		body["assignees"] = f.assignees
	}
	if fl.Changed("object") {
		body["references"] = assetRefs(f.objects)
	}
	if fl.Changed("notify") {
		body["notify"] = f.notify
	}
	if err := applyTags(fl, body, f.tags, f.clearTags); err != nil {
		return nil, err
	}
	if len(body) == 0 {
		return nil, usageNoBody()
	}
	return body, nil
}

// registerTagFlags adds --tag and --clear-tags.
func registerTagFlags(c *cobra.Command, tags *[]string, clear *bool) {
	c.Flags().StringArrayVar(tags, "tag", nil, "tag (repeatable, 1-64 characters); replaces the stored tags on update")
	c.Flags().BoolVar(clear, "clear-tags", false, "remove all tags (update)")
}

// applyTags puts the tag flags into body. Without either flag "tags" is left
// out, which keeps the stored tags on update.
func applyTags(fl *pflag.FlagSet, body map[string]any, tags []string, clear bool) error {
	switch {
	case clear && fl.Changed("tag"):
		return exitcode.Usagef("--tag and --clear-tags cannot be combined")
	case clear:
		body["tags"] = []string{}
	case fl.Changed("tag"):
		for _, t := range tags {
			if n := utf8.RuneCountInString(t); n < 1 || n > 64 {
				return exitcode.Usagef("--tag %q: tags must be 1 to 64 characters", t)
			}
		}
		body["tags"] = tags
	}
	return nil
}

func assetRefs(uuids []string) []map[string]string {
	refs := make([]map[string]string, len(uuids))
	for i, u := range uuids {
		refs[i] = map[string]string{"type": "asset", "uuid": u}
	}
	return refs
}

func (a *App) tasksCmd() *cobra.Command {
	c := &cobra.Command{Use: "tasks", Aliases: []string{"task"}, Short: "Manage tasks"}

	var status, from, to, assignee, author, refType string
	var tags []string
	var lf listflags.Flags
	list := &cobra.Command{
		Use:   "list",
		Short: "List tasks (paginated; filter, sort and tags supported)",
		Long: `List tasks. --status, --deadline-from, --deadline-to, --assignee,
--author and --tag are shortcuts for filters (--reference-type is checked but
not sent: asset is the only type); --filter reaches the other
filterable fields: uuid, status, deadline, author, assignees, reference_type,
title, slug, comment, created_at and tags. --tag keeps tasks carrying all given
tags (case-insensitive).`,
		Example: `  seventhings tasks list --status open --tag "Summer festival" --sort -deadline
  seventhings tasks list --filter 'title like fire' --all`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := taskListOptions(&lf, status, refType, from, to, assignee, author, tags)
			if err != nil {
				return err
			}
			cl, err := a.Client()
			if err != nil {
				return err
			}
			if lf.All {
				return streamAll(a, pageSeq(cmd.Context(), lf.PerPage, func(ctx context.Context, page, per int) ([]models.Task, bool, error) {
					o := *opts
					o.Page, o.PerPage = page, per
					res, err := cl.TaskListPaged(ctx, &o)
					if err != nil {
						return nil, false, err
					}
					return res.Items, page*per >= res.Total, nil
				}))
			}
			res, err := cl.TaskListPaged(cmd.Context(), opts)
			if err != nil {
				return err
			}
			return a.print(res.Items)
		},
	}
	lf.Register(list.Flags(), true)
	list.Flags().StringVar(&status, "status", "", "open or closed")
	list.Flags().StringVar(&from, "deadline-from", "", "deadline on or after (ISO 8601)")
	list.Flags().StringVar(&to, "deadline-to", "", "deadline on or before (ISO 8601)")
	list.Flags().StringVar(&assignee, "assignee", "", "assignee user UUID")
	list.Flags().StringVar(&author, "author", "", "author user UUID")
	list.Flags().StringVar(&refType, "reference-type", "", "reference type (asset, the only type; not sent as a filter)")
	list.Flags().StringArrayVar(&tags, "tag", nil, "only tasks carrying this tag (repeatable: all must match)")

	get := &cobra.Command{
		Use:   "get <uuid>",
		Short: "Get a task",
		Args:  cobra.ExactArgs(1),
		RunE: a.show(func(ctx context.Context, cl *client.Client, args []string) (any, error) {
			return cl.TaskGet(ctx, args[0])
		}),
	}

	var cf taskInputFlags
	create := &cobra.Command{
		Use:   "create",
		Short: "Create a task",
		Long: `Create a task. The API requires a title, a deadline, at least one assignee
and at least one referenced object. Omitted reminders use the API defaults.
Use --set 'reminders:=[]' to disable reminders, or for example
--set 'reminders:=[{"unit":"days","value":0}]' to remind on the deadline.`,
		Example: `  seventhings tasks create --title "Check fire extinguisher" --deadline 2026-12-31 \
    --assignee <user-uuid> --object <object-uuid>
  seventhings tasks create --data @task.json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := cf.body(a, cmd)
			if err != nil {
				return err
			}
			var in models.CreateTask
			if err := input.Decode(body, &in); err != nil {
				return err
			}
			if in.Title == "" {
				return exitcode.Usagef("--title is required")
			}
			// Both are required by the API although the schema allows empty lists.
			if len(in.Assignees) == 0 {
				return exitcode.Usagef("at least one --assignee (user UUID) is required; see `seventhings users list`")
			}
			if len(in.References) == 0 {
				return exitcode.Usagef("at least one --object (object UUID) is required")
			}
			if in.Deadline == nil || *in.Deadline == "" {
				return exitcode.Usagef("--deadline is required")
			}
			emptyTaskSlices(&in.Assignees, &in.References)
			cl, err := a.Client()
			if err != nil {
				return err
			}
			uuid, err := cl.TaskCreate(cmd.Context(), in)
			if err != nil {
				return err
			}
			return a.done("Created task "+uuid, map[string]any{"uuid": uuid})
		},
	}
	cf.register(create)

	var uf taskInputFlags
	update := &cobra.Command{
		Use:   "update <uuid>",
		Short: "Update a task (fields not given keep their current values)",
		Long: `Update a task, preserving omitted fields including reminders.
Use --set 'reminders:=[]' to disable reminders, or for example
--set 'reminders:=[{"unit":"days","value":0}]' to remind on the deadline.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := uf.body(a, cmd)
			if err != nil {
				return err
			}
			cl, err := a.Client()
			if err != nil {
				return err
			}
			cur, err := cl.TaskGet(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			var in models.UpdateTask
			if err := input.Merge(cur, body, &in, input.AttachmentUUIDs); err != nil {
				return err
			}
			emptyTaskSlices(&in.Assignees, &in.References)
			if err := cl.TaskUpdate(cmd.Context(), args[0], in); err != nil {
				return err
			}
			return a.done("Updated task "+args[0], map[string]any{"uuid": args[0], "updated": true})
		},
	}
	uf.register(update)

	setStatus := &cobra.Command{
		Use:   "set-status <uuid> <open|closed>",
		Short: "Open or close a task",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := statusValue(args[1], "status", models.TaskStatusOpen, models.TaskStatusClosed)
			if err != nil {
				return err
			}
			cl, err := a.Client()
			if err != nil {
				return err
			}
			if err := cl.TaskUpdateStatus(cmd.Context(), args[0], *st); err != nil {
				return err
			}
			return a.done(fmt.Sprintf("Task %s is now %s", args[0], *st), map[string]any{"uuid": args[0], "status": *st})
		},
	}

	c.AddCommand(list, get, write(create), write(update), write(setStatus),
		a.uuidActionCmd("delete", "Delete a task", "task", "Deleted", true, (*client.Client).TaskDelete),
		a.historyCmd("task", func(c *client.Client, ctx context.Context, uuid string, o *models.HistoryListOptions) (any, error) {
			return c.TaskHistory(ctx, uuid, o)
		}),
	)
	return c
}

// taskListOptions builds the task-list query from the generic list flags and
// the task-specific shortcut flags.
func taskListOptions(lf *listflags.Flags, status, refType, from, to, assignee, author string, tags []string) (*models.ListOptions, error) {
	st, err := statusValue(status, "status", models.TaskStatusOpen, models.TaskStatusClosed)
	if err != nil {
		return nil, err
	}
	// reference-type is validated but not sent: asset is the only type, and the
	// live API answers an empty list for reference_type eq/in/like asset.
	if _, err := statusValue(refType, "reference-type", models.TaskReferenceTypeAsset); err != nil {
		return nil, err
	}
	o, err := lf.ListOptions()
	if err != nil {
		return nil, err
	}
	if st != nil {
		o.Where(models.Eq("status", string(*st)))
	}
	if from != "" {
		o.Where(models.Gte("deadline", from))
	}
	if to != "" {
		o.Where(models.Lte("deadline", to))
	}
	if assignee != "" {
		// The live API matches assignees with like only; eq and in find nothing.
		o.Where(models.Like("assignees", assignee))
	}
	if author != "" {
		o.Where(models.Eq("author", author))
	}
	if len(tags) > 0 {
		o.Where(models.In("tags", tags...))
	}
	return o, nil
}

// emptyTaskSlices normalizes required lists, leaving optional reminders untouched.
func emptyTaskSlices(assignees *[]string, refs *[]models.TaskReferenceInput) {
	if *assignees == nil {
		*assignees = []string{}
	}
	if *refs == nil {
		*refs = []models.TaskReferenceInput{}
	}
}

// rentalInputFlags are convenience flags for rental cases.
type rentalInputFlags struct {
	data               string
	sets               []string
	title, renter      string
	issueDate, dueDate string
	issueAt, dueAt     string
	isFullDay          bool
	comment, respUser  string
	objects            []string
	notify             bool
	tags               []string
	clearTags          bool
}

func (f *rentalInputFlags) register(c *cobra.Command) {
	addBodyFlags(c, &f.data, &f.sets)
	c.Flags().StringVar(&f.title, "title", "", "title")
	c.Flags().StringVar(&f.renter, "renter", "", `renter as "user:<user-uuid>" or "plain:<name>"`)
	c.Flags().StringVar(&f.issueDate, "issue-date", "", "issue date (ISO 8601)")
	c.Flags().StringVar(&f.dueDate, "due-date", "", "due date (ISO 8601)")
	c.Flags().StringVar(&f.issueAt, "issue-at", "", "pickup timestamp (RFC 3339, including timezone)")
	c.Flags().StringVar(&f.dueAt, "due-at", "", "exclusive return timestamp (RFC 3339, including timezone)")
	c.Flags().BoolVar(&f.isFullDay, "is-full-day", false, "full-day rental (false selects a timed rental; omitted lets the API infer/preserve)")
	c.Flags().StringVar(&f.comment, "comment", "", "comment")
	c.Flags().StringVar(&f.respUser, "responsible", "", "responsible user UUID")
	c.Flags().StringArrayVar(&f.objects, "object", nil, "rented object UUID (repeatable)")
	c.Flags().BoolVar(&f.notify, "notify", false, "send notifications for this rental case (--notify=false disables them)")
	registerTagFlags(c, &f.tags, &f.clearTags)
}

func (f *rentalInputFlags) body(a *App, cmd *cobra.Command) (map[string]any, error) {
	body, err := input.Body(f.data, f.sets, a.io.In)
	if err != nil {
		return nil, err
	}
	fl := cmd.Flags()
	for flag, key := range map[string]string{"title": "title", "issue-date": "issue_date", "due-date": "due_date", "issue-at": "issue_at", "due-at": "due_at", "comment": "comment", "responsible": "responsible_user_uuid"} {
		if fl.Changed(flag) {
			v, _ := fl.GetString(flag)
			body[key] = v
		}
	}
	if fl.Changed("is-full-day") {
		body["is_full_day"] = f.isFullDay
	}
	for _, key := range []string{"issue_at", "due_at"} {
		if value, ok := body[key].(string); ok {
			if _, err := time.Parse(time.RFC3339, value); err != nil {
				return nil, exitcode.Usagef("%s must be an RFC 3339 timestamp including timezone", key)
			}
		}
	}
	if fl.Changed("renter") {
		typ, val, ok := strings.Cut(f.renter, ":")
		if !ok || (typ != "user" && typ != "plain") || val == "" {
			return nil, exitcode.Usagef(`--renter must be "user:<user-uuid>" or "plain:<name>"`)
		}
		body["renter"] = map[string]string{"type": typ, "value": val}
	}
	if fl.Changed("object") {
		body["references"] = assetRefs(f.objects)
	}
	if fl.Changed("notify") {
		body["notify"] = f.notify
	}
	if err := applyTags(fl, body, f.tags, f.clearTags); err != nil {
		return nil, err
	}
	if len(body) == 0 {
		return nil, usageNoBody()
	}
	return body, nil
}

// rentalStatuses are the statuses a user can set; the overdue ones are set by the server.
var rentalStatuses = []string{
	string(models.RentalCaseStatusRequested), string(models.RentalCaseStatusConfirmed),
	string(models.RentalCaseStatusBorrowed), string(models.RentalCaseStatusCompleted),
	string(models.RentalCaseStatusRejected),
}

func (a *App) rentalCasesCmd() *cobra.Command {
	c := &cobra.Command{Use: "rental-cases", Aliases: []string{"rental-case", "rentals"}, Short: "Manage rental cases"}

	var lf listflags.Flags
	list := &cobra.Command{
		Use:   "list",
		Short: "List rental cases",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := lf.ListOptions()
			if err != nil {
				return err
			}
			cl, err := a.Client()
			if err != nil {
				return err
			}
			if lf.All {
				return streamAll(a, cl.RentalCasesAll(cmd.Context(), opts))
			}
			items, err := cl.RentalCasesList(cmd.Context(), opts)
			if err != nil {
				return err
			}
			return a.print(items)
		},
	}
	lf.Register(list.Flags(), true)

	get := &cobra.Command{
		Use:   "get <uuid>",
		Short: "Get a rental case",
		Args:  cobra.ExactArgs(1),
		RunE: a.show(func(ctx context.Context, cl *client.Client, args []string) (any, error) {
			return cl.RentalCaseGet(ctx, args[0])
		}),
	}

	var cf rentalInputFlags
	create := &cobra.Command{
		Use:   "create",
		Short: "Create a rental case",
		Long: `Create a rental case. The API requires a title, a renter, at least one
object, issue and due dates, and a responsible user. For timed rentals, also give
--issue-at and --due-at as RFC 3339 timestamps and optionally --is-full-day=false.
The return timestamp is exclusive. Objects that cannot be reserved are left out of
the rental case; they are listed as skipped_object_uuids and the exit code is 8.`,
		Example: `  seventhings rental-cases create --title "Beamer for workshop" --renter user:<user-uuid> \
    --object <object-uuid> --issue-date 2026-10-01 --due-date 2026-10-08 --responsible <user-uuid>`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := cf.body(a, cmd)
			if err != nil {
				return err
			}
			var in models.CreateRentalCase
			if err := input.Decode(body, &in); err != nil {
				return err
			}
			// The API requires all of these although the schema suggests otherwise.
			switch {
			case in.Title == "":
				return exitcode.Usagef("--title is required")
			case in.Renter == nil:
				return exitcode.Usagef(`--renter is required ("user:<user-uuid>" or "plain:<name>")`)
			case len(in.References) == 0:
				return exitcode.Usagef("at least one --object is required")
			case in.IssueDate == "" || in.DueDate == "":
				return exitcode.Usagef("--issue-date and --due-date are required")
			case in.ResponsibleUserUUID == "":
				return exitcode.Usagef("--responsible (user UUID) is required")
			}
			if in.References == nil {
				in.References = []models.RentalCaseReferenceInput{}
			}
			if in.Attachments == nil {
				in.Attachments = []string{}
			}
			cl, err := a.Client()
			if err != nil {
				return err
			}
			res, err := cl.RentalCaseCreateWithResult(cmd.Context(), in)
			if err != nil {
				return err
			}
			if len(res.SkippedObjectUUIDs) == 0 {
				return a.done("Created rental case "+res.UUID, map[string]any{"uuid": res.UUID, "skipped_object_uuids": []string{}})
			}
			// Some objects were not reservable: report them and signal partial success.
			if err := a.printer.Print(map[string]any{"uuid": res.UUID, "skipped_object_uuids": res.SkippedObjectUUIDs}); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(a.io.Err, "rental case %s created without %d unavailable object(s): %s\n",
				res.UUID, len(res.SkippedObjectUUIDs), strings.Join(res.SkippedObjectUUIDs, ", "))
			return &exitcode.PartialError{}
		},
	}
	cf.register(create)

	var uf rentalInputFlags
	var status string
	update := &cobra.Command{
		Use:   "update <uuid>",
		Short: "Update a rental case (fields not given keep their current values)",
		Long: `Update a rental case, preserving omitted fields.

--status moves the case along its workflow. The API allows only these moves:
  confirmed  from requested or rejected
  borrowed   from confirmed or pickup_overdue
  completed  from borrowed or return_overdue
  rejected   from requested, confirmed or pickup_overdue
  requested  from any status`,
		Example: `  seventhings rental-cases update <uuid> --status confirmed`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("status") {
				if !slices.Contains(rentalStatuses, status) {
					return exitcode.Usagef("--status must be one of %s", strings.Join(rentalStatuses, ", "))
				}
				uf.sets = append(uf.sets, "status="+status)
			}
			body, err := uf.body(a, cmd)
			if err != nil {
				return err
			}
			cl, err := a.Client()
			if err != nil {
				return err
			}
			cur, err := cl.RentalCaseGet(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			var in models.UpdateRentalCase
			if err := input.Merge(cur, body, &in, input.RentalCaseFixup(body)); err != nil {
				return err
			}
			if in.Renter == nil {
				return exitcode.Usagef(`--renter is required ("user:<user-uuid>" or "plain:<name>")`)
			}
			if in.Attachments == nil {
				in.Attachments = []string{}
			}
			if err := cl.RentalCaseUpdate(cmd.Context(), args[0], in); err != nil {
				return err
			}
			return a.done("Updated rental case "+args[0], map[string]any{"uuid": args[0], "updated": true})
		},
	}
	uf.register(update)
	update.Flags().StringVar(&status, "status", "", "new status: "+strings.Join(rentalStatuses, ", "))

	c.AddCommand(list, get, write(create), write(update),
		a.uuidActionCmd("delete", "Delete a rental case", "rental case", "Deleted", true, (*client.Client).RentalCaseDelete),
		a.historyCmd("rental case", func(c *client.Client, ctx context.Context, uuid string, o *models.HistoryListOptions) (any, error) {
			return c.RentalCaseHistory(ctx, uuid, o)
		}),
	)
	return c
}
