package httpserver

import (
	"context"

	"smallroastery/internal/api"
)

// Code below is placeholder until each feature task replaces its method (BE-11).

func (*server) AdminGetSettings(context.Context, api.AdminGetSettingsRequestObject) (api.AdminGetSettingsResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) AdminUpdateSettings(context.Context, api.AdminUpdateSettingsRequestObject) (api.AdminUpdateSettingsResponseObject, error) {
	return nil, errNotImplemented
}
