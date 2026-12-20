// Package httpserver wires the generated API interface to its handlers.
package httpserver

import (
	"context"
	"net/http"

	"smallroastery/internal/api"
)

type server struct{}

func (server) GetHealth(context.Context, api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{Status: api.Ok}, nil
}

// New returns the HTTP handler serving every route declared in api/openapi.yaml.
func New() http.Handler {
	return api.HandlerFromMux(api.NewStrictHandler(server{}, nil), http.NewServeMux())
}
