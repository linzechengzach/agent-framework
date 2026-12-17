package mind

import (
	"context"
	"testing"

	"github.com/linzechengzach/agent-framework/model"
)

func TestStructuredEstimate(t *testing.T) {
	for i, text := range []string{
		`{"belief":"","desire":"draft","intention":"ask","confidence":0.3,"receptivity":0.5,"valence":-0.1}`,
		`{"belief":"","desire":"draft","intention":"ask","confidence":1.3,"receptivity":0.5,"valence":-0.1}`,
		`{"belief":"","desire":"draft","intention":"ask","confidence":null,"receptivity":0.5,"valence":0}`,
		`{}`, `invalid`} {
		e := ModelEstimator{Model: model.Func(func(_ context.Context, m []model.Message, d []model.Definition) (model.Message, error) {
			if len(d) != 0 || len(m) != 2 || m[1].Role != "user" {
				t.Fatal("estimator call")
			}
			return model.Text("assistant", text), nil
		})}
		s, err := e.Estimate(context.Background(), Observation{Input: "draft"})
		if (i == 0) != (err == nil) {
			t.Fatal(i, s, err)
		}
	}
}
