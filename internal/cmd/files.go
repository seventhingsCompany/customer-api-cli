package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/SeventhingsCompany/customer-api-cli/internal/exitcode"
	"github.com/SeventhingsCompany/customer-api-cli/internal/listflags"
	"github.com/SeventhingsCompany/customer-api-go/client"
	"github.com/SeventhingsCompany/customer-api-go/models"
	"github.com/spf13/cobra"
)

func (a *App) filesCmd() *cobra.Command {
	c := &cobra.Command{Use: "files", Aliases: []string{"file"}, Short: "Upload, inspect and download files"}

	var lf listflags.Flags
	list := &cobra.Command{
		Use:   "list",
		Short: "List files (paginated)",
		Long:  "List files. --filter works on uuid, name, type, size and created_at; the API cannot sort files.",
		Example: `  seventhings files list --filter 'name like invoice' --per-page 20
  seventhings files list --filter 'type = application/pdf' --all`,
		Args: cobra.NoArgs,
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
				return streamAll(a, pageSeq(cmd.Context(), lf.PerPage, func(ctx context.Context, page, per int) ([]models.File, bool, error) {
					o := *opts
					o.Page, o.PerPage = page, per
					res, err := cl.FilesListPaged(ctx, &o)
					if err != nil {
						return nil, false, err
					}
					return res.Items, page*per >= res.Total, nil
				}))
			}
			res, err := cl.FilesListPaged(cmd.Context(), opts)
			if err != nil {
				return err
			}
			return a.print(res.Items)
		},
	}
	lf.RegisterUnsorted(list.Flags())

	get := &cobra.Command{
		Use:   "get <uuid>",
		Short: "Get file metadata",
		Args:  cobra.ExactArgs(1),
		RunE: a.show(func(ctx context.Context, cl *client.Client, args []string) (any, error) {
			return cl.FileGet(ctx, args[0])
		}),
	}

	var name string
	upload := &cobra.Command{
		Use:   "upload <path>",
		Short: "Upload a file; prints its UUID for use with `objects files add`",
		Example: `  seventhings files upload manual.pdf
  uuid=$(seventhings files upload photo.jpg --jq .uuid --raw)`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := os.Open(args[0])
			if err != nil {
				return exitcode.Usagef("open %s: %v", args[0], err)
			}
			defer func() { _ = f.Close() }()
			if name == "" {
				name = filepath.Base(args[0])
			}
			cl, err := a.Client()
			if err != nil {
				return err
			}
			uuid, err := cl.FileUpload(cmd.Context(), name, f)
			if err != nil {
				return err
			}
			return a.done(fmt.Sprintf("Uploaded %s as %s", name, uuid), map[string]any{"uuid": uuid, "name": name})
		},
	}
	upload.Flags().StringVar(&name, "name", "", "file name to store (default: base name of path)")

	download := func(use, short string, fn func(*client.Client, context.Context, string) ([]byte, error)) *cobra.Command {
		var out string
		var overwrite bool
		var width, height int
		d := &cobra.Command{
			Use:   use + " <uuid> --out <path|->",
			Short: short,
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				if out == "" {
					return exitcode.Usagef("--out is required (a file path, or - for stdout)")
				}
				sized := cmd.Flags().Changed("width") || cmd.Flags().Changed("height")
				if sized && (width < 1 || width > 2000 || height < 1 || height > 2000) {
					return exitcode.Usagef("--width and --height must both be given, between 1 and 2000 pixels")
				}
				cl, err := a.Client()
				if err != nil {
					return err
				}
				fetch := fn
				if sized {
					fetch = func(cl *client.Client, ctx context.Context, id string) ([]byte, error) {
						return cl.FileGetThumbnailWithSize(ctx, id, width, height)
					}
				}
				data, err := fetch(cl, cmd.Context(), args[0])
				if err != nil {
					return err
				}
				return a.writeBinary(data, out, overwrite, map[string]any{"uuid": args[0]})
			},
		}
		addOutFlag(d, &out, &overwrite)
		if use == "thumbnail" {
			d.Flags().IntVar(&width, "width", 0, "thumbnail width (1–2000 pixels; requires --height)")
			d.Flags().IntVar(&height, "height", 0, "thumbnail height (1–2000 pixels; requires --width)")
			d.Long = "Download a thumbnail, optionally fitted within --width × --height while preserving aspect ratio. New sizes are cached by the API; excess sizes may be rejected with HTTP 422."
		}
		return d
	}

	c.AddCommand(list, get, write(upload),
		download("download", "Download file contents", (*client.Client).FileGetData),
		download("thumbnail", "Download the file's thumbnail", (*client.Client).FileGetThumbnail),
	)
	return c
}

func (a *App) reportsCmd() *cobra.Command {
	c := &cobra.Command{Use: "reports", Aliases: []string{"report"}, Short: "Generate PDF reports"}

	templates := &cobra.Command{
		Use:   "templates",
		Short: "List report templates",
		Args:  cobra.NoArgs,
		RunE: a.show(func(ctx context.Context, cl *client.Client, _ []string) (any, error) {
			return cl.ReportTemplatesList(ctx)
		}),
	}

	var tmpl, out string
	var overwrite bool
	var objects []string
	create := &cobra.Command{
		Use:     "create --template <uuid> --object <uuid>... --out <file.pdf|->",
		Short:   "Render a PDF report for objects",
		Example: `  seventhings reports create --template <template-uuid> --object <uuid> --object <uuid> --out report.pdf`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if tmpl == "" || len(objects) == 0 {
				return exitcode.Usagef("--template and at least one --object are required")
			}
			if out == "" {
				return exitcode.Usagef("--out is required (a file path, or - for stdout)")
			}
			cl, err := a.Client()
			if err != nil {
				return err
			}
			pdf, err := cl.ReportCreate(cmd.Context(), models.CreateReport{ReportTemplateUUID: tmpl, ObjectUUIDs: objects})
			if err != nil {
				return err
			}
			return a.writeBinary(pdf, out, overwrite, map[string]any{"template": tmpl, "objects": len(objects)})
		},
	}
	create.Flags().StringVar(&tmpl, "template", "", "report template UUID (see `reports templates`)")
	create.Flags().StringSliceVar(&objects, "object", nil, "object UUID (repeatable or comma-separated)")
	addOutFlag(create, &out, &overwrite)

	c.AddCommand(templates, create)
	return c
}
