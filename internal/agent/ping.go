package agent

import (
	"context"
	"errors"

	"github.com/diegolanda/learnpath/internal/app"
)

var errNotOK = errors.New(`the answer must be {"ok":true}`)

type pingAnswer struct {
	OK bool `json:"ok"`
}

func (a *Agent) Ping(ctx context.Context) (app.Outcome, error) {
	res, err := ask(ctx, a, task[pingAnswer]{
		name:   "ping",
		prompt: `Reply with {"ok":true}. ` + replyRule,
		accept: func(answer pingAnswer) (pingAnswer, []string, error) {
			if !answer.OK {
				return answer, nil, errNotOK
			}
			return answer, nil, nil
		},
	})
	if err != nil {
		return app.Outcome{}, err
	}
	return res.outcome, nil
}

func (a *Agent) UseRulesOnly(on bool) {
	a.rulesOnly.Store(on)
}
