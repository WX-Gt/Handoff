package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"text/template"
)

//go:embed prompt-specs.json
var promptJSON []byte

type promptSpec struct {
	Label        string
	Offline      string
	DefaultAgent string
	Template     string
	parsed       *template.Template
}

var promptSpecs = func() map[string]promptSpec {
	var specs map[string]promptSpec
	if err := json.Unmarshal(promptJSON, &specs); err != nil {
		panic(err)
	}
	for lane, spec := range specs {
		spec.parsed = template.Must(template.New(lane).Parse(spec.Template))
		specs[lane] = spec
	}
	return specs
}()

type promptFields struct{ Title, Criteria, Memory, Feedback, Base string }

func (spec promptSpec) render(fields promptFields) (*bytes.Buffer, error) {
	var buf bytes.Buffer
	err := spec.parsed.Execute(&buf, fields)
	return &buf, err
}

type PromptPlan struct {
	Scene        string `json:"scene"`
	Instructions string `json:"instructions"`
	Constraints  string `json:"constraints"`
	Template     string `json:"template,omitempty"`
}

func (spec promptSpec) renderTask(t Task, fields promptFields) (*bytes.Buffer, error) {
	plan := t.PromptPlan
	if plan == nil {
		return spec.render(fields)
	}
	// Only the server-owned template is evaluated. Authored blocks are literal text.
	parsed, err := template.New("published").Parse(plan.Template)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err = parsed.Execute(&b, fields); err != nil {
		return nil, err
	}
	b.WriteString("\n\n场景：" + plan.Scene + "\n执行要求：" + plan.Instructions)
	if plan.Constraints != "" {
		b.WriteString("\n补充约束：" + plan.Constraints)
	}
	return &b, nil
}
