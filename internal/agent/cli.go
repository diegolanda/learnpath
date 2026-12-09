package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

const (
	killGrace    = time.Second
	maxCLIOutput = 4 << 20
)

var errOutputTooLarge = errors.New("output is larger than the limit")

type limitedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		return 0, errOutputTooLarge
	}
	return b.Buffer.Write(p)
}

func withoutAPIKey(env []string) []string {
	return slices.DeleteFunc(env, func(kv string) bool {
		return strings.HasPrefix(kv, "ANTHROPIC_API_KEY=")
	})
}

func runCLI(ctx context.Context, binary string, args []string, stdin string) ([]byte, error) {
	resolved, err := exec.LookPath(binary)
	if err != nil {
		return nil, fmt.Errorf("%w: %s is not installed or not on PATH", ErrUnavailable, binary)
	}
	workdir, err := os.MkdirTemp("", "learnpath-cli-*")
	if err != nil {
		return nil, fmt.Errorf("%w: create an empty working directory: %v", ErrFailed, err)
	}
	defer os.RemoveAll(workdir)
	cmd := exec.CommandContext(ctx, resolved, args...)
	cmd.Dir = workdir
	cmd.Env = withoutAPIKey(os.Environ())
	cmd.Stdin = strings.NewReader(stdin)
	cmd.WaitDelay = killGrace
	stdout := &limitedBuffer{limit: maxCLIOutput}
	stderr := &limitedBuffer{limit: maxCLIOutput}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err = cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return nil, fmt.Errorf("%w: exit code %d: %s", ErrFailed, exit.ExitCode(), snippet(stderr.Bytes()))
	}
	if err != nil {
		return nil, fmt.Errorf("%w: run %s: %v", ErrFailed, binary, err)
	}
	return stdout.Bytes(), nil
}
