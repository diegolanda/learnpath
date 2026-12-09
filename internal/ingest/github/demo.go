package github

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
)

const DemoUsername = "ana-rojas-demo"

//go:embed demo_api.json
var demoAPI []byte

type FixtureClient struct {
	answers map[string]json.RawMessage
}

func NewDemoClient() (FixtureClient, error) {
	return ParseFixture(demoAPI)
}

func ParseFixture(data []byte) (FixtureClient, error) {
	var answers map[string]json.RawMessage
	if err := json.Unmarshal(data, &answers); err != nil {
		return FixtureClient{}, fmt.Errorf("read GitHub fixture: %w", err)
	}
	return FixtureClient{answers: answers}, nil
}

func (c FixtureClient) Name() string {
	return "demo data"
}

func (c FixtureClient) Get(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	answer, ok := c.answers[path]
	if !ok {
		return nil, errNotFound
	}
	return answer, nil
}
