package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/SeventhingsCompany/customer-api-cli/internal/exitcode"
	"github.com/SeventhingsCompany/customer-api-go/client"
	"github.com/SeventhingsCompany/customer-api-go/models"
	"github.com/spf13/cobra"
)

// objectCommentsCmd is `objects comments`.
func (a *App) objectCommentsCmd() *cobra.Command {
	c := &cobra.Command{Use: "comments", Aliases: []string{"comment"}, Short: "Read and write comments on an object"}

	var pf pageFlags
	list := &cobra.Command{
		Use:   "list <object-uuid>",
		Short: "List an object's comments",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, err := a.Client()
			if err != nil {
				return err
			}
			if pf.all {
				return streamAll(a, pageSeq(cmd.Context(), pf.perPage, func(ctx context.Context, page, per int) ([]models.ObjectComment, bool, error) {
					res, err := cl.ObjectCommentsList(ctx, args[0], &models.PageOptions{Page: page, PerPage: per})
					if err != nil {
						return nil, false, err
					}
					return res.Items, page*per >= res.Total, nil
				}))
			}
			res, err := cl.ObjectCommentsList(cmd.Context(), args[0], pf.options())
			if err != nil {
				return err
			}
			return a.print(res.Items)
		},
	}
	pf.register(list)

	var text string
	create := &cobra.Command{
		Use:     "create <object-uuid> --text <text>",
		Short:   "Write a comment on an object",
		Example: `  seventhings objects comments create <object-uuid> --text "Screen cracked, sent for repair"`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(text) == "" {
				return exitcode.Usagef("--text is required and must not be empty")
			}
			cl, err := a.Client()
			if err != nil {
				return err
			}
			uuid, err := cl.ObjectCommentCreate(cmd.Context(), args[0], models.ObjectCommentInput{Text: text})
			if err != nil {
				return err
			}
			return a.done("Created comment "+uuid, map[string]any{"uuid": uuid, "object": args[0]})
		},
	}
	create.Flags().StringVar(&text, "text", "", "comment text")

	c.AddCommand(list, write(create),
		a.commentActionCmd("delete", "Delete a comment", "Deleted", true, (*client.Client).ObjectCommentDelete),
		a.commentActionCmd("resolve", "Mark a comment as resolved", "Resolved", false, (*client.Client).ObjectCommentResolve),
		a.commentActionCmd("reopen", "Reopen a resolved comment", "Reopened", false, (*client.Client).ObjectCommentReopen),
	)
	return c
}

func (a *App) commentActionCmd(verb, short, past string, isDestructive bool,
	fn func(*client.Client, context.Context, string, string) error,
) *cobra.Command {
	c := &cobra.Command{
		Use:   verb + " <object-uuid> <comment-uuid>",
		Short: short,
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if isDestructive {
				if err := a.confirm(fmt.Sprintf("%s comment %s of object %s", verb, args[1], args[0])); err != nil {
					return err
				}
			}
			cl, err := a.Client()
			if err != nil {
				return err
			}
			if err := fn(cl, cmd.Context(), args[0], args[1]); err != nil {
				return err
			}
			return a.done(fmt.Sprintf("%s comment %s", past, args[1]),
				map[string]any{"uuid": args[1], "object": args[0], strings.ToLower(past): true})
		},
	}
	if isDestructive {
		return destructive(c)
	}
	return write(c)
}
