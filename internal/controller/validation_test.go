package controller

import (
	json "encoding/json/v2"
	"testing"

	"starter-echo/internal/helper"
)

func TestValidationErrorCodes(t *testing.T) {
	type request struct {
		Email    string   `json:"email" validate:"required,email"`
		Password string   `json:"password" validate:"min=15"`
		Name     string   `json:"name" validate:"max=3"`
		Amount   float64  `json:"amount" validate:"gte=1"`
		Quantity int      `json:"quantity" validate:"lte=10"`
		Count    int      `json:"count" validate:"gt=0"`
		Kind     string   `json:"kind" validate:"oneof=card bank"`
		Code     string   `json:"code" validate:"len=6"`
		Tags     []string `json:"tags" validate:"max=2"`
		Missing  string   `json:"missing" validate:"required"`
	}
	err := helper.NewRequestValidator().Validate(&request{
		Email:    "not-an-email",
		Password: "short",
		Name:     "long",
		Amount:   0.5,
		Quantity: 11,
		Count:    0,
		Kind:     "cash",
		Code:     "123",
		Tags:     []string{"a", "b", "c"},
	})
	apiErr, ok := validationError(err).(*apiError)
	if !ok || apiErr.status != 422 || apiErr.code != "VALIDATION_FAILED" {
		t.Fatalf("validationError = %#v", validationError(err))
	}
	got, err := json.Marshal(apiErr.details["fields"])
	if err != nil {
		t.Fatal(err)
	}
	const want = `[` +
		`{"field":"email","code":"INVALID_EMAIL"},` +
		`{"field":"password","code":"MIN_LENGTH","min":15},` +
		`{"field":"name","code":"MAX_LENGTH","max":3},` +
		`{"field":"amount","code":"MIN_VALUE","min":1},` +
		`{"field":"quantity","code":"MAX_VALUE","max":10},` +
		`{"field":"count","code":"MIN_VALUE_EXCLUSIVE","min":0},` +
		`{"field":"kind","code":"INVALID_CHOICE","allowed":["card","bank"]},` +
		`{"field":"code","code":"INVALID_LENGTH","length":6},` +
		`{"field":"tags","code":"MAX_LENGTH","max":2},` +
		`{"field":"missing","code":"REQUIRED"}` +
		`]`
	if string(got) != want {
		t.Fatalf("fields =\n%s\nwant\n%s", got, want)
	}
}
