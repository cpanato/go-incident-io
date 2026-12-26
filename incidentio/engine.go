package incidentio

import "encoding/json"

// ParamBindingValue is a literal value, or a reference to a value in scope.
type ParamBindingValue struct {
	Literal   string `json:"literal,omitempty"`
	Reference string `json:"reference,omitempty"`
}

// ParamBinding binds a parameter to a single value or to a list of values.
type ParamBinding struct {
	Value      *ParamBindingValue   `json:"value,omitempty"`
	ArrayValue []*ParamBindingValue `json:"array_value,omitempty"`
}

// Condition compares a subject, such as "escalation.urgency", with its bindings.
//
// The API returns subjects and operations as objects with a label, but accepts
// plain strings. Condition handles both, so a condition that was read from the
// API can be sent back.
type Condition struct {
	Subject   string
	Operation string
	// ParamBindings are the values the operation compares the subject with.
	ParamBindings []*ParamBinding

	// SubjectLabel and OperationLabel are only set in responses.
	SubjectLabel   string
	OperationLabel string
}

type conditionPayload struct {
	Subject       string          `json:"subject"`
	Operation     string          `json:"operation"`
	ParamBindings []*ParamBinding `json:"param_bindings"`
}

// MarshalJSON encodes the condition in the format accepted by the API.
func (c Condition) MarshalJSON() ([]byte, error) {
	p := conditionPayload{Subject: c.Subject, Operation: c.Operation, ParamBindings: c.ParamBindings}
	if p.ParamBindings == nil {
		p.ParamBindings = []*ParamBinding{}
	}
	return json.Marshal(p)
}

// UnmarshalJSON decodes a condition in either the request or the response format.
func (c *Condition) UnmarshalJSON(data []byte) error {
	var raw struct {
		Subject       json.RawMessage `json:"subject"`
		Operation     json.RawMessage `json:"operation"`
		ParamBindings []*ParamBinding `json:"param_bindings"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	out := Condition{ParamBindings: raw.ParamBindings}
	var err error
	if out.Subject, out.SubjectLabel, err = decodeLabelled(raw.Subject); err != nil {
		return err
	}
	if out.Operation, out.OperationLabel, err = decodeLabelled(raw.Operation); err != nil {
		return err
	}
	*c = out
	return nil
}

// decodeLabelled decodes a plain string, or an object with a label and either a
// reference or a value.
func decodeLabelled(data json.RawMessage) (value, label string, err error) {
	if len(data) == 0 {
		return "", "", nil
	}
	if data[0] == '"' {
		err = json.Unmarshal(data, &value)
		return value, "", err
	}

	var obj struct {
		Label     string `json:"label"`
		Reference string `json:"reference"`
		Value     string `json:"value"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return "", "", err
	}
	if obj.Reference != "" {
		return obj.Reference, obj.Label, nil
	}
	return obj.Value, obj.Label, nil
}
