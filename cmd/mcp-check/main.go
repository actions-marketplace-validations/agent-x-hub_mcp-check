package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	check "github.com/agent-x-hub/mcp-check"
)

func main() {
	code, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "mcp-check: %q\n", err.Error())
		os.Exit(2)
	}
	os.Exit(code)
}

func run(args []string) (int, error) {
	if len(args) == 0 || args[0] == "help" {
		fmt.Println("mcp-check snapshot URL | check [-base FILE] [-max-tokens N] [-strict] FILE_OR_URL | bench -model ID -endpoint LOCAL_CHAT_URL SUITE.json")
		return 0, nil
	}
	if args[0] == "bench" {
		return benchmark(args[1:])
	}
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	base := flags.String("base", "", "approved snapshot")
	limit := flags.Int("max-tokens", 0, "estimated context budget (0 disables)")
	strict := flags.Bool("strict", false, "fail on any contract change")
	if err := flags.Parse(args[1:]); err != nil {
		return 2, err
	}
	if (args[0] != "check" && args[0] != "snapshot") || flags.NArg() != 1 || *limit < 0 {
		return 2, errors.New("expected check or snapshot and one source (see help)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	c, err := check.Load(ctx, flags.Arg(0))
	if err != nil {
		return 2, err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if args[0] == "snapshot" {
		return 0, enc.Encode(c)
	}
	tokens := c.Tokens()
	result := map[string]any{"tools": len(c.Tools), "estimated_tokens": tokens, "snapshot": c.ID()}
	fail := len(c.Tools) == 0 || (*limit > 0 && tokens > *limit)
	result["over_budget"] = *limit > 0 && tokens > *limit
	missing := []string{}
	for _, tool := range c.Tools {
		if tool.Description == "" {
			missing = append(missing, tool.Name)
		}
	}
	result["missing_descriptions"] = missing
	if *base != "" {
		before, err := check.Load(ctx, *base)
		if err != nil {
			return 2, err
		}
		changes := check.Diff(before, c)
		result["changes"] = changes
		result["token_delta"] = tokens - before.Tokens()
		for _, ch := range changes {
			if ch.Breaking || *strict {
				fail = true
			}
		}
	}
	result["passed"] = !fail
	code := 0
	if fail {
		code = 1
	}
	return code, enc.Encode(result)
}
