package cmd

import (
	"context"

	"github.com/SeventhingsCompany/customer-api-go/models"
	"github.com/spf13/cobra"
)

// pageFlags are the page/per-page/all flags of endpoints without filters.
type pageFlags struct {
	page, perPage int
	all           bool
}

func (f *pageFlags) register(c *cobra.Command) {
	c.Flags().IntVar(&f.page, "page", 0, "page number (1-based)")
	c.Flags().IntVar(&f.perPage, "per-page", 0, "page size")
	c.Flags().BoolVar(&f.all, "all", false, "fetch every page (streams NDJSON in JSON mode)")
}

func (f *pageFlags) options() *models.PageOptions {
	return &models.PageOptions{Page: f.page, PerPage: f.perPage}
}

func (a *App) categoriesCmd() *cobra.Command {
	c := &cobra.Command{Use: "categories", Aliases: []string{"category"}, Short: "List object categories (read-only)"}

	var pf pageFlags
	list := &cobra.Command{
		Use:   "list",
		Short: "List categories",
		Long:  "List the instance's object categories, which CATEGORY fields refer to.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, err := a.Client()
			if err != nil {
				return err
			}
			if pf.all {
				return streamAll(a, pageSeq(cmd.Context(), pf.perPage, func(ctx context.Context, page, per int) ([]models.Category, bool, error) {
					res, err := cl.CategoriesList(ctx, &models.PageOptions{Page: page, PerPage: per})
					if err != nil {
						return nil, false, err
					}
					return res.Items, page*per >= res.Total, nil
				}))
			}
			res, err := cl.CategoriesList(cmd.Context(), pf.options())
			if err != nil {
				return err
			}
			return a.print(res.Items)
		},
	}
	pf.register(list)
	c.AddCommand(list)
	return c
}
