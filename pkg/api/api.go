package api

import (
	"encoding/json"
	"encoding/hex"
	"errors"

	"github.com/google/uuid"
)

var (
	ErrUnexpectedStatus = errors.New("unexpected status")

	ErrInvalidEditToken = errors.New("invalid edit token")
)

const (
	ResponseStatusSuccess = "success"
	ResponseStatusError = "error"
)

type EditToken [32]byte

func NewEditToken(s string) (EditToken, error) {
	h, err := hex.DecodeString(s)
	if err != nil {
		return EditToken{}, ErrInvalidEditToken
	}

	if len(h) != 32 {
		return EditToken{}, ErrInvalidEditToken
	}

	var token [32]byte
	copy(token[:], h)

	return EditToken(token), nil
}

type Response interface {
	responseMarker()
}

type ErrorResponse struct {
	Message string `json:"message"`
}

type transientErrorResponse struct {
	Status string `json:"status"`
	Message string `json:"message"`
}

func (res ErrorResponse) MarshalJSON() ([]byte, error) {
	return json.Marshal(transientErrorResponse{
		Status: ResponseStatusError,
		Message: res.Message,
	})
}

func (res *ErrorResponse) UnmarshalJSON(data []byte) error {
	var transient transientErrorResponse
	if err := json.Unmarshal(data, &transient); err != nil {
		return err
	}

	res.Message = transient.Message

	return nil
}

type SuccessResponse[T SuccessResponseData] struct {
	Response T `json:"response"`
}

func (SuccessResponse[T]) responseMarker() {}

type transientSuccessResponse[T SuccessResponseData] struct {
	Status string `json:"status"`
	Response T `json:"response"`
}

func (res SuccessResponse[T]) MarshalJSON() ([]byte, error) {
	return json.Marshal(transientSuccessResponse[T] {
		Status: ResponseStatusSuccess,
		Response: res.Response,
	})
}

func (res *SuccessResponse[T]) UnmarshalJSON(data []byte) error {
	var transient transientSuccessResponse[T]
	if err := json.Unmarshal(data, &transient); err != nil {
		return err
	}

	if (transient.Status != ResponseStatusSuccess) {
		return ErrUnexpectedStatus
	}

	res.Response = transient.Response

	return nil
}

type SuccessResponseData interface {
	successResponseDataMarker()
}

type OwnedMarkGroupResponse struct {
	Group MarkGroup `json:"group"`
	EditToken [32]byte `json:"edit_token"`
}

func (OwnedMarkGroupResponse) successResponseDataMarker() {}

type transientOwnedMarkGroupResponse struct {
	Group MarkGroup `json:"group"`
	EditToken string `json:"edit_token"`
}

func (r OwnedMarkGroupResponse) MarshalJSON() ([]byte, error) {
	transient := transientOwnedMarkGroupResponse{
		Group: r.Group,
		EditToken: hex.EncodeToString(r.EditToken[:]),
	}
	return json.Marshal(transient)
}

func (r *OwnedMarkGroupResponse) UnmarshalJSON(data []byte) error {
	var transient transientOwnedMarkGroupResponse
	if err := json.Unmarshal(data, &transient); err != nil {
		return err
	}

	editToken, err := NewEditToken(transient.EditToken)
	if err != nil {
		return err
	}

	r.Group = transient.Group
	r.EditToken = editToken

	return nil
}

type MarkGroupResponse struct {
	Group MarkGroup `json:"group"`
	Editable bool `json:"editable"`
}

func (MarkGroupResponse) successResponseDataMarker() {}

type MarkResponse struct {
	Mark Mark `json:"mark"`
}

func (MarkResponse) successResponseDataMarker() {}

type MarkGroup struct {
	ID uuid.UUID `json:"id"`
	Name string `json:"name"`
	Marks []Mark `json:"marks"`
}

type RequestMarkGroup struct {
	Name string `json:"name"`
	Marks []RequestMark `json:"marks"`
}

type Mark struct {
	ID uuid.UUID `json:"id"`
	Latitude float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Description string `json:"description"`
}

type RequestMark struct {
	Latitude float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Description string `json:"description"`
}
