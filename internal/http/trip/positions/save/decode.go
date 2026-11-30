package save

import (
	"bytes"
	"encoding/json"

	"github.com/midavuha1/go-course-lab/api"
	"github.com/midavuha1/go-course-lab/internal/domain/trip"
)

const fieldBody = "body"

func decode(raw []byte) (api.PositionData, error) {
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		return api.PositionData{}, &trip.ValidationError{Field: fieldBody, Reason: "must be a JSON object: " + err.Error()}
	}

	for _, k := range []string{"coordinates", "recorded_at"} {
		if v, ok := fields[k]; !ok || v == nil {
			return api.PositionData{}, &trip.ValidationError{Field: k, Reason: "is required"}
		}
	}
	p, ok := fields["coordinates"].(map[string]any)
	if !ok {
		return api.PositionData{}, &trip.ValidationError{Field: "coordinates", Reason: "must be an object"}
	}
	for _, f := range []string{"latitude", "longitude"} {
		if v, ok := p[f]; !ok || v == nil {
			return api.PositionData{}, &trip.ValidationError{Field: "coordinates." + f, Reason: "is required"}
		}
	}

	var body api.PositionData
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		return api.PositionData{}, &trip.ValidationError{Field: fieldBody, Reason: "is invalid: " + err.Error()}
	}
	return body, nil
}
