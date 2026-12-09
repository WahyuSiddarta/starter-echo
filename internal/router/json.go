package router

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"

	"github.com/labstack/echo/v5"
)

type jsonSerializer struct{}

func (jsonSerializer) Serialize(c *echo.Context, target any, indent string) error {
	var options []json.Options
	if indent != "" {
		options = append(options, jsontext.WithIndent(indent))
	}
	data, err := json.Marshal(target, options...)
	if err != nil {
		return err
	}
	_, err = c.Response().Write(append(data, '\n'))
	return err
}

func (jsonSerializer) Deserialize(c *echo.Context, target any) error {
	return json.UnmarshalRead(c.Request().Body, target)
}
