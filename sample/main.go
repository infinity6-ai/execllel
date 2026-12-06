//go:build !testcover

package main

import (
	"context"

	"github.com/infinity6-ai/execllel/sample/internal/sample"
)

func main() {
	ctx := context.Background()
	rootCmd := sample.Prepare(ctx)
	sample.Execute(rootCmd)
}
