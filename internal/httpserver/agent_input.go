package httpserver

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"reflect"

	"dateme/internal/service"
)

func decodeAgentJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	invalid := agentFailure("invalid_request", 400)
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return invalid
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32*1024))
	if err != nil || !bytes.HasPrefix(bytes.TrimSpace(body), []byte("{")) {
		return invalid
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		return invalid
	}
	return nil
}

func agentWrite[T any](method, path, scope, operation string, bind func(*http.Request, T) (service.Command, error)) agentRoute {
	return agentRoute{method: method, path: path, scope: scope, operation: operation,
		input: reflect.TypeFor[T](), output: "WriteResult",
		decode: func(w http.ResponseWriter, r *http.Request) (service.Command, error) {
			var input T
			if err := decodeAgentJSON(w, r, &input); err != nil {
				return service.Command{}, err
			}
			return bind(r, input)
		},
	}
}

type activityFields struct {
	Title string `json:"title"`
	Start string `json:"start" schema:"date-time"`
	End   string `json:"end" schema:"date-time"`
	Place string `json:"place,omitempty"`
	Notes string `json:"notes,omitempty"`
}

func (in activityFields) command() service.Command {
	return service.Command{Title: in.Title, Start: in.Start, End: in.End, Place: in.Place, Notes: in.Notes}
}

type visibilityFields struct {
	PublishName *bool    `json:"publish_name,omitempty"`
	PublicName  string   `json:"public_name,omitempty"`
	DetailUsers []string `json:"detail_users,omitempty"`
}

type activityRequest struct {
	activityFields
	visibilityFields
}

func createActivityInput(_ *http.Request, in activityRequest) (service.Command, error) {
	c := in.activityFields.command()
	if in.PublishName != nil {
		c.PublishName = *in.PublishName
	}
	c.PublicName, c.DetailUsers = in.PublicName, in.DetailUsers
	return c, nil
}

type visibilityRequest struct {
	PublishName *bool    `json:"publish_name"`
	PublicName  string   `json:"public_name,omitempty"`
	DetailUsers []string `json:"detail_users"`
}

func visibilityInput(r *http.Request, in visibilityRequest) (service.Command, error) {
	if in.PublishName == nil || in.DetailUsers == nil {
		return service.Command{}, agentFailure("invalid_request", 400)
	}
	return service.Command{ID: r.PathValue("activity_id"), PublishName: *in.PublishName,
		PublicName: in.PublicName, DetailUsers: in.DetailUsers}, nil
}

type defaultHoursRequest struct {
	Enabled *bool  `json:"enabled"`
	Start   string `json:"start"`
	End     string `json:"end"`
}

func defaultHoursInput(_ *http.Request, in defaultHoursRequest) (service.Command, error) {
	if in.Enabled == nil {
		return service.Command{}, agentFailure("invalid_request", 400)
	}
	return service.Command{DefaultAvailability: &service.HoursPreference{Enabled: *in.Enabled, Start: in.Start, End: in.End}}, nil
}

type dateHoursRequest struct {
	Mode  string `json:"mode" enum:"custom,closed"`
	Start string `json:"start,omitempty"`
	End   string `json:"end,omitempty"`
}

func dateHoursInput(r *http.Request, in dateHoursRequest) (service.Command, error) {
	if in.Mode != "custom" && in.Mode != "closed" {
		return service.Command{}, agentFailure("invalid_request", 400)
	}
	return service.Command{Day: r.PathValue("day"), Mode: in.Mode, Start: in.Start, End: in.End}, nil
}

type bookingRequest struct {
	Owner string `json:"owner"`
	activityFields
}

func createBookingInput(_ *http.Request, in bookingRequest) (service.Command, error) {
	c := in.activityFields.command()
	if in.Owner == "" {
		return service.Command{}, agentFailure("invalid_request", 400)
	}
	c.Owner = in.Owner
	return c, nil
}

type decisionRequest struct {
	Accept *bool `json:"accept"`
}

func decisionInput(r *http.Request, target string, in decisionRequest) (service.Command, error) {
	if in.Accept == nil {
		return service.Command{}, agentFailure("invalid_request", 400)
	}
	return service.Command{ID: r.PathValue(target), Accept: *in.Accept}, nil
}

func bookingDecisionInput(r *http.Request, in decisionRequest) (service.Command, error) {
	return decisionInput(r, "booking_id", in)
}

func proposalDecisionInput(r *http.Request, in decisionRequest) (service.Command, error) {
	return decisionInput(r, "proposal_id", in)
}

func withdrawalInput(r *http.Request, _ struct{}) (service.Command, error) {
	return service.Command{ID: r.PathValue("booking_id")}, nil
}

type proposalRequest struct {
	Kind   string `json:"kind" enum:"change,cancel"`
	Start  string `json:"start,omitempty" schema:"date-time"`
	End    string `json:"end,omitempty" schema:"date-time"`
	Reason string `json:"reason,omitempty"`
}

func proposalInput(r *http.Request, in proposalRequest) (service.Command, error) {
	return service.Command{Booking: r.PathValue("booking_id"), Kind: in.Kind,
		Start: in.Start, End: in.End, Reason: in.Reason}, nil
}

type markNoticeRequest struct {
	ID  string `json:"id,omitempty"`
	All bool   `json:"all,omitempty"`
}

func markNoticeInput(_ *http.Request, in markNoticeRequest) (service.Command, error) {
	if (in.ID != "") == in.All {
		return service.Command{}, agentFailure("invalid_request", 400)
	}
	return service.Command{ID: in.ID, All: in.All}, nil
}
