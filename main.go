//go:build !testcover

package main

import (
	"context"

	"github.com/infinity6-ai/execllel/cmdexecllel"
)

func main() {
        ctx := context.Background()
        rootCmd := cmdexecllel.Prepare(ctx)
        cmdexecllel.Execute(ctx, rootCmd)
}
