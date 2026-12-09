package agent

import (
	"context"
	"fmt"
	"os/exec"
)

type Mode string

const (
	ModeOff    Mode = "off"
	ModeAuto   Mode = "auto"
	ModeClaude Mode = "claude"
	ModeCodex  Mode = "codex"
	ModeAPI    Mode = "api"
)

func ParseMode(s string) (Mode, error) {
	switch m := Mode(s); m {
	case ModeOff, ModeAuto, ModeClaude, ModeCodex, ModeAPI:
		return m, nil
	}
	return "", fmt.Errorf("llm mode %q: want off, auto, claude, codex or api", s)
}

type Setup struct {
	Mode      Mode
	ForceFail bool
	APIKey    string
	APIModel  string
	Installed func(binary string) bool
}

func SetupFromEnv(mode Mode, getenv func(string) string) Setup {
	return Setup{
		Mode:      mode,
		ForceFail: getenv("LEARNPATH_FAIL_LLM") == "1",
		APIKey:    getenv("ANTHROPIC_API_KEY"),
		APIModel:  getenv("LEARNPATH_API_MODEL"),
	}
}

func Providers(s Setup) []Provider {
	var list []Provider
	switch s.Mode {
	case ModeClaude:
		list = []Provider{ClaudeCLI{}}
	case ModeCodex:
		list = []Provider{CodexCLI{}}
	case ModeAPI:
		list = []Provider{s.api()}
	case ModeAuto:
		list = s.available()
	}
	if s.ForceFail {
		return forcedFailures(s.Mode, list)
	}
	return list
}

func (s Setup) available() []Provider {
	installed := s.Installed
	if installed == nil {
		installed = onPath
	}
	var list []Provider
	if installed("claude") {
		list = append(list, ClaudeCLI{})
	}
	if installed("codex") {
		list = append(list, CodexCLI{})
	}
	if s.APIKey != "" {
		list = append(list, s.api())
	}
	return list
}

func (s Setup) api() AnthropicAPI {
	return AnthropicAPI{Key: s.APIKey, Model: s.APIModel}
}

func onPath(binary string) bool {
	_, err := exec.LookPath(binary)
	return err == nil
}

func forcedFailures(mode Mode, selected []Provider) []Provider {
	if mode == ModeAuto {
		selected = []Provider{ClaudeCLI{}, CodexCLI{}, AnthropicAPI{}}
	}
	out := make([]Provider, 0, len(selected))
	for _, p := range selected {
		out = append(out, failing{name: p.Name()})
	}
	return out
}

type failing struct{ name string }

func (f failing) Name() string { return f.name }

func (f failing) Complete(context.Context, string) (string, error) {
	return "", ErrForced
}
