package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/PapilioVPN/xray-node/internal/config"
)

func checkConfig(ctx context.Context, args []string, out, stderr io.Writer) int {
	flags := flag.NewFlagSet("xray-node check-config", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var input config.Input
	flags.StringVar(&input.Binary, "xray", "", "absolute path to the native Xray executable")
	flags.Func("config", "absolute config path (repeat to merge in the supplied order)", func(path string) error {
		input.Files = append(input.Files, path)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || input.Binary == "" || len(input.Files) == 0 {
		fmt.Fprintln(stderr, "expected --xray and at least one --config, with no positional arguments")
		return 2
	}

	report, err := config.Check(ctx, input)
	if report.Diagnostics != "" {
		fmt.Fprintln(stderr, report.Diagnostics)
	}
	if report.Truncated {
		fmt.Fprintln(stderr, "native diagnostics truncated")
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := fmt.Fprintln(out, "configuration accepted"); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
