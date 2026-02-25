package main

import (
	"context"

	"github.com/spf13/cobra"
	"github.com/steipete/wacli/internal/api"
)

func newServeCmd(flags *rootFlags) *cobra.Command {
	var port int

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start Web UI and API server",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := withTimeout(context.Background(), flags)
			defer cancel()

			a, lk, err := newApp(ctx, flags, false, false)
			if err != nil {
				return err
			}
			defer closeApp(a, lk)

			srv := api.NewServer(a)
			return srv.Start(port)
		},
	}

	cmd.Flags().IntVarP(&port, "port", "p", 8080, "server port")
	return cmd
}
