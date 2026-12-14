/*
 *  MIT License
 *
 * Copyright (c) 2025 Jonas Kaninda
 *
 *  Permission is hereby granted, free of charge, to any person obtaining a copy
 *  of this software and associated documentation files (the "Software"), to deal
 *  in the Software without restriction, including without limitation the rights
 *  to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
 *  copies of the Software, and to permit persons to whom the Software is
 *  furnished to do so, subject to the following conditions:
 *
 *  The above copyright notice and this permission notice shall be included in all
 *  copies or substantial portions of the Software.
 *
 *  THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
 *  IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
 *  FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
 *  AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
 *  LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
 *  OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
 *  SOFTWARE.
 */

package okapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"mime/multipart"
	"net/http"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/getkin/kin-openapi/openapi3"
	goutils "github.com/jkaninda/go-utils"
	"github.com/jkaninda/njia"
)

const (
	constInt      = "int"
	constUint     = "uint"
	constInt64    = "int64"
	constInt32    = "int32"
	constFloat    = "float"
	constFloat64  = "float64"
	constDouble   = "double"
	constDateTime = "date-time"
	constDate     = "date"
	constUUID     = "uuid"
	constBool     = "bool"
	constString   = "string"
	constEnum     = "enum"
)

// RouteOption defines a function type that modifies a Route's documentation properties
type RouteOption func(*Route)

// OpenAPI contains configuration for generating OpenAPI/Swagger documentation.
// It includes metadata about the API and its documentation.
type OpenAPI struct {
	Title          string // Title of the API
	Summary        string // OpenAPI >=3.1
	Description    string
	TermsOfService string
	Version        string  // Version of the API
	Servers        Servers // List of server URLs where the API is hosted
	License        License // License information for the API
	Contact        Contact // Contact information for the API maintainers
	// SecuritySchemes defines security schemes for the OpenAPI specification.
	SecuritySchemes  SecuritySchemes
	ExternalDocs     *ExternalDocs
	ComponentSchemas map[string]*SchemaInfo

	// Okapi: UI selects the interactive documentation UI rendered at /docs.
	// Valid values: SwaggerUI (default), RedocUI, ScalarUI.
	// By default each UI is also reachable at its own route (/swagger, /redoc
	// and /scalar) regardless of this setting; set StrictDocUI to serve only /docs.
	UI DocUI
	// Okapi: StrictDocUI restricts documentation serving to /docs only. When false
	// (default), /swagger, /redoc and /scalar are all registered alongside /docs
	// so each UI stays reachable directly. When true, only /docs is served and
	// every per-UI route returns 404.
	StrictDocUI bool
	// Favicon is the URL of the favicon used by the documentation UIs.
	Favicon string
}
type SecuritySchemes []SecurityScheme

type SecurityScheme struct {
	Extensions map[string]any `json:"-" yaml:"-"`
	Origin     *Origin        `json:"__origin__,omitempty" yaml:"__origin__,omitempty"`
	Name       string
	// Type string // "http", "oauth2", "apiKey"
	Type string
	// Scheme string // "basic", "bearer", etc.
	Scheme       string
	BearerFormat string
	// In string // "header", "query", "cookie"
	In          string
	Flows       *OAuthFlows
	Description string
}
type ExternalDocs struct {
	Extensions map[string]any `json:"-" yaml:"-"`
	Origin     *Origin        `json:"__origin__,omitempty" yaml:"__origin__,omitempty"`

	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	URL         string `json:"url,omitempty" yaml:"url,omitempty"`
}

type Origin struct {
	Key    *Location           `json:"key,omitempty" yaml:"key,omitempty"`
	Fields map[string]Location `json:"fields,omitempty" yaml:"fields,omitempty"`
}

type Location struct {
	Line   int `json:"line,omitempty" yaml:"line,omitempty"`
	Column int `json:"column,omitempty" yaml:"column,omitempty"`
}

type OAuthFlow struct {
	AuthorizationURL string
	TokenURL         string
	RefreshURL       string
	Scopes           map[string]string
}
type OAuthFlows struct {
	Implicit          *OAuthFlow
	Password          *OAuthFlow
	ClientCredentials *OAuthFlow
	AuthorizationCode *OAuthFlow
}
type SecurityRequirement map[string][]string // SchemeName -> Scopes

// License contains license information for the API.
// It follows the OpenAPI specification format.
type License struct {
	Extensions map[string]any `json:"-" yaml:"-"`                         // Custom extensions not part of OpenAPI spec
	Name       string         `json:"name" yaml:"name"`                   // Required license name (e.g., "MIT")
	URL        string         `json:"url,omitempty" yaml:"url,omitempty"` // Optional URL to the license
	// Identifier is an SPDX license expression (e.g. "MIT", "Apache-2.0").
	// It is an OpenAPI 3.1-only field and is mutually exclusive with URL: when
	// set, it is emitted only on the default 3.1 document (/openapi.json) and URL
	// is dropped there. It never appears on the 3.0 document (/openapi-3.0.json).
	Identifier string `json:"identifier,omitempty" yaml:"identifier,omitempty"`
}

// Servers is a list of Server objects representing API server locations
type Servers []Server

// Server represents an API server location where the API is hosted
type Server struct {
	Extensions map[string]any `json:"-" yaml:"-"`
	// Server URL (e.g., "https://api.example.com/v1")
	URL string `json:"url" yaml:"url"`
	// Optional server description
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
}

// Contact contains contact information for the API maintainers
type Contact struct {
	Extensions map[string]any `json:"-" yaml:"-"`                             // Custom extensions not part of OpenAPI spec
	Name       string         `json:"name,omitempty" yaml:"name,omitempty"`   // Optional contact name
	URL        string         `json:"url,omitempty" yaml:"url,omitempty"`     // Optional contact URL
	Email      string         `json:"email,omitempty" yaml:"email,omitempty"` // Optional contact email
}

// fieldInfo holds information about a struct field
type fieldInfo struct {
	field       reflect.StructField
	required    bool
	description string
}

// ToOpenAPI converts License to openapi3.License.
// It transforms the custom License type to the format expected by the openapi3 package.
// An empty License returns nil: the license is optional, but a license
// object requires a name.
func (l License) ToOpenAPI() *openapi3.License {
	if l.Name == "" && l.URL == "" && len(l.Extensions) == 0 {
		return nil
	}
	license := &openapi3.License{
		Name: l.Name,
		URL:  l.URL,
	}
	// Copy any extensions to the target license object
	if len(l.Extensions) > 0 {
		license.Extensions = make(map[string]any, len(l.Extensions))
	}
	for k, v := range l.Extensions {
		license.Extensions[k] = v
	}
	return license
}

// ToOpenAPI converts Servers to openapi3.Servers.
// It transforms the custom Servers type to the format expected by the openapi3 package.
func (s Servers) ToOpenAPI() openapi3.Servers {
	servers := make(openapi3.Servers, 0, len(s))
	for _, srv := range s {

		if srv.URL == "" {
			continue
		}
		server := &openapi3.Server{
			URL:         srv.URL,
			Description: srv.Description,
		}
		if len(srv.Extensions) > 0 {
			server.Extensions = make(map[string]any, len(srv.Extensions))
			for k, v := range srv.Extensions {
				server.Extensions[k] = v
			}
		}
		servers = append(servers, server)
	}
	return servers
}

func (ss SecuritySchemes) ToOpenAPI() openapi3.SecuritySchemes {
	result := make(openapi3.SecuritySchemes)
	for _, s := range ss {

		var name string
		if s.Type == "apiKey" {
			name = s.Name
		}
		result[s.Name] = &openapi3.SecuritySchemeRef{
			Value: &openapi3.SecurityScheme{
				Extensions:   s.Extensions,
				Origin:       s.Origin.ToOpenAPI(),
				Type:         s.Type,
				Name:         name,
				Scheme:       s.Scheme,
				BearerFormat: s.BearerFormat,
				Flows:        s.Flows.ToOpenAPI(),
				In:           s.In,
				Description:  s.Description,
			},
		}
	}
	return result
}
func (l *Location) ToOpenAPI() openapi3.Location {
	if l == nil {
		return openapi3.Location{}
	}
	return openapi3.Location{
		Line:   l.Line,
		Column: l.Column,
	}

}
func (o *Origin) ToOpenAPI() *openapi3.Origin {
	if o == nil {
		return nil
	}
	origin := &openapi3.Origin{}
	if o.Key != nil {
		origin.Key = &openapi3.Location{
			Line:   o.Key.Line,
			Column: o.Key.Column,
		}
	}
	if len(o.Fields) > 0 {
		origin.Fields = make(openapi3.FieldLocations, 0, len(o.Fields))
		for k, v := range o.Fields {
			loc := v.ToOpenAPI()
			loc.Name = k
			origin.Fields = append(origin.Fields, loc)
		}
		sort.Slice(origin.Fields, func(i, j int) bool {
			return origin.Fields[i].Name < origin.Fields[j].Name
		})
	}
	return origin
}

func (e *ExternalDocs) ToOpenAPI() *openapi3.ExternalDocs {
	if e == nil {
		return nil
	}
	doc := &openapi3.ExternalDocs{
		Description: e.Description,
		URL:         e.URL,
	}
	if len(e.Extensions) > 0 {
		doc.Extensions = make(map[string]any, len(e.Extensions))
	}
	for k, v := range e.Extensions {
		doc.Extensions[k] = v
	}
	return doc
}

func (f *OAuthFlow) ToOpenAPI() *openapi3.OAuthFlow {
	if f == nil {
		return nil
	}
	return &openapi3.OAuthFlow{
		AuthorizationURL: f.AuthorizationURL,
		TokenURL:         f.TokenURL,
		RefreshURL:       f.RefreshURL,
		Scopes:           f.Scopes,
	}
}
func (flows *OAuthFlows) ToOpenAPI() *openapi3.OAuthFlows {
	if flows == nil {
		return nil
	}
	return &openapi3.OAuthFlows{
		Implicit:          flows.Implicit.ToOpenAPI(),
		Password:          flows.Password.ToOpenAPI(),
		ClientCredentials: flows.ClientCredentials.ToOpenAPI(),
		AuthorizationCode: flows.AuthorizationCode.ToOpenAPI(),
	}
}

// ToOpenAPI converts Contact to openapi3.Contact.
// It transforms the custom Contact type to the format expected by the openapi3 package.
// An empty Contact returns nil, so the document has no empty contact object.
func (c Contact) ToOpenAPI() *openapi3.Contact {
	if c.Name == "" && c.URL == "" && c.Email == "" && len(c.Extensions) == 0 {
		return nil
	}
	contact := &openapi3.Contact{
		Name:  c.Name,
		URL:   c.URL,
		Email: c.Email,
	}
	if len(c.Extensions) > 0 {
		contact.Extensions = make(map[string]any, len(c.Extensions))
	}
	for k, v := range c.Extensions {
		contact.Extensions[k] = v
	}
	return contact
}

// SchemaInfo holds additional information about a schema for better naming.
// It's used when generating OpenAPI schemas from Go types.
type SchemaInfo struct {
	Schema   *openapi3.SchemaRef
	TypeName string
	Package  string
	// baseName is the name a generated component was given before it was made unique.
	baseName string
}

// Doc creates and returns a new DocBuilder instance for chaining documentation options.
func Doc() *DocBuilder {
	return &DocBuilder{}
}

// DocBuilder helps construct a list of RouteOption functions in a fluent, chainable way.
type DocBuilder struct {
	options []RouteOption
}

// RequestBody adds a request body schema to the route documentation using the provided value.
func (b *DocBuilder) RequestBody(v any) *DocBuilder {
	b.options = append(b.options, DocRequestBody(v))
	return b
}

// RequestExample sets an example value for the request body.
func (b *DocBuilder) RequestExample(v any) *DocBuilder {
	b.options = append(b.options, DocRequestExample(v))
	return b
}

// RequestExamples adds named examples of the request body.
//
// Example:
//
//	okapi.Doc().RequestExamples(map[string]any{
//	    "paperback": Book{Name: "Dune", Price: 10},
//	    "hardcover": Book{Name: "Dune", Price: 30},
//	})
func (b *DocBuilder) RequestExamples(examples map[string]any) *DocBuilder {
	b.options = append(b.options, DocRequestExamples(examples))
	return b
}

// ResponseExample sets an example of the response documented for status.
func (b *DocBuilder) ResponseExample(status int, v any) *DocBuilder {
	b.options = append(b.options, DocResponseExample(status, v))
	return b
}

// ResponseExamples adds named examples of the response documented for status.
func (b *DocBuilder) ResponseExamples(status int, examples map[string]any) *DocBuilder {
	b.options = append(b.options, DocResponseExamples(status, examples))
	return b
}

// RequestContentType sets the media types the request body is documented
// with, overriding the ones inferred from the request type.
//
// Example:
//
//	okapi.Doc().RequestBody(Book{}).RequestContentType("application/json", "application/xml")
func (b *DocBuilder) RequestContentType(contentTypes ...string) *DocBuilder {
	b.options = append(b.options, DocRequestContentType(contentTypes...))
	return b
}

// Response registers a response schema for the route's OpenAPI documentation.
// It can be used in two ways:
//  1. DocResponse(status int, value any) - Defines a response schema for the specified HTTP status code (e.g., 200, 201, 400).
//  2. DocResponse(value any) - Shorthand for DocResponse(200, value).
//
// Examples:
//
//	DocResponse(201, CreatedResponse{})   // Response for 201 Created
//	DocResponse(400, ErrorResponse{})     // Response for 400 Bad Request
//	DocResponse(Response{})               // Response: assumes status 200
func (b *DocBuilder) Response(statusOrValue any, vOptional ...any) *DocBuilder {
	b.options = append(b.options, DocResponse(statusOrValue, vOptional...))
	return b
}

// Summary adds a short summary description to the route documentation.
func (b *DocBuilder) Summary(summary string) *DocBuilder {
	b.options = append(b.options, Summary(summary))
	return b
}

// OperationId sets a unique identifier for the operation in the OpenAPI documentation.
func (b *DocBuilder) OperationId(operationId string) *DocBuilder {
	b.options = append(b.options, OperationId(operationId))
	return b
}

// Description adds a description to the route documentation.
func (b *DocBuilder) Description(description string) *DocBuilder {
	b.options = append(b.options, Description(description))
	return b
}

// Tags adds one or more tags to the route documentation for categorization.
func (b *DocBuilder) Tags(tags ...string) *DocBuilder {
	b.options = append(b.options, Tags(tags...))
	return b
}

// BearerAuth marks the route as requiring Bearer token authentication.
func (b *DocBuilder) BearerAuth() *DocBuilder {
	b.options = append(b.options, DocBearerAuth())
	return b
}

// Deprecated marks the route as deprecated
func (b *DocBuilder) Deprecated() *DocBuilder {
	b.options = append(b.options, Deprecated())
	return b
}

// PathParam adds a documented path parameter to the route.
// name: parameter name
// typ: parameter type (e.g., "string", "int")
// desc: parameter description
func (b *DocBuilder) PathParam(name, typ, desc string) *DocBuilder {
	b.options = append(b.options, DocPathParam(name, typ, desc))
	return b
}

// PathParamWithDefault adds a documented path parameter to the route.
// name: parameter name
// typ: parameter type (e.g., "string", "int")
// desc: parameter description
// defvalue: default value to use
func (b *DocBuilder) PathParamWithDefault(name, typ, desc string, defvalue any) *DocBuilder {
	b.options = append(b.options, DocPathParamWithDefault(name, typ, desc, defvalue))
	return b
}

// QueryParam adds a documented query parameter to the route.
// name: parameter name
// typ: parameter type (e.g., "string", "int")
// desc: parameter description
// required: whether the parameter is required
func (b *DocBuilder) QueryParam(name, typ, desc string, required bool) *DocBuilder {
	b.options = append(b.options, DocQueryParam(name, typ, desc, required))
	return b
}

// QueryParamWithDefault adds a documented query parameter to the route with default.
// name: parameter name
// typ: parameter type (e.g., "string", "int")
// desc: parameter description
// required: whether the parameter is required
// defvalue: default value to use
func (b *DocBuilder) QueryParamWithDefault(name, typ, desc string, required bool, defvalue any) *DocBuilder {
	b.options = append(b.options, DocQueryParamWithDefault(name, typ, desc, required, defvalue))
	return b
}

// Header adds a documented header to the route.
// name: header name
// typ: header value type (e.g., "string", "int")
// desc: header description
// required: whether the header is required
func (b *DocBuilder) Header(name, typ, desc string, required bool) *DocBuilder {
	b.options = append(b.options, DocHeader(name, typ, desc, required))
	return b
}

// HeaderWithDefault adds a documented header to the route with default.
// name: header name
// typ: header value type (e.g., "string", "int")
// desc: header description
// required: whether the header is required
// defvalue: default value to use
func (b *DocBuilder) HeaderWithDefault(name, typ, desc string, required bool, defvalue any) *DocBuilder {
	b.options = append(b.options, DocHeaderWithDefault(name, typ, desc, required, defvalue))
	return b
}

// ResponseHeader adds a header to every documented response of the route
// name: header name
// typ: header value type (e.g., "string", "int")
// desc: header description, optional
func (b *DocBuilder) ResponseHeader(name, typ string, desc ...string) *DocBuilder {
	b.options = append(b.options, DocResponseHeader(name, typ, desc...))
	return b
}

// ResponseHeaderFor adds a header to the response documented for status.
// name: header name
// typ: header value type (e.g., "string", "int")
// desc: header description, optional
func (b *DocBuilder) ResponseHeaderFor(status int, name, typ string, desc ...string) *DocBuilder {
	b.options = append(b.options, DocResponseHeaderFor(status, name, typ, desc...))
	return b
}

// ResponseDescription sets the description of the response documented for
// status, which defaults to its status text.
func (b *DocBuilder) ResponseDescription(status int, description string) *DocBuilder {
	b.options = append(b.options, DocResponseDescription(status, description))
	return b
}

// Hide marks the route to be excluded from OpenAPI documentation.
func (b *DocBuilder) Hide() *DocBuilder {
	b.options = append(b.options, Hide())
	return b
}

// Build returns a single RouteOption composed of all accumulated documentation options.
// This method is intended to be passed directly to route registration functions.
//
// Example:
//
//	okapi.Get("/books", handler, okapi.Doc().response(Book{}).Summary("List books").Build())
func (b *DocBuilder) Build() RouteOption {
	return b.AsOption()
}

// AsOption returns a single RouteOption by merging all accumulated documentation options.
// This is functionally equivalent to Build(), and exists for naming flexibility and readability.
//
// You can use either Build() or AsOption(), depending on what best fits your code style.
//
// Example:
//
//	okapi.Get("/books", handler, okapi.Doc().response(Book{}).AsOption())
func (b *DocBuilder) AsOption() RouteOption {
	return func(r *Route) {
		for _, opt := range b.options {
			opt(r)
		}
	}
}

// ptr is a helper function that returns a pointer to any value
func ptr[T any](v T) *T { return &v }

// DocSummary sets a short summary description for the route
func DocSummary(summary string) RouteOption {
	return Summary(summary)
}

// DocHide marks the route to be excluded from OpenAPI documentation.
func DocHide() RouteOption {
	return Hide()
}

// Hide marks the route to be excluded from OpenAPI documentation.
func Hide() RouteOption {
	return func(r *Route) {
		r.hidden = true
	}
}

// OperationId sets a unique identifier for the operation in the OpenAPI documentation.
func OperationId(operationId string) RouteOption {
	return func(r *Route) {
		r.operationId = operationId
	}
}

// Summary sets a short summary description for the route
func Summary(summary string) RouteOption {
	return func(r *Route) {
		r.summary = summary
	}
}

// Description adds a description to the route documentation.
func Description(description string) RouteOption {
	return func(route *Route) {
		route.description = description
	}
}

// DocPathParam adds a path parameter to the route documentation
// name: parameter name
// typ: parameter type (e.g., "string", "int", "uuid")
// desc: parameter description
func DocPathParam(name, typ, desc string) RouteOption {
	return DocPathParamWithDefault(name, typ, desc, nil)
}

// DocPathParamWithDefault adds a path parameter to the route documentation
// name: parameter name
// typ: parameter type (e.g., "string", "int", "uuid")
// desc: parameter description
// defvalue: default value to use.
func DocPathParamWithDefault(name, typ, desc string, defvalue any) RouteOption {
	return func(r *Route) {

		var schema *openapi3.SchemaRef
		// accept custom schema
		if sch, ok := defvalue.(*openapi3.SchemaRef); ok {
			schema = sch
		} else {
			schema = getSchemaForType(typ)
			if defvalue != nil {
				// special handling for enum default
				dv := reflect.ValueOf(defvalue)
				if strings.ToLower(typ) == constEnum && dv.Kind() == reflect.Slice {
					enumvals := make([]any, dv.Len())
					for i := 0; i < dv.Len(); i++ {
						enumvals[i] = dv.Index(i).Interface()
					}
					schema.Value.Enum = enumvals
				} else {
					schema.Value.Default = defvalue
				}
			}
		}

		r.pathParams = append(r.pathParams, &openapi3.ParameterRef{
			Value: &openapi3.Parameter{
				Name:        name,
				In:          paramPath,
				Required:    true,
				Schema:      schema,
				Description: desc,
			},
		})
	}
}

// docAutoPathParams automatically extracts path parameters from the route path
// and adds them to the documentation.
// It skips parameters that are already defined.
func docAutoPathParams() RouteOption {
	return func(r *Route) {
		pathParams := extractPathParams(r.docPath)
		for _, param := range pathParams {
			// Check if parameter already exists to avoid duplicates
			exists := false
			for _, existing := range r.pathParams {
				if existing.Value.Name == param.Value.Name {
					exists = true
					break
				}
			}
			if !exists {
				r.pathParams = append(r.pathParams, param)
			}
		}
	}
}

// DocQueryParam adds a query parameter to the route documentation
// name: parameter name
// typ: parameter type (e.g., "string", "int")
// desc: parameter description
// required: whether the parameter is required
func DocQueryParam(name, typ, desc string, required bool) RouteOption {
	return DocQueryParamWithDefault(name, typ, desc, required, nil)
}

// DocQueryParamWithDefault adds a query parameter to the route documentation (with default if provided)
// name: parameter name
// typ: parameter type (e.g., "string", "int")
// desc: parameter description
// required: whether the parameter is required
// defvalue: default value to use
func DocQueryParamWithDefault(name, typ, desc string, required bool, defvalue any) RouteOption {
	return func(r *Route) {
		var schema *openapi3.SchemaRef
		// accept custom schema
		if sch, ok := defvalue.(*openapi3.SchemaRef); ok {
			schema = sch
		} else {
			schema = getSchemaForType(typ)
			if defvalue != nil {
				// special handling for enum default
				dv := reflect.ValueOf(defvalue)
				if strings.ToLower(typ) == constEnum && dv.Kind() == reflect.Slice {
					enumvals := make([]any, dv.Len())
					for i := 0; i < dv.Len(); i++ {
						enumvals[i] = dv.Index(i).Interface()
					}
					schema.Value.Enum = enumvals
				} else {
					schema.Value.Default = defvalue
				}
			}
		}
		r.queryParams = append(r.queryParams, &openapi3.ParameterRef{
			Value: &openapi3.Parameter{
				Name:        name,
				In:          "query",
				Required:    required,
				Schema:      schema,
				Description: desc,
			},
		})
	}
}

// DocHeader adds a header parameter to the route documentation
// name: header name
// typ: header value type (e.g., "string", "int")
// desc: header description
// required: whether the header is required
func DocHeader(name, typ, desc string, required bool) RouteOption {
	return DocHeaderWithDefault(name, typ, desc, required, nil)
}

// DocHeaderWithDefault adds a header parameter to the route documentation with default (if provided)
// name: header name
// typ: header value type (e.g., "string", "int")
// desc: header description
// required: whether the header is required
// defvalue: default value to use
func DocHeaderWithDefault(name, typ, desc string, required bool, defvalue any) RouteOption {
	return func(r *Route) {
		var schema *openapi3.SchemaRef
		// accept custom schema
		if sch, ok := defvalue.(*openapi3.SchemaRef); ok {
			schema = sch
		} else {
			schema = getSchemaForType(typ)
			if defvalue != nil {
				// special handling for enum default
				dv := reflect.ValueOf(defvalue)
				if strings.ToLower(typ) == constEnum && dv.Kind() == reflect.Slice {
					enumvals := make([]any, dv.Len())
					for i := 0; i < dv.Len(); i++ {
						enumvals[i] = dv.Index(i).Interface()
					}
					schema.Value.Enum = enumvals
				} else {
					schema.Value.Default = defvalue
				}
			}
		}
		r.headers = append(r.headers, &openapi3.ParameterRef{
			Value: &openapi3.Parameter{
				Name:        name,
				In:          "header",
				Required:    required,
				Schema:      schema,
				Description: desc,
			},
		})
	}
}

// DocResponseHeader adds a response header to the route documentation
// name: header name
// typ: header value type (e.g., "string", "int")
// desc: header description, optional
func DocResponseHeader(name, typ string, desc ...string) RouteOption {
	return func(r *Route) {
		// Initialize responseHeaders map if it doesn't exist
		if r.responseHeaders == nil {
			r.responseHeaders = make(map[string]*openapi3.HeaderRef)
		}
		r.responseHeaders[name] = newResponseHeader(typ, desc)
	}
}

// DocResponseHeaderFor adds a header to the response documented for status,
// leaving the route's other responses without it.
// name: header name
// typ: header value type (e.g., "string", "int")
// desc: header description, optional
func DocResponseHeaderFor(status int, name, typ string, desc ...string) RouteOption {
	return func(r *Route) {
		r.addStatusHeader(status, name, newResponseHeader(typ, desc))
	}
}

// DocResponseDescription sets the description of the response documented for
// status, which defaults to its status text. A status with a description but
// no schema is documented as a response without a body, as for a 204.
func DocResponseDescription(status int, description string) RouteOption {
	return func(r *Route) {
		if r.responseDescriptions == nil {
			r.responseDescriptions = make(map[int]string)
		}
		r.responseDescriptions[status] = description
	}
}

// newResponseHeader returns a documented response header of type typ, with
// the first of desc, if any, as its description.
func newResponseHeader(typ string, desc []string) *openapi3.HeaderRef {
	description := ""
	if len(desc) != 0 {
		description = desc[0]
	}
	return &openapi3.HeaderRef{
		Value: &openapi3.Header{
			Parameter: openapi3.Parameter{
				Description: description,
				Required:    true,
				Schema:      getSchemaForType(typ),
			},
		},
	}
}

// addStatusHeader documents header name on the response for status.
func (r *Route) addStatusHeader(status int, name string, header *openapi3.HeaderRef) {
	if r.statusHeaders == nil {
		r.statusHeaders = make(map[int]map[string]*openapi3.HeaderRef)
	}
	if r.statusHeaders[status] == nil {
		r.statusHeaders[status] = make(map[string]*openapi3.HeaderRef)
	}
	r.statusHeaders[status][name] = header
}

// DocResponse registers a response schema for the route's OpenAPI documentation.
// It can be used in two ways:
//  1. DocResponse(status int, value any) - Defines a response schema for the specified HTTP status code (e.g., 200, 201, 400).
//  2. DocResponse(value any) - Shorthand for DocResponse(200, value).
//
// Examples:
//
//	DocResponse(201, CreatedResponse{})   // response for 201 Created
//	DocResponse(400, ErrorResponse{})     // response for 400 Bad request
//	DocResponse(response{})               // response: assumes status 200
func DocResponse(statusOrValue any, vOptional ...any) RouteOption {
	return func(doc *Route) {
		switch val := statusOrValue.(type) {
		case int:
			// usage: DocResponse(200, value)
			if len(vOptional) == 0 || vOptional[0] == nil {
				return
			}
			doc.responses[val] = reflectToSchemaWithInfo(vOptional[0]).Schema

		default:
			// usage: DocResponse(value)
			if val == nil {
				return
			}
			doc.responses[200] = reflectToSchemaWithInfo(val).Schema
		}
	}
}

// DocRequestBody defines the request body schema for the route
// v: a Go value whose type will be used to generate the request schema
func DocRequestBody(v any) RouteOption {
	return func(doc *Route) {
		if v == nil {
			return
		}
		doc.setRequestBody(v)
	}
}

// DocRequestExample sets an example value for the request body.
func DocRequestExample(v any) RouteOption {
	return func(r *Route) {
		r.requestExample = v
	}
}

// DocRequestExamples adds named examples of the request body.
func DocRequestExamples(examples map[string]any) RouteOption {
	return func(r *Route) {
		if r.requestExamples == nil {
			r.requestExamples = make(map[string]any, len(examples))
		}
		for name, v := range examples {
			r.requestExamples[name] = v
		}
	}
}

// DocResponseExample sets an example of the response documented for status.
// It applies only to a response documented with a schema.
func DocResponseExample(status int, v any) RouteOption {
	return DocResponseExamples(status, map[string]any{"": v})
}

// DocResponseExamples adds named examples of the response documented for
// status. They apply only to a response documented with a schema.
func DocResponseExamples(status int, examples map[string]any) RouteOption {
	return func(r *Route) {
		if r.responseExamples == nil {
			r.responseExamples = make(map[int]map[string]any)
		}
		if r.responseExamples[status] == nil {
			r.responseExamples[status] = make(map[string]any, len(examples))
		}
		for name, v := range examples {
			r.responseExamples[status][name] = v
		}
	}
}

// DocRequestContentType sets the media types the request body is documented
// with, overriding the ones inferred from the request type. By default a body
// is documented as application/json, or as a form when its fields carry form
// tags (multipart/form-data when one of them is a file).
func DocRequestContentType(contentTypes ...string) RouteOption {
	return func(r *Route) {
		r.consumes = contentTypes
	}
}

// Tag adds a single tag to categorize the route
func Tag(tag string) RouteOption {
	return func(r *Route) {
		r.tags = append(r.tags, tag)
	}
}

// Tags adds multiple tags to categorize the route
func Tags(tags ...string) RouteOption {
	return func(doc *Route) {
		doc.tags = append(doc.tags, tags...)
	}
}

// Request registers the request schema for a route.
// The provided value must be a struct or a pointer to a struct.
//
// This schema is used for both OpenAPI documentation and request validation.
//
// Field mapping rules:
//   - Request body: A field named `Body` is treated as the request body. The json tag is not considered.
//   - Path parameters: Fields tagged with `path:"name"` or `param:"name"` are treated as path parameters.
//   - Query parameters: Fields tagged with `query:"name"` are treated as query parameters.
//   - Headers: Fields tagged with `header:"name"` are treated as HTTP headers.
//   - Cookies: Fields tagged with `cookie:"name"` are treated as HTTP cookies.
//   - Any remaining fields are treated as general request metadata or ignored if not applicable.
func Request(v any) RouteOption {
	return func(r *Route) {
		if v != nil {
			r.generateRequestSchema(v)
		}
	}
}

// Response registers the response schema for a route.
// The provided value must be a struct or a pointer to a struct.
//
// This schema is used for OpenAPI documentation and response representation.
//
// Field mapping rules:
//   - Status code: A field named `Status` is interpreted as the HTTP status code (default: 200 if omitted).
//   - Response body: A field named `Body`, or a field tagged with `json:",inline"`, is treated as the response body.
//   - Headers: Fields tagged with `header:"name"` are treated as HTTP response headers.
//   - Cookies: Fields tagged with `cookie:"name"` are treated as HTTP cookies.
//   - Any remaining fields are treated as general response metadata or ignored if not applicable.
//
// Example:
//
//	type CreateUserResponse struct {
//	    Status int 			`json:"status"`
//	    Body User 			`json:"body"`
//	    Trace string 		`header:"X-Trace-ID"`
//	    SessionId string 	`cookie:"session_id"`
//	}
func Response(v any) RouteOption {
	return func(r *Route) {
		if v != nil {
			r.generateResponseSchema(v)
		}
	}
}

// responseAt registers v as Response does, under status when v sets no Status.
func responseAt(status int, v any) RouteOption {
	return func(r *Route) {
		if v != nil {
			r.generateResponseSchemaAt(v, status)
		}
	}
}

// WithIO registers both request and response schemas for a route in one call.
// It is a convenience helper that combines Request and Response.
func WithIO(req any, res any) RouteOption {
	return func(r *Route) {
		if req != nil {
			r.generateRequestSchema(req)
		}
		if res != nil {
			r.generateResponseSchema(res)
		}
	}
}

// DocBearerAuth marks the route as requiring Bearer token authentication
func DocBearerAuth() RouteOption {
	return func(doc *Route) {
		doc.bearerAuth = true
	}
}

// DocBasicAuth marks the route as requiring Basic authentication
func DocBasicAuth() RouteOption {
	return func(doc *Route) {
		doc.basicAuth = true
	}
}

// Deprecated marks the route as deprecated
func Deprecated() RouteOption {
	return func(doc *Route) {
		doc.deprecated = true
	}
}

func withSecurity(security []map[string][]string) RouteOption {
	return func(r *Route) {
		r.security = security
	}
}

// buildOpenAPISpec constructs the complete OpenAPI specification documents by
// aggregating all route documentation. It first builds the OpenAPI 3.0 base
// spec, then derives the OpenAPI 3.1 spec from it (see deriveSpec31). The 3.1
// document is the default served at /openapi.json; both remain reachable at
// their version-pinned routes.
func (o *Okapi) buildOpenAPISpec() {
	o.openapiSpec, o.openapiSpec31 = o.buildSpecs()
}

// buildSpecs builds the OpenAPI 3.0 and 3.1 documents of the application.
func (o *Okapi) buildSpecs() (spec30, spec31 *openapi3.T) {
	spec := &openapi3.T{
		OpenAPI: openApiVersion,
		Info: &openapi3.Info{
			Title:          o.openAPI.Title,
			Version:        o.openAPI.Version,
			Summary:        o.openAPI.Summary,
			Description:    o.openAPI.Description,
			TermsOfService: o.openAPI.TermsOfService,
			License:        o.openAPI.License.ToOpenAPI(),
			Contact:        o.openAPI.Contact.ToOpenAPI(),
		},
		Paths:   &openapi3.Paths{},
		Servers: o.openAPI.Servers.ToOpenAPI(),
		Components: &openapi3.Components{
			SecuritySchemes: o.openAPI.SecuritySchemes.ToOpenAPI(),
			Schemas:         make(openapi3.Schemas),
		},
		ExternalDocs: o.openAPI.ExternalDocs.ToOpenAPI(),
	}
	// Without declared schemes, the ones routes use are added; a document
	// using both bearer and basic auth gets both
	if len(o.openAPI.SecuritySchemes) == 0 && (o.hasBearerAuth() || o.hasBasicAuth()) {
		spec.Components.SecuritySchemes = openapi3.SecuritySchemes{}
	}
	if len(o.openAPI.SecuritySchemes) == 0 && o.hasBearerAuth() {
		spec.Components.SecuritySchemes["BearerAuth"] = &openapi3.SecuritySchemeRef{
			Value: &openapi3.SecurityScheme{
				Type:         securitySchemeTypeHTTP,
				Scheme:       "bearer",
				BearerFormat: "JWT",
			},
		}
	}
	if len(o.openAPI.SecuritySchemes) == 0 && o.hasBasicAuth() {
		spec.Components.SecuritySchemes["BasicAuth"] = &openapi3.SecuritySchemeRef{
			Value: &openapi3.SecurityScheme{
				Type:   securitySchemeTypeHTTP,
				Scheme: "basic",
			},
		}
	}
	// Initialize schema registry for reusable components
	schemaRegistry := make(map[string]*SchemaInfo)

	// Start with registered ones first
	for name, sinfo := range o.openAPI.ComponentSchemas {
		schemaRegistry[name] = sinfo
		spec.Components.Schemas[name] = sinfo.Schema
	}

	summaryIDs := make(map[*openapi3.Operation]string)
	// Process all registered routes
	for _, r := range o.routes {
		// If route is disabled ignore it
		if r.isDisabled() || r.hidden {
			continue
		}
		// Auto-extract path parameters if none are defined
		if len(r.pathParams) == 0 {
			docAutoPathParams()(r)
		}
		build := func() *openapi3.Operation {
			op := o.buildOperation(spec, r, schemaRegistry)
			if op.OperationID == "" && r.summary != "" {
				summaryIDs[op] = goutils.Slug(r.summary)
			}
			return op
		}
		item := spec.Paths.Value(r.Path)
		if item == nil {
			item = &openapi3.PathItem{}
		}

		var added bool
		if r.Method == njia.MethodAny {
			added = setAnyMethodOperations(item, build, summaryIDs)
		} else {
			// Assign operation to correct HTTP verb
			added = setOperation(item, r.Method, build())
		}
		// Never document a path without operations
		if added {
			spec.Paths.Set(r.Path, item)
		}
	}

	setDefaultOperationIDs(spec, summaryIDs)

	// Point references to recursive types at their components
	o.resolveRecursiveRefs(spec, schemaRegistry)
	o.qualifyComponentNames(spec, schemaRegistry)

	spec.Tags = o.collectRootTags()

	// The base shares its schemas with the routes, so both documents are
	// derived from copies of it: changing the base in place would change what
	// the next build starts from.
	return o.deriveSpec30(spec), o.deriveSpec31(spec)
}

// OpenAPISpec builds and returns the application's OpenAPI 3.1 document, the
// one served at /openapi.json, from the routes registered so far.
func (o *Okapi) OpenAPISpec() *openapi3.T {
	_, spec31 := o.buildSpecs()
	return spec31
}

// OpenAPISpec30 builds and returns the application's OpenAPI 3.0 document,
// the one served at /openapi-3.0.json, from the routes registered so far.
func (o *Okapi) OpenAPISpec30() *openapi3.T {
	spec30, _ := o.buildSpecs()
	return spec30
}

// ValidateOpenAPI builds the application's OpenAPI documents and validates
// them, reporting problems such as an undeclared path parameter or a
// duplicate operationId. The server checks this on startup and logs a
// warning; calling it from a test fails the build instead.
func (o *Okapi) ValidateOpenAPI() error {
	return validateSpecs(o.buildSpecs())
}

// validateSpecs validates the OpenAPI 3.0 and 3.1 documents.
func validateSpecs(spec30, spec31 *openapi3.T) error {
	if err := validateSpec(spec30); err != nil {
		return fmt.Errorf("OpenAPI 3.0 document: %w", err)
	}
	if err := validateSpec(spec31); err != nil {
		return fmt.Errorf("OpenAPI 3.1 document: %w", err)
	}
	return nil
}

// validateSpec validates spec. It is validated as served, reloaded from its
// JSON form, so that component references are resolved.
func validateSpec(spec *openapi3.T) error {
	data, err := spec.MarshalJSON()
	if err != nil {
		return err
	}
	doc, err := openapi3.NewLoader().LoadFromData(data)
	if err != nil {
		return err
	}
	return doc.Validate(context.Background())
}

// setDefaultOperationIDs gives every operation of spec without an operationId
// one derived from its summary (as listed in summaryIDs) or else from its
// method and path, such as get-books-id, made unique with a numeric suffix.
// Declared operationIds are left as they are.
func setDefaultOperationIDs(spec *openapi3.T, summaryIDs map[*openapi3.Operation]string) {
	type operation struct {
		method, path string
		op           *openapi3.Operation
	}
	var ops []operation
	used := make(map[string]bool)
	for _, path := range spec.Paths.InMatchingOrder() {
		for method, op := range spec.Paths.Value(path).Operations() {
			if op.OperationID != "" {
				used[op.OperationID] = true
			}
			ops = append(ops, operation{method, path, op})
		}
	}
	sort.SliceStable(ops, func(i, j int) bool {
		if ops[i].path != ops[j].path {
			return ops[i].path < ops[j].path
		}
		return ops[i].method < ops[j].method
	})
	for _, o := range ops {
		if o.op.OperationID != "" {
			continue
		}
		base, ok := summaryIDs[o.op]
		if !ok {
			base = goutils.Slug(strings.ToLower(o.method) + " " + o.path)
		}
		id := base
		for n := 2; used[id]; n++ {
			id = fmt.Sprintf("%s-%d", base, n)
		}
		used[id] = true
		o.op.OperationID = id
	}
}

// buildOperation builds an OpenAPI operation from a route's documentation
// metadata. It is shared by route generation and webhook generation, and it
// registers reusable object schemas as components on spec via schemaRegistry.
func (o *Okapi) buildOperation(spec *openapi3.T, r *Route, schemaRegistry map[string]*SchemaInfo) *openapi3.Operation {
	op := &openapi3.Operation{
		OperationID: r.operationId,
		Summary:     r.summary,
		Description: r.description,
		Tags:        goutils.RemoveDuplicates(r.tags), // Remove duplicates in tags
		Parameters:  r.parameters(),
		Responses:   &openapi3.Responses{},
		Deprecated:  r.deprecated,
	}

	addSecurity(spec, op, r)
	// Handle request body
	if r.request != nil {
		// Generate reusable schema component if it's a complex type
		schemaRef := o.getOrCreateSchemaComponent(r.request, schemaRegistry, spec.Components.Schemas)

		contentTypes := r.consumes
		if len(contentTypes) == 0 {
			contentTypes = r.requestContentTypes
		}
		if len(contentTypes) == 0 {
			contentTypes = []string{constJSON}
		}
		requestBody := &openapi3.RequestBody{
			Content:  openapi3.NewContentWithSchemaRef(schemaRef, contentTypes),
			Required: !r.requestOptional,
		}

		// Add examples if available
		examples := r.requestExamples
		if r.requestExample != nil {
			examples = withUnnamedExample(examples, r.requestExample)
		}
		setExamples(requestBody.Content, examples)

		op.RequestBody = &openapi3.RequestBodyRef{Value: requestBody}
	}
	for _, status := range r.responseStatuses() {
		apiResponse := &openapi3.Response{
			Description: ptr(r.responseDescription(status)),
			Headers:     r.headersFor(status),
		}
		if resp := r.responses[status]; resp != nil {
			schemaRef := o.getOrCreateSchemaComponent(resp, schemaRegistry, spec.Components.Schemas)
			apiResponse.Content = openapi3.NewContentWithJSONSchemaRef(schemaRef)
			setExamples(apiResponse.Content, r.responseExamples[status])
		}
		op.Responses.Set(strconv.Itoa(status), &openapi3.ResponseRef{
			Value: apiResponse,
		})
	}
	// A binding failure in Handle or HandleIO answers 400
	if r.bindsInput && op.Responses.Value("400") == nil {
		op.Responses.Set("400", &openapi3.ResponseRef{Value: o.errorResponse(spec, http.StatusBadRequest, schemaRegistry)})
	}
	// Add default responses, unless documented by the route
	if op.Responses.Value("500") == nil {
		op.Responses.Set("500", &openapi3.ResponseRef{
			Value: &openapi3.Response{
				Description: ptr("Internal Server Error"),
			},
		})
	}
	return op
}

// errorResponse documents the response the application's error handler writes
// for status. With a custom error handler, whose output is not known, it has
// no content.
func (o *Okapi) errorResponse(spec *openapi3.T, status int, registry map[string]*SchemaInfo) *openapi3.Response {
	resp := &openapi3.Response{Description: ptr(http.StatusText(status))}
	var body any
	contentType := constJSON
	switch o.errorFormat {
	case errorFormatCustom:
		return resp
	case ErrorFormatProblemJSON:
		body, contentType = ProblemDetail{}, constJSONProblem
	case ErrorFormatProblemXML:
		body, contentType = ProblemDetail{}, constXMLProblem
	default:
		body = ErrorResponse{}
	}
	schema := o.getOrCreateSchemaComponent(reflectToSchemaWithInfo(body).Schema, registry, spec.Components.Schemas)
	resp.Content = openapi3.NewContentWithSchemaRef(schema, []string{contentType})
	return resp
}

// withUnnamedExample returns examples with v as the unnamed example, under "".
func withUnnamedExample(examples map[string]any, v any) map[string]any {
	merged := make(map[string]any, len(examples)+1)
	for name, example := range examples {
		merged[name] = example
	}
	merged[""] = v
	return merged
}

// setExamples documents examples on every media type of content. The unnamed
// example, under "", is the media type's example; named ones are listed under
// examples. With named ones, an unnamed example is listed as "default", as a
// media type cannot have both.
func setExamples(content openapi3.Content, examples map[string]any) {
	if len(examples) == 0 {
		return
	}
	unnamed, hasUnnamed := examples[""]
	for _, mediaType := range content {
		if hasUnnamed && len(examples) == 1 {
			mediaType.Example = unnamed
			continue
		}
		mediaType.Examples = make(openapi3.Examples, len(examples))
		for name, v := range examples {
			if name == "" {
				name = "default"
			}
			mediaType.Examples[name] = &openapi3.ExampleRef{Value: openapi3.NewExample(v)}
		}
	}
}

// responseStatuses returns, in ascending order, the status codes the route
// documents a response for: with a schema, a description or headers.
func (r *Route) responseStatuses() []int {
	seen := make(map[int]bool)
	for status := range r.responses {
		seen[status] = true
	}
	for status := range r.responseDescriptions {
		seen[status] = true
	}
	for status := range r.statusHeaders {
		seen[status] = true
	}
	statuses := make([]int, 0, len(seen))
	for status := range seen {
		statuses = append(statuses, status)
	}
	sort.Ints(statuses)
	return statuses
}

// responseDescription returns the description of the response for status.
func (r *Route) responseDescription(status int) string {
	if desc := r.responseDescriptions[status]; desc != "" {
		return desc
	}
	if text := http.StatusText(status); text != "" {
		return text
	}
	return "Response"
}

// headersFor returns the headers of the response for status: the route's
// response headers and the ones documented for that status only.
func (r *Route) headersFor(status int) openapi3.Headers {
	if len(r.responseHeaders) == 0 && len(r.statusHeaders[status]) == 0 {
		return nil
	}
	headers := make(openapi3.Headers, len(r.responseHeaders)+len(r.statusHeaders[status]))
	for name, header := range r.responseHeaders {
		headers[name] = header
	}
	for name, header := range r.statusHeaders[status] {
		headers[name] = header
	}
	return headers
}

// cloneSpec returns a deep copy of spec made through a JSON round-trip.
func cloneSpec(spec *openapi3.T) (*openapi3.T, error) {
	data, err := spec.MarshalJSON()
	if err != nil {
		return nil, err
	}
	clone := &openapi3.T{}
	if err := clone.UnmarshalJSON(data); err != nil {
		return nil, err
	}
	return clone, nil
}

// deriveSpec30 produces the OpenAPI 3.0 document from a deep copy of the base
// spec, cleaned of internal markers so it stays valid.
func (o *Okapi) deriveSpec30(base *openapi3.T) *openapi3.T {
	spec, err := cloneSpec(base)
	if err != nil {
		o.logger.Error("openapi: failed to derive 3.0 spec", "error", err)
		return base
	}
	stripConstMarkers(spec)
	stripGoTypeMarkers(spec)
	return spec
}

// deriveSpec31 produces an OpenAPI 3.1 document from the 3.0 base spec.
//
// The base is deep-copied via a JSON round-trip so neither the base nor the
// route schemas it shares are ever mutated. kin-openapi marshals whatever
// fields are set regardless of document version, so all 3.1-only adjustments
// (type-array nullability, jsonSchemaDialect, SPDX license identifier,
// examples, const, webhooks) are applied here and only here.
func (o *Okapi) deriveSpec31(base *openapi3.T) *openapi3.T {
	clone, err := cloneSpec(base)
	if err != nil {
		o.logger.Error("openapi: failed to derive 3.1 spec", "error", err)
		return &openapi3.T{}
	}

	clone.OpenAPI = openApiVersion31
	clone.JSONSchemaDialect = jsonSchemaDialect

	// SPDX license identifier (3.1-only). identifier and url are mutually
	// exclusive, so url is dropped when an identifier is provided.
	if id := o.openAPI.License.Identifier; id != "" && clone.Info != nil {
		if clone.Info.License == nil {
			clone.Info.License = &openapi3.License{Name: o.openAPI.License.Name}
		}
		clone.Info.License.Identifier = id
		clone.Info.License.URL = ""
	}

	// Webhooks (3.1-only). Built before the schema transform so webhook schemas
	// are converted to 3.1 idioms as well.
	o.buildWebhooks(clone)
	if len(clone.Webhooks) > 0 {
		// Webhook operations hold the webhook routes' own schemas, which may be
		// shared with routes: convert copies of them.
		if clone, err = cloneSpec(clone); err != nil {
			o.logger.Error("openapi: failed to derive 3.1 spec", "error", err)
			return &openapi3.T{}
		}
	}

	// Convert every schema in the document to OpenAPI 3.1 / JSON Schema 2020-12.
	transformSpecTo31(clone)
	stripGoTypeMarkers(clone)
	return clone
}

// buildWebhooks populates spec.Webhooks from the registered webhook routes.
func (o *Okapi) buildWebhooks(spec *openapi3.T) {
	if len(o.webhooks) == 0 {
		return
	}
	if spec.Components == nil {
		spec.Components = &openapi3.Components{Schemas: make(openapi3.Schemas)}
	}
	if spec.Components.Schemas == nil {
		spec.Components.Schemas = make(openapi3.Schemas)
	}
	// Seed the schema registry with components that already exist on the spec so
	// webhook payloads reuse them instead of creating duplicates.
	registry := make(map[string]*SchemaInfo, len(spec.Components.Schemas))
	for name, ref := range spec.Components.Schemas {
		registry[name] = &SchemaInfo{Schema: ref, TypeName: name}
	}

	spec.Webhooks = make(map[string]*openapi3.PathItem, len(o.webhooks))
	for _, r := range o.webhooks {
		item := spec.Webhooks[r.Name]
		if item == nil {
			item = &openapi3.PathItem{}
			spec.Webhooks[r.Name] = item
		}
		if r.Method == njia.MethodAny {
			setAnyMethodOperations(item, func() *openapi3.Operation {
				return o.buildOperation(spec, r, registry)
			}, nil)
			continue
		}
		op := o.buildOperation(spec, r, registry)
		if !setOperation(item, r.Method, op) {
			item.Post = op
		}
	}
	o.resolveRecursiveRefs(spec, registry)
}

// anyRouteMethods are the methods a route registered for any method
// (njia.MethodAny) is documented under.
var anyRouteMethods = []string{methodGet, methodPost, methodPut, methodPatch, methodDelete}

// setOperation assigns op to the slot of item for method. It reports false,
// leaving item unchanged, when the method has no slot.
func setOperation(item *openapi3.PathItem, method string, op *openapi3.Operation) bool {
	switch method {
	case methodGet:
		item.Get = op
	case methodPost:
		item.Post = op
	case methodPut:
		item.Put = op
	case methodDelete:
		item.Delete = op
	case methodPatch:
		item.Patch = op
	case methodHead:
		item.Head = op
	case methodOptions:
		item.Options = op
	default:
		return false
	}
	return true
}

// setAnyMethodOperations documents a route registered for any method under each
// of anyRouteMethods, building one operation per method with build. A method
// already documented by an explicitly registered route is left alone, as the
// router prefers the explicit route too; an explicit route documented later
// replaces the operation. The method is appended to operation IDs so they stay
// unique. It reports whether an operation was added.
func setAnyMethodOperations(item *openapi3.PathItem, build func() *openapi3.Operation, summaryIDs map[*openapi3.Operation]string) bool {
	added := false
	for _, method := range anyRouteMethods {
		if item.GetOperation(method) != nil {
			continue
		}
		op := build()
		if op.OperationID != "" {
			op.OperationID = fmt.Sprintf("%s-%s", op.OperationID, strings.ToLower(method))
		}
		if base, ok := summaryIDs[op]; ok {
			summaryIDs[op] = fmt.Sprintf("%s-%s", base, strings.ToLower(method))
		}
		setOperation(item, method, op)
		added = true
	}
	return added
}

// transformSpecTo31 walks every schema reachable from spec and rewrites it to
// OpenAPI 3.1 idioms (see transformSchemaTo31).
func transformSpecTo31(spec *openapi3.T) {
	walkAllSchemas(spec, transformSchemaTo31)
}

// transformSchemaTo31 rewrites a single schema from the version-agnostic base
// form to OpenAPI 3.1 / JSON Schema 2020-12:
//   - nullable: true        -> type becomes ["<type>", "null"]
//   - example               -> examples: [example]
//   - x-okapi-const marker  -> const
func transformSchemaTo31(s *openapi3.Schema) {
	if s == nil {
		return
	}
	// Nullable -> type array
	if s.Nullable {
		if s.Type != nil && len(s.Type.Slice()) > 0 && !s.Type.Includes(openapi3.TypeNull) {
			types := openapi3.Types(append(s.Type.Slice(), openapi3.TypeNull))
			s.Type = &types
		} else if (s.Type == nil || len(s.Type.Slice()) == 0) && len(s.AllOf) == 1 && len(s.AnyOf) == 0 {
			// A nullable wrapped reference ({allOf: [$ref], nullable: true}) has
			// no type to extend, so null becomes an alternative instead.
			s.AnyOf = openapi3.SchemaRefs{
				s.AllOf[0],
				openapi3.NewSchemaRef("", &openapi3.Schema{Type: &openapi3.Types{openapi3.TypeNull}}),
			}
			s.AllOf = nil
		}
		s.Nullable = false
	}
	// example -> examples (3.1 prefers the array form)
	if s.Example != nil && len(s.Examples) == 0 {
		s.Examples = []any{s.Example}
		s.Example = nil
	}
	// const marker -> const keyword
	if s.Extensions != nil {
		if v, ok := s.Extensions[extOkapiConst]; ok {
			s.Const = v
			delete(s.Extensions, extOkapiConst)
		}
	}
	// exclusiveMinimum/Maximum: boolean modifier (3.0) -> numeric bound (3.1).
	if s.ExclusiveMin.IsTrue() && s.Min != nil {
		s.ExclusiveMin = openapi3.ExclusiveBound{Value: s.Min}
		s.Min = nil
	}
	if s.ExclusiveMax.IsTrue() && s.Max != nil {
		s.ExclusiveMax = openapi3.ExclusiveBound{Value: s.Max}
		s.Max = nil
	}
}

// stripConstMarkers removes the internal const marker extension from every
// schema in spec so the 3.0 document never exposes it. spec must be a copy
// (see deriveSpec30): the markers of the route schemas feed every 3.1 build.
func stripConstMarkers(spec *openapi3.T) {
	walkAllSchemas(spec, func(s *openapi3.Schema) {
		if s.Extensions != nil {
			delete(s.Extensions, extOkapiConst)
		}
	})
}

// walkAllSchemas applies fn exactly once to every schema reachable from the
// document: component schemas, and the parameter/request/response schemas of
// every path and webhook operation.
func walkAllSchemas(spec *openapi3.T, fn func(*openapi3.Schema)) {
	applied := make(map[*openapi3.Schema]bool)
	walkAllSchemaRefs(spec, func(ref *openapi3.SchemaRef) {
		if s := ref.Value; s != nil && !applied[s] {
			applied[s] = true
			fn(s)
		}
	})
}

// walkAllSchemaRefs applies fn to every schema reference reachable from the
// document (see walkAllSchemas), descending into each schema once.
func walkAllSchemaRefs(spec *openapi3.T, fn func(*openapi3.SchemaRef)) {
	seen := make(map[*openapi3.Schema]bool)
	if spec.Components != nil {
		for _, ref := range spec.Components.Schemas {
			walkSchemaRef(ref, seen, fn)
		}
	}
	if spec.Paths != nil {
		for _, item := range spec.Paths.Map() {
			walkPathItemSchemas(item, seen, fn)
		}
	}
	for _, item := range spec.Webhooks {
		walkPathItemSchemas(item, seen, fn)
	}
}

// walkPathItemSchemas applies fn to the schema references of every operation on item.
func walkPathItemSchemas(item *openapi3.PathItem, seen map[*openapi3.Schema]bool, fn func(*openapi3.SchemaRef)) {
	if item == nil {
		return
	}
	for _, op := range item.Operations() {
		if op == nil {
			continue
		}
		for _, p := range op.Parameters {
			if p != nil && p.Value != nil {
				walkSchemaRef(p.Value.Schema, seen, fn)
			}
		}
		if op.RequestBody != nil && op.RequestBody.Value != nil {
			for _, mt := range op.RequestBody.Value.Content {
				if mt != nil {
					walkSchemaRef(mt.Schema, seen, fn)
				}
			}
		}
		if op.Responses != nil {
			for _, resp := range op.Responses.Map() {
				if resp == nil || resp.Value == nil {
					continue
				}
				for _, mt := range resp.Value.Content {
					if mt != nil {
						walkSchemaRef(mt.Schema, seen, fn)
					}
				}
			}
		}
	}
}

// walkSchemaRef applies fn to ref and every reference beneath it, descending
// into each schema once.
func walkSchemaRef(ref *openapi3.SchemaRef, seen map[*openapi3.Schema]bool, fn func(*openapi3.SchemaRef)) {
	if ref == nil {
		return
	}
	fn(ref)
	s := ref.Value
	if s == nil || seen[s] {
		return
	}
	seen[s] = true
	for _, child := range s.Properties {
		walkSchemaRef(child, seen, fn)
	}
	walkSchemaRef(s.Items, seen, fn)
	if s.AdditionalProperties.Schema != nil {
		walkSchemaRef(s.AdditionalProperties.Schema, seen, fn)
	}
	for _, child := range s.AllOf {
		walkSchemaRef(child, seen, fn)
	}
	for _, child := range s.AnyOf {
		walkSchemaRef(child, seen, fn)
	}
	for _, child := range s.OneOf {
		walkSchemaRef(child, seen, fn)
	}
	walkSchemaRef(s.Not, seen, fn)
}

// collectRootTags aggregates GroupTag entries from every route
func (o *Okapi) collectRootTags() openapi3.Tags {
	seen := make(map[string]*openapi3.Tag)
	for _, r := range o.routes {
		if r.isDisabled() || r.hidden {
			continue
		}
		for _, t := range r.tagInfos {
			if t.Name == "" {
				continue
			}
			if _, ok := seen[t.Name]; ok {
				continue
			}
			seen[t.Name] = &openapi3.Tag{
				Name:         t.Name,
				Description:  t.Description,
				ExternalDocs: t.ExternalDocs.ToOpenAPI(),
			}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	tags := make(openapi3.Tags, 0, len(names))
	for _, name := range names {
		tags = append(tags, seen[name])
	}
	return tags
}
func (o *Okapi) hasBearerAuth() bool {
	// Check if any route requires Bearer authentication
	for _, r := range o.routes {
		if r.bearerAuth {
			return true
		}
	}
	return false
}
func (o *Okapi) hasBasicAuth() bool {
	// Check if any route requires Basic authentication
	for _, r := range o.routes {
		if r.basicAuth {
			return true
		}
	}
	return false
}

// getOrCreateSchemaComponent creates reusable schema components for complex types
func (o *Okapi) getOrCreateSchemaComponent(schema *openapi3.SchemaRef,
	registry map[string]*SchemaInfo,
	components openapi3.Schemas) *openapi3.SchemaRef {
	if schema == nil || schema.Value == nil {
		return schema
	}

	// Only create components for object schemas (structs)
	if schema.Value.Type == nil || !schema.Value.Type.Is("object") || len(schema.Value.Properties) == 0 {
		return schema
	}

	// A struct schema depends only on its Go type, whichever unrolling of a recursive type it is.
	if m, ok := goTypeOf(schema.Value); ok {
		for componentName, schemaInfo := range registry {
			if other, ok := goTypeOf(schemaInfo.Schema.Value); ok && other.ID == m.ID {
				return &openapi3.SchemaRef{Ref: fmt.Sprintf("#/components/schemas/%s", componentName)}
			}
		}
	}

	// Try to find existing schema info in registry by comparing schema structure
	for componentName, schemaInfo := range registry {
		if o.schemasEqual(schema, schemaInfo.Schema) {
			return &openapi3.SchemaRef{Ref: fmt.Sprintf("#/components/schemas/%s", componentName)}
		}
	}

	// Generate a component name based on the schema title or structure
	componentName := o.generateComponentName(schema)

	// Ensure uniqueness
	originalName := componentName
	counter := 1
	for _, exists := registry[componentName]; exists; _, exists = registry[componentName] {
		componentName = fmt.Sprintf("%s%d", originalName, counter)
		counter++
	}

	// Register the schema as a component
	schemaInfo := &SchemaInfo{
		Schema:   schema,
		TypeName: schema.Value.Title,
		baseName: originalName,
	}
	registry[componentName] = schemaInfo
	components[componentName] = schema

	// Return a reference to the component
	return &openapi3.SchemaRef{Ref: fmt.Sprintf("#/components/schemas/%s", componentName)}
}

const extOkapiRecursiveRef = "x-okapi-recursive-ref"

// extOkapiGoType holds a struct schema's goTypeMarker until the documents are derived.
const extOkapiGoType = "x-okapi-go-type"

// goTypeMarker identifies the Go type a struct schema documents. ID is exact, so a
// schema of the type is the same whichever route or recursion reached it; Name is
// the qualifiedSchemaTypeName its component takes when another type shares its name.
type goTypeMarker struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func goTypeOf(s *openapi3.Schema) (goTypeMarker, bool) {
	if s == nil {
		return goTypeMarker{}, false
	}
	m, ok := s.Extensions[extOkapiGoType].(goTypeMarker)
	return m, ok
}

// copySchema is a shallow copy of s with its own extensions, so keywords set on it stay off s.
func copySchema(s *openapi3.Schema) *openapi3.Schema {
	c := *s
	if s.Extensions != nil {
		c.Extensions = make(map[string]any, len(s.Extensions))
		for k, v := range s.Extensions {
			c.Extensions[k] = v
		}
	}
	return &c
}

// markGoType records t on schema; kind tells apart the schemas of one type that
// document different fields, such as its form fields.
func markGoType(schema *openapi3.Schema, t reflect.Type, kind string) {
	if schema.Extensions == nil {
		schema.Extensions = make(map[string]any)
	}
	schema.Extensions[extOkapiGoType] = goTypeMarker{ID: typeID(t) + kind, Name: qualifiedSchemaTypeName(t)}
}

var (
	typeIDs    sync.Map
	nextTypeID atomic.Int64
)

// typeID is unique per reflect.Type: function-local types share their package and name.
func typeID(t reflect.Type) string {
	if id, ok := typeIDs.Load(t); ok {
		return id.(string)
	}
	id, _ := typeIDs.LoadOrStore(t, fmt.Sprintf("%s.%s#%d", t.PkgPath(), t.Name(), nextTypeID.Add(1)))
	return id.(string)
}

func stripGoTypeMarkers(spec *openapi3.T) {
	walkAllSchemas(spec, func(s *openapi3.Schema) {
		delete(s.Extensions, extOkapiGoType)
		if len(s.Extensions) == 0 {
			s.Extensions = nil
		}
	})
}

// qualifyComponentNames renames every generated component whose name is shared,
// before being made unique, by another component of a different Go type to its
// package-qualified name, so that no name depends on which was registered first.
// A component keeps its numbered name when its qualified name is taken too.
func (o *Okapi) qualifyComponentNames(spec *openapi3.T, registry map[string]*SchemaInfo) {
	groups := make(map[string][]string)
	for name, info := range registry {
		if info.baseName != "" {
			groups[info.baseName] = append(groups[info.baseName], name)
		}
	}
	taken := make(map[string]bool, len(spec.Components.Schemas))
	for name := range spec.Components.Schemas {
		taken[name] = true
	}
	renames := make(map[string]string)
	bases := make([]string, 0, len(groups))
	for base := range groups {
		bases = append(bases, base)
	}
	sort.Strings(bases)
	for _, base := range bases {
		names := groups[base]
		if len(names) < 2 {
			continue
		}
		sort.Strings(names)
		qualified := make(map[string]string, len(names))
		count := make(map[string]int)
		for _, name := range names {
			m, _ := goTypeOf(registry[name].Schema.Value)
			q := m.Name
			if q != "" {
				q = o.sanitizeComponentName(q)
			}
			qualified[name] = q
			count[q]++
		}
		for _, name := range names {
			q := qualified[name]
			if q == "" || count[q] > 1 || (q != name && taken[q]) {
				continue
			}
			delete(taken, name)
			taken[q] = true
			renames[name] = q
		}
	}
	if len(renames) == 0 {
		return
	}
	const prefix = "#/components/schemas/"
	walkAllSchemaRefs(spec, func(ref *openapi3.SchemaRef) {
		if name, ok := strings.CutPrefix(ref.Ref, prefix); ok {
			if q, ok := renames[name]; ok {
				ref.Ref = prefix + q
			}
		}
	})
	moved := make(openapi3.Schemas, len(renames))
	for name, q := range renames {
		moved[q] = spec.Components.Schemas[name]
		delete(spec.Components.Schemas, name)
	}
	for q, ref := range moved {
		spec.Components.Schemas[q] = ref
	}
}

func newRecursiveRef(t reflect.Type, target *openapi3.Schema) *openapi3.SchemaRef {
	return &openapi3.SchemaRef{
		Ref:   fmt.Sprintf("#/components/schemas/%s", t.Name()),
		Value: &openapi3.Schema{Extensions: map[string]any{extOkapiRecursiveRef: target}},
	}
}

func recursiveRefTarget(ref *openapi3.SchemaRef) *openapi3.Schema {
	if ref.Ref == "" || ref.Value == nil {
		return nil
	}
	target, _ := ref.Value.Extensions[extOkapiRecursiveRef].(*openapi3.Schema)
	return target
}

func (o *Okapi) resolveRecursiveRefs(spec *openapi3.T, registry map[string]*SchemaInfo) {
	seen := make(map[*openapi3.Schema]bool)
	var resolve func(ref *openapi3.SchemaRef)
	resolve = func(ref *openapi3.SchemaRef) {
		target := recursiveRefTarget(ref)
		if target == nil {
			return
		}
		componentRef := o.getOrCreateSchemaComponent(&openapi3.SchemaRef{Value: target}, registry, spec.Components.Schemas)
		if componentRef.Ref != "" {
			ref.Ref = componentRef.Ref
		}

		walkSchemaRef(&openapi3.SchemaRef{Value: target}, seen, resolve)
	}
	walkAllSchemaRefs(spec, resolve)
}

// schemasEqual compares two schemas for structural equality
func (o *Okapi) schemasEqual(a, b *openapi3.SchemaRef) bool {
	if a == nil || b == nil || a.Value == nil || b.Value == nil {
		return a == b
	}

	// Compare basic properties
	if a.Value.Title != b.Value.Title {
		return false
	}

	// Compare type
	if (a.Value.Type == nil) != (b.Value.Type == nil) {
		return false
	}
	if a.Value.Type != nil && b.Value.Type != nil && !a.Value.Type.Is(b.Value.Type.Slice()[0]) {
		return false
	}

	// Compare properties count
	if len(a.Value.Properties) != len(b.Value.Properties) {
		return false
	}

	// Compare required fields
	if len(a.Value.Required) != len(b.Value.Required) {
		return false
	}

	for name := range a.Value.Properties {
		if _, exists := b.Value.Properties[name]; !exists {
			return false
		}
	}

	// Same-named types, or one generic over T and over []T, agree on everything above.
	ja, errA := json.Marshal(a.Value)
	jb, errB := json.Marshal(b.Value)
	return errA == nil && errB == nil && bytes.Equal(ja, jb)
}

// generateComponentName generates a meaningful name for a schema component
func (o *Okapi) generateComponentName(schema *openapi3.SchemaRef) string {
	if schema == nil || schema.Value == nil {
		return "UnknownSchema"
	}

	if schema.Value.Title != "" {
		return o.sanitizeComponentName(schema.Value.Title)
	}

	// Handle nil Type
	if schema.Value.Type == nil {
		if len(schema.Value.Properties) > 0 {
			return "AnonymousObject"
		}
		return "UnknownSchema"
	}

	// Fallback: create name based on properties
	if len(schema.Value.Properties) > 0 {
		properties := make([]string, 0, len(schema.Value.Properties))
		for propName := range schema.Value.Properties {
			properties = append(properties, propName)
		}

		// Sort for consistency
		sort.Strings(properties)

		// Create a hash-based name if we have many properties
		if len(properties) > 3 {
			hash := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(properties, ","))))
			return fmt.Sprintf("Schema_%s", hash[:8])
		}

		// Use property names for simpler schemas, but make it cleaner
		name := strings.Join(properties, "")
		return o.sanitizeComponentName(name + "Object")
	}

	return "EmptySchema"
}

// sanitizeComponentName ensures the component name follows OpenAPI naming conventions
func (o *Okapi) sanitizeComponentName(name string) string {
	// Remove any non-alphanumeric characters except underscores
	reg := regexp.MustCompile(`[^a-zA-Z0-9_]`)
	name = reg.ReplaceAllString(name, "")

	// Ensure it starts with a letter
	if len(name) > 0 && !unicode.IsLetter(rune(name[0])) {
		name = "Schema_" + name
	}

	// Ensure it's not empty
	if name == "" {
		name = "Schema"
	}

	return name
}

// reflectToSchemaWithInfo uses SchemaRef or converts a Go type to an OpenAPI schema with type information
func reflectToSchemaWithInfo(v any) *SchemaInfo {
	// 1. if v is schemaRef or *SchemaRef use it.
	switch sr := v.(type) {
	case *openapi3.SchemaRef:
		return &SchemaInfo{
			Schema: sr,
		}
	case openapi3.SchemaRef:
		return &SchemaInfo{
			Schema: &sr,
		}
	}

	// 2. inspect the struct
	t := reflect.TypeOf(v)

	// Handle pointers
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	schema := typeToSchemaWithInfo(t, make(map[reflect.Type]*openapi3.Schema))

	return &SchemaInfo{
		Schema:   schema,
		TypeName: t.Name(),
		Package:  t.PkgPath(),
	}
}

// SchemaProvider is implemented by types that describe their own OpenAPI
// schema, such as a decimal or a custom UUID type, or a union documented with
// oneOf. The schema it returns is used wherever the type appears, in place of
// the one derived by reflection; field tags still apply on top of it.
//
// Example:
//
//	func (Decimal) OpenAPISchema() *openapi3.Schema {
//	    return &openapi3.Schema{Type: &openapi3.Types{"string"}, Format: "decimal"}
//	}
type SchemaProvider interface {
	OpenAPISchema() *openapi3.Schema
}

var schemaProviderType = reflect.TypeOf((*SchemaProvider)(nil)).Elem()

// providedSchema returns a copy of the schema type t describes through
// SchemaProvider, with a value or pointer receiver, or nil if it does not.
func providedSchema(t reflect.Type) *openapi3.Schema {
	if t.Kind() == reflect.Interface || t.Kind() == reflect.Pointer {
		return nil
	}
	var provider SchemaProvider
	switch {
	case t.Implements(schemaProviderType):
		provider = reflect.New(t).Elem().Interface().(SchemaProvider)
	case reflect.PointerTo(t).Implements(schemaProviderType):
		provider = reflect.New(t).Interface().(SchemaProvider)
	default:
		return nil
	}
	schema := provider.OpenAPISchema()
	if schema == nil {
		return nil
	}
	// Field tags are applied to the result, so it must not be shared
	clone := *schema
	return &clone
}

// schemaTypeName returns the name a schema of type t is titled and registered
// under. A generic instantiation is named after its type and its arguments
// without their packages, a slice or array argument ending in List:
// ResponseDto[pkg.Book] is ResponseDtoBook, ResponseDto[[]*pkg.Book] is
// ResponseDtoBookList and ResponseDto[map[string]pkg.Book] is
// ResponseDtoMapStringBook.
func schemaTypeName(t reflect.Type) string {
	name := t.Name()
	open := strings.IndexByte(name, '[')
	if open < 0 || !strings.HasSuffix(name, "]") {
		return name
	}
	return name[:open] + typeArgsName(name[open+1:len(name)-1], false)
}

// qualifiedSchemaTypeName is schemaTypeName with package names kept, the name a
// component takes when another type shares its schemaTypeName: recovery.Status
// is RecoveryStatus and dto.Response[recovery.Status] is ResponseRecoveryStatus.
func qualifiedSchemaTypeName(t reflect.Type) string {
	name := t.Name()
	open := strings.IndexByte(name, '[')
	if open < 0 || !strings.HasSuffix(name, "]") {
		return packageName(t.PkgPath()) + identName(name, false)
	}
	return name[:open] + typeArgsName(name[open+1:len(name)-1], true)
}

func packageName(path string) string {
	name := path[strings.LastIndexByte(path, '/')+1:]
	return identName(name, false)
}

func typeArgsName(args string, qualify bool) string {
	var b strings.Builder
	depth, start := 0, 0
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case '[':
			depth++
		case ']':
			depth--
		case ',':
			if depth == 0 {
				b.WriteString(typeExprName(args[start:i], qualify))
				start = i + 1
			}
		}
	}
	b.WriteString(typeExprName(args[start:], qualify))
	return b.String()
}

// typeExprName names a type as reflect spells it, such as []*github.com/a/pkg.Book.
func typeExprName(expr string, qualify bool) string {
	expr = strings.TrimSpace(expr)
	switch {
	case strings.HasPrefix(expr, "*"):
		return typeExprName(expr[1:], qualify)
	case strings.HasPrefix(expr, "map["):
		if end := closingBracket(expr, 3); end > 0 {
			return "Map" + typeExprName(expr[4:end], qualify) + typeExprName(expr[end+1:], qualify)
		}
	case strings.HasPrefix(expr, "["):
		if end := closingBracket(expr, 0); end > 0 {
			return typeExprName(expr[end+1:], qualify) + "List"
		}
	}
	if open := strings.IndexByte(expr, '['); open > 0 && strings.HasSuffix(expr, "]") {
		return identName(expr[:open], qualify) + typeArgsName(expr[open+1:len(expr)-1], qualify)
	}
	return identName(expr, qualify)
}

// closingBracket returns the index of the bracket matching the one at open, or -1.
func closingBracket(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// identName names an identifier such as github.com/a/pkg.Book: Book, or PkgBook with qualify.
func identName(ident string, qualify bool) string {
	if qualify {
		if dot := strings.LastIndexByte(ident, '.'); dot > 0 {
			return packageName(ident[:dot]) + identName(ident[dot+1:], false)
		}
	}
	var b strings.Builder
	for _, part := range nonIdentRe.Split(qualifiedTypeRe.ReplaceAllString(ident, ""), -1) {
		if part != "" {
			b.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return b.String()
}

var (
	qualifiedTypeRe = regexp.MustCompile(`[\w./-]*\.`)
	nonIdentRe      = regexp.MustCompile(`[^A-Za-z0-9_]+`)
)

// typeToSchemaWithInfo converts a reflect.Type to an OpenAPI SchemaRef with proper naming.
// inProgress is passed on to structToSchemaWithInfo.
func typeToSchemaWithInfo(t reflect.Type, inProgress map[reflect.Type]*openapi3.Schema) *openapi3.SchemaRef {
	if schema := providedSchema(t); schema != nil {
		return openapi3.NewSchemaRef("", schema)
	}
	switch t.Kind() {
	case reflect.String:
		return openapi3.NewSchemaRef("", openapi3.NewStringSchema())

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		schema := openapi3.NewIntegerSchema()
		if t.Kind() == reflect.Int64 {
			schema.Format = constInt64
		} else {
			schema.Format = constInt32
		}
		return openapi3.NewSchemaRef("", schema)

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		schema := openapi3.NewIntegerSchema()
		schema.Min = ptr(float64(0))
		if t.Kind() == reflect.Uint64 {
			schema.Format = constInt64
		} else {
			schema.Format = constInt32
		}
		return openapi3.NewSchemaRef("", schema)

	case reflect.Float32, reflect.Float64:
		schema := openapi3.NewFloat64Schema()
		if t.Kind() == reflect.Float32 {
			schema.Format = constFloat
		} else {
			schema.Format = constDouble
		}
		return openapi3.NewSchemaRef("", schema)

	case reflect.Bool:
		return openapi3.NewSchemaRef("", openapi3.NewBoolSchema())

	case reflect.Pointer:
		return typeToSchemaWithInfo(t.Elem(), inProgress)

	case reflect.Slice, reflect.Array:
		elemSchema := typeToSchemaWithInfo(t.Elem(), inProgress)
		schema := openapi3.NewArraySchema()
		schema.Items = elemSchema
		return openapi3.NewSchemaRef("", schema)

	case reflect.Map:
		if t.Key().Kind() == reflect.String {
			valueSchema := typeToSchemaWithInfo(t.Elem(), inProgress)
			schema := openapi3.NewObjectSchema()
			schema.AdditionalProperties = openapi3.AdditionalProperties{
				Schema: valueSchema,
			}
			return openapi3.NewSchemaRef("", schema)
		}
		return openapi3.NewSchemaRef("", openapi3.NewObjectSchema())

	case reflect.Struct:
		if t == fileHeaderType {
			return binarySchema()
		}
		return structToSchemaWithInfo(t, inProgress)

	case reflect.Interface:
		if t == multipartFileType {
			return binarySchema()
		}
		return openapi3.NewSchemaRef("", &openapi3.Schema{})

	default:
		return openapi3.NewSchemaRef("", openapi3.NewObjectSchema())
	}
}

var (
	fileHeaderType    = reflect.TypeOf(multipart.FileHeader{})
	multipartFileType = reflect.TypeOf((*multipart.File)(nil)).Elem()
)

// binarySchema returns the schema of an uploaded file.
func binarySchema() *openapi3.SchemaRef {
	schema := openapi3.NewStringSchema()
	schema.Format = "binary"
	return openapi3.NewSchemaRef("", schema)
}

func structToSchemaWithInfo(t reflect.Type, inProgress map[reflect.Type]*openapi3.Schema) *openapi3.SchemaRef {
	schemaRef, _ := structSchemaWithFields(t, inProgress)
	return schemaRef
}

// schemaField is a JSON member of a struct type, as encoding/json determines it.
type schemaField struct {
	name     string
	index    []int // field index sequence, through embedded structs
	tagged   bool  // named by a json tag
	hidden   bool
	required bool
	schema   *openapi3.Schema // nil when hidden
}

// structSchemaWithFields builds the object schema of struct type t. It also
// returns every member of t, including those hidden by another member of the
// same name, so that a struct embedding t can apply the encoding/json dominance
// rules across embedding depths (see dominantFields).
func structSchemaWithFields(t reflect.Type, inProgress map[reflect.Type]*openapi3.Schema) (*openapi3.SchemaRef, []schemaField) {
	if t == reflect.TypeOf(time.Time{}) {
		schema := openapi3.NewStringSchema()
		schema.Format = constDateTime
		return openapi3.NewSchemaRef("", schema), nil
	}

	// Dereference pointers
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if target, ok := inProgress[t]; ok {
		return newRecursiveRef(t, target), nil
	}

	schema := openapi3.NewObjectSchema()
	if t.Name() != "" {
		schema.Title = schemaTypeName(t)
		markGoType(schema, t, "")
		// Anonymous structs cannot refer to themselves, so only named ones are tracked
		inProgress[t] = schema
		defer delete(inProgress, t)
	}

	fields := make([]schemaField, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		fields = append(fields, structFieldMembers(t.Field(i), i, inProgress)...)
	}

	required := make([]string, 0)
	for _, f := range dominantFields(fields) {
		if f.hidden {
			continue
		}
		schema.WithProperty(f.name, f.schema)
		if f.required {
			required = append(required, f.name)
		}
	}

	if len(required) > 0 {
		schema.Required = required
	}

	return openapi3.NewSchemaRef("", schema), fields
}

// structFieldMembers returns the JSON members contributed by field, the i-th
// field of its struct. As in encoding/json, an embedded struct (or pointer to
// struct) without a JSON name promotes its members, whether its type is
// exported or not, while one with a JSON name is a single nested member.
func structFieldMembers(field reflect.StructField, i int, inProgress map[reflect.Type]*openapi3.Schema) []schemaField {
	isPointer := field.Type.Kind() == reflect.Pointer
	fieldType := field.Type
	for fieldType.Kind() == reflect.Pointer {
		fieldType = fieldType.Elem()
	}

	if field.Anonymous {
		// Embedded fields of unexported non-struct types are ignored
		if !field.IsExported() && fieldType.Kind() != reflect.Struct {
			return nil
		}
	} else if !field.IsExported() {
		// Skip unexported fields
		return nil
	}

	jsonName := getJSONFieldName(field)
	if jsonName == "-" {
		return nil
	}
	tagName, _, _ := strings.Cut(field.Tag.Get(tagJSON), ",")
	hidden := field.Tag.Get(tagHidden) == constTRUE

	// Promote the members of an embedded struct
	if field.Anonymous && fieldType.Kind() == reflect.Struct && tagName == "" {
		_, embedded := structSchemaWithFields(fieldType, inProgress)
		members := make([]schemaField, 0, len(embedded))
		for _, member := range embedded {
			member.index = append([]int{i}, member.index...)
			member.hidden = member.hidden || hidden
			members = append(members, member)
		}
		return members
	}

	member := schemaField{
		name:   jsonName,
		index:  []int{i},
		tagged: tagName != "",
		hidden: hidden,
		// Required, check both the required tag and standard logic
		required: isRequiredFieldWithTag(field),
	}
	if hidden {
		// Not documented, but still hides promoted members of the same name
		return []schemaField{member}
	}

	// Create schema for the field type
	fieldSchema := typeToSchemaWithInfo(fieldType, inProgress)
	if fieldSchema.Ref == "" && fieldSchema.Value != nil && fieldSchema.Value.Title != "" {
		// A named struct's schema is also the target its recursive references become a component
		// of, so the field's own keywords go on a copy.
		fieldSchema = openapi3.NewSchemaRef("", copySchema(fieldSchema.Value))
	}
	if fieldSchema.Ref != "" {
		// A reference cannot carry sibling keywords in OpenAPI 3.0, so the
		// field's own keywords (nullable, description, ...) go on a wrapper.
		fieldSchema = openapi3.NewSchemaRef("", &openapi3.Schema{AllOf: openapi3.SchemaRefs{fieldSchema}})
	}

	// Pointer fields are nullable. Recorded here as the version-agnostic
	// `nullable` flag (valid in 3.0); converted to a `["...","null"]` type
	// array when the 3.1 document is derived.
	if isPointer && fieldSchema.Value != nil {
		fieldSchema.Value.Nullable = true
	}

	// Apply validation tags from the field
	applyValidationTags(fieldSchema.Value, field.Tag, fieldType)

	// Description
	if desc := field.Tag.Get(tagDescription); desc != "" {
		fieldSchema.Value.Description = desc
	}
	if desc := field.Tag.Get(tagDoc); desc != "" {
		fieldSchema.Value.Description = desc
	}

	// Deprecated
	if deprecated := field.Tag.Get(tagDeprecated); deprecated == constTRUE {
		fieldSchema.Value.Deprecated = true
	}

	member.schema = fieldSchema.Value
	return []schemaField{member}
}

// dominantFields returns, in field order, the members encoding/json serializes:
// among members sharing a name, the least deeply embedded one wins, and a
// tagged one wins over untagged ones at the same depth. A name no member wins
// is dropped.
func dominantFields(fields []schemaField) []schemaField {
	winners := make(map[string]int, len(fields))
	ambiguous := make(map[string]bool)
	for i, f := range fields {
		best, ok := winners[f.name]
		if !ok {
			winners[f.name] = i
			continue
		}
		switch d := dominance(f, fields[best]); {
		case d > 0:
			winners[f.name] = i
			delete(ambiguous, f.name)
		case d == 0:
			ambiguous[f.name] = true
		}
	}

	dominant := make([]schemaField, 0, len(winners))
	for i, f := range fields {
		if winners[f.name] == i && !ambiguous[f.name] {
			dominant = append(dominant, f)
		}
	}
	return dominant
}

// dominance compares two members of the same name: positive when a dominates
// b, negative when b dominates a, and zero when neither does.
func dominance(a, b schemaField) int {
	if len(a.index) != len(b.index) {
		return len(b.index) - len(a.index)
	}
	switch {
	case a.tagged == b.tagged:
		return 0
	case a.tagged:
		return 1
	default:
		return -1
	}
}

// getJSONFieldName extracts the JSON field name from struct tags
func getJSONFieldName(field reflect.StructField) string {
	jsonTag := field.Tag.Get("json")
	if jsonTag == "" {
		return field.Name
	}

	parts := strings.Split(jsonTag, ",")
	name := parts[0]

	if name == "" {
		return field.Name
	}

	return name
}

// isRequiredFieldWithTag determines if a struct field is required
func isRequiredFieldWithTag(field reflect.StructField) bool {
	// First check explicit "required" tag
	if requiredTag := field.Tag.Get("required"); requiredTag == constTRUE {
		return true
	}

	jsonTag := field.Tag.Get("json")
	validateTag := field.Tag.Get("validate")

	// Check if omitempty is present in json tag
	if strings.Contains(jsonTag, "omitempty") {
		return false
	}

	// Check if required is present in validate tag
	if strings.Contains(validateTag, "required") {
		return true
	}

	return false
}

// applyValidationTags applies struct tag validations to the schema of a field
// of type t (pointers dereferenced)
func applyValidationTags(schema *openapi3.Schema, tag reflect.StructTag, t reflect.Type) {
	// Description
	if desc := tag.Get(tagDescription); desc != "" {
		schema.Description = desc
	}
	if desc := tag.Get(tagDoc); desc != "" {
		schema.Description = desc
	}

	applyStringSchemaTags(schema, tag)
	applyNumericSchemaTags(schema, tag)
	applyArraySchemaTags(schema, tag)

	// Enum validation
	if enum := tag.Get(tagEnum); enum != "" {
		values := strings.Split(enum, ",")
		schema.Enum = make([]interface{}, len(values))
		for i, v := range values {
			schema.Enum[i] = strings.TrimSpace(v)
		}
	}
	// Example, as a JSON value of the field's type
	if example := tag.Get(tagExample); example != "" {
		schema.Example = parseTagValue(example, t)
	}
	// Const (OpenAPI 3.1). Stored as a marker extension on the version-agnostic
	// schema; promoted to a real `const` for 3.1 and stripped for 3.0.
	if constVal := tag.Get(tagConst); constVal != "" {
		if schema.Extensions == nil {
			schema.Extensions = make(map[string]any)
		}
		schema.Extensions[extOkapiConst] = constVal
	}
	// Schema annotations mapped directly to OpenAPI keywords.
	if tag.Get(tagReadOnly) == constTRUE {
		schema.ReadOnly = true
	}
	if tag.Get(tagWriteOnly) == constTRUE {
		schema.WriteOnly = true
	}
	if tag.Get(tagNullable) == constTRUE {
		schema.Nullable = true
	}
}

// parseTagValue reads a struct tag value as a JSON value of a field of type t
// (pointers dereferenced): an integer, number or boolean for such fields, and
// any JSON value for arrays, slices, maps, structs and interfaces. A value that
// cannot be read that way, or belongs to a string field, is returned as is.
func parseTagValue(value string, t reflect.Type) any {
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if v, err := strconv.ParseInt(value, 10, t.Bits()); err == nil {
			return v
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if v, err := strconv.ParseUint(value, 10, t.Bits()); err == nil {
			return v
		}
	case reflect.Float32, reflect.Float64:
		// JSON has no NaN or infinity
		if v, err := strconv.ParseFloat(value, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			return v
		}
	case reflect.Bool:
		if v, err := strconv.ParseBool(value); err == nil {
			return v
		}
	case reflect.Slice, reflect.Array, reflect.Map, reflect.Struct, reflect.Interface:
		// time.Time is documented as a date-time string
		if t == reflect.TypeOf(time.Time{}) {
			return value
		}
		var v any
		if err := json.Unmarshal([]byte(value), &v); err == nil && v != nil {
			return v
		}
	}
	return value
}

// applyStringSchemaTags applies minLength, maxLength, pattern, and format.
func applyStringSchemaTags(schema *openapi3.Schema, tag reflect.StructTag) {
	if maxLen := tag.Get(tagMaxLength); maxLen != "" {
		if val, err := strconv.ParseUint(maxLen, 10, 64); err == nil {
			schema.MaxLength = ptr(val)
		}
	}
	if minLen := tag.Get(tagMinLength); minLen != "" {
		if val, err := strconv.ParseUint(minLen, 10, 64); err == nil {
			schema.MinLength = val
		}
	}
	if pattern := tag.Get(tagPattern); pattern != "" {
		schema.Pattern = pattern
	}
	if format := tag.Get(tagFormat); format != "" {
		schema.Format = format
	}
}

// applyNumericSchemaTags applies min, max, exclusive bounds, and multipleOf.
func applyNumericSchemaTags(schema *openapi3.Schema, tag reflect.StructTag) {
	if maxTag := tag.Get(tagMax); maxTag != "" {
		if val, err := strconv.ParseFloat(maxTag, 64); err == nil {
			schema.Max = ptr(val)
		}
	}
	if minTag := tag.Get(tagMin); minTag != "" {
		if val, err := strconv.ParseFloat(minTag, 64); err == nil {
			schema.Min = ptr(val)
		}
	}
	// Exclusive bounds. The base document is OpenAPI 3.0, where these are
	// booleans modifying minimum/maximum; the bound goes in Min/Max with the
	// flag set. transformSchemaTo31 rewrites this to the 3.1 numeric form.
	if exclusiveMin := tag.Get(tagExclusiveMin); exclusiveMin != "" {
		if val, err := strconv.ParseFloat(exclusiveMin, 64); err == nil {
			schema.Min = ptr(val)
			schema.ExclusiveMin = openapi3.ExclusiveBound{Bool: ptr(true)}
		}
	}
	if exclusiveMax := tag.Get(tagExclusiveMax); exclusiveMax != "" {
		if val, err := strconv.ParseFloat(exclusiveMax, 64); err == nil {
			schema.Max = ptr(val)
			schema.ExclusiveMax = openapi3.ExclusiveBound{Bool: ptr(true)}
		}
	}
	if multipleOf := tag.Get(tagMultipleOf); multipleOf != "" {
		if val, err := strconv.ParseFloat(multipleOf, 64); err == nil {
			schema.MultipleOf = ptr(val)
		}
	}
}

// applyArraySchemaTags applies slice item constraints and object property counts.
func applyArraySchemaTags(schema *openapi3.Schema, tag reflect.StructTag) {
	if maxItems := tag.Get(tagMaxItems); maxItems != "" {
		if val, err := strconv.ParseUint(maxItems, 10, 64); err == nil {
			schema.MaxItems = ptr(val)
		}
	}
	if minItems := tag.Get(tagMinItems); minItems != "" {
		if val, err := strconv.ParseUint(minItems, 10, 64); err == nil {
			schema.MinItems = val
		}
	}
	if uniqueItems := tag.Get(tagUniqueItems); uniqueItems == constTRUE {
		schema.UniqueItems = true
	}
	if maxProps := tag.Get(tagMaxProperties); maxProps != "" {
		if val, err := strconv.ParseUint(maxProps, 10, 64); err == nil {
			schema.MaxProps = ptr(val)
		}
	}
	if minProps := tag.Get(tagMinProperties); minProps != "" {
		if val, err := strconv.ParseUint(minProps, 10, 64); err == nil {
			schema.MinProps = val
		}
	}
}

// extractPathParams extracts path parameters from a route path
// Supports patterns like:
// - /users/{id} -> id (string)
// - /users/:id -> id (string)
// - /users/{user_id} -> user_id (string)
// - /users/{id:int} -> id (int)
// - /users/:id:int -> id (int)
// - /users/{user_id:uuid} -> user_id (uuid)
func extractPathParams(path string) []*openapi3.ParameterRef {
	params := []*openapi3.ParameterRef{}
	seen := map[string]struct{}{}

	// {id} or {id:type}
	braceRe := regexp.MustCompile(`\{([a-zA-Z_][a-zA-Z0-9_]*)(?::([^}]+))?\}`)

	// :id or :id:type
	colonRe := regexp.MustCompile(`:([a-zA-Z_][a-zA-Z0-9_]*)(?::([^/]+))?`)

	// 1 Extract { } params
	braceMatches := braceRe.FindAllStringSubmatch(path, -1)
	for _, match := range braceMatches {
		name := match[1]
		typ := ""

		if len(match) > 2 && match[2] != "" {
			typ = normalizeType(match[2])
		} else {
			typ = inferTypeFromParamName(name)
		}

		seen[name] = struct{}{}
		params = append(params, buildPathParam(name, typ))
	}

	// 2 Remove { } segments before scanning for :params
	cleanPath := braceRe.ReplaceAllString(path, "")

	// 3 Extract :params safely
	colonMatches := colonRe.FindAllStringSubmatch(cleanPath, -1)
	for _, match := range colonMatches {
		name := match[1]
		if _, exists := seen[name]; exists {
			continue
		}

		typ := ""
		if len(match) > 2 && match[2] != "" {
			typ = normalizeType(match[2])
		} else {
			typ = inferTypeFromParamName(name)
		}

		seen[name] = struct{}{}
		params = append(params, buildPathParam(name, typ))
	}

	return params
}
func buildPathParam(name, typ string) *openapi3.ParameterRef {
	return &openapi3.ParameterRef{
		Value: &openapi3.Parameter{
			Name:        name,
			In:          paramPath,
			Required:    true,
			Schema:      getSchemaForType(typ),
			Description: generateParamDescription(name, typ),
		},
	}
}

// ExtractPathParams extracts all struct fields with "path" or "param" tags
func extractPathParamsFromStruct(v any) []*openapi3.ParameterRef {
	if v == nil {
		return nil
	}

	val := reflect.ValueOf(v)
	typ := val.Type()

	// Handle pointer types
	if typ.Kind() == reflect.Pointer {
		if val.IsNil() {
			return nil
		}
		val = val.Elem()
		typ = val.Type()
	}

	// Must be a struct
	if typ.Kind() != reflect.Struct {
		return nil
	}

	var params []*openapi3.ParameterRef

	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)

		// Check for "path" or "param" tag
		paramName := getPathParamName(field)
		if paramName == "" {
			continue
		}

		info := extractFieldInfo(field)
		if info.description == "" {
			info.description = generateParamDescription(paramName, getFieldTypeName(field.Type))
		}
		param := createParameter(paramName, paramPath, info)
		param.Value.Required = true
		params = append(params, param)
	}
	return params
}

// getPathParamName extracts the parameter name from "path" or "param" struct tags.
func getPathParamName(field reflect.StructField) string {
	// Check "path" tag first
	if tag := field.Tag.Get(tagPath); tag != "" {
		return parseTagName(tag)
	}

	// Check "param" tag
	if tag := field.Tag.Get(tagParam); tag != "" {
		return parseTagName(tag)
	}

	return ""
}

// parseTagName extracts the name from a tag value
func parseTagName(tag string) string {
	if tag == "-" {
		return ""
	}
	name, _, _ := strings.Cut(tag, ",")
	if name == "" {
		return ""
	}

	return name
}

// getFieldTypeName returns the string representation of a reflect.Type
func getFieldTypeName(t reflect.Type) string {
	switch t.Kind() {
	case reflect.String:
		return constString
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return constInt
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return constUint
	case reflect.Float32, reflect.Float64:
		return constFloat
	case reflect.Bool:
		return constBool
	case reflect.Pointer:
		return getFieldTypeName(t.Elem())
	default:
		return t.String()
	}
}

func normalizeType(t string) string {
	switch strings.ToLower(t) {
	case constInt, "integer":
		return constInt
	case constInt64:
		return constInt64
	case constFloat, "float32":
		return constFloat
	case constFloat64, "double":
		return constFloat64
	case constBool, "boolean":
		return constBool
	case constUUID:
		return constUUID
	case constDate:
		return constDate
	case "datetime", "date-time":
		return constDateTime
	case "string":
		return constString
	default:
		return t
	}
}

// inferTypeFromParamName attempts to infer the parameter type from its name
func inferTypeFromParamName(name string) string {
	n := strings.ToLower(name)
	//  Explicit identifier patterns (highest priority)
	// id, user_id, order_id, etc.
	if n == "id" || strings.HasSuffix(n, "_id") {
		return constUUID
	}
	if strings.HasSuffix(n, "id") {
		return constString
	}

	// Pagination & numeric counters
	if strings.Contains(n, "count") ||
		strings.Contains(n, "total") ||
		strings.Contains(n, "limit") ||
		strings.Contains(n, "offset") ||
		strings.Contains(n, "page") ||
		strings.Contains(n, "size") ||
		strings.Contains(n, "number") ||
		strings.Contains(n, "index") {
		return constInt
	}

	// Date & time (timestamps)
	if strings.Contains(n, "created_at") ||
		strings.Contains(n, "updated_at") ||
		strings.Contains(n, "deleted_at") ||
		strings.HasSuffix(n, "_at") ||
		strings.Contains(n, "timestamp") {
		return constDateTime
	}

	// Pure date (not time)
	if strings.Contains(n, "date") ||
		strings.HasSuffix(n, "_on") {
		return constDate
	}

	// Boolean flags
	if strings.HasPrefix(n, "is_") ||
		strings.HasPrefix(n, "has_") ||
		strings.HasPrefix(n, "can_") ||
		strings.HasPrefix(n, "should_") ||
		strings.HasPrefix(n, "enable") ||
		strings.HasPrefix(n, "disable") ||
		strings.HasPrefix(n, "active") {
		return constBool
	}
	return constString
}

// generateParamDescription generates a human-readable description for a parameter
func generateParamDescription(name, typ string) string {
	// Convert snake_case to human readable
	words := strings.Split(strings.ReplaceAll(name, "_", " "), " ")
	for i, word := range words {
		if len(word) > 0 {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	readable := strings.Join(words, " ")

	switch typ {
	case "uuid":
		return fmt.Sprintf("%s identifier", readable)
	case "int":
		return fmt.Sprintf("%s (integer)", readable)
	case "bool":
		return fmt.Sprintf("%s (boolean)", readable)
	case "date":
		return fmt.Sprintf("%s (date)", readable)
	case "date-time":
		return fmt.Sprintf("%s (date-time)", readable)
	default:
		return readable
	}
}

func getSchemaForType(typ string) *openapi3.SchemaRef {
	switch strings.ToLower(typ) {
	case "string":
		return openapi3.NewSchemaRef("", openapi3.NewStringSchema())
	case "int", "integer":
		return openapi3.NewSchemaRef("", openapi3.NewInt32Schema())
	case "int64":
		return openapi3.NewSchemaRef("", openapi3.NewInt64Schema())
	case "float", "float32":
		schema := openapi3.NewFloat64Schema()
		schema.Format = "float"
		return openapi3.NewSchemaRef("", schema)
	case "float64", "double":
		return openapi3.NewSchemaRef("", openapi3.NewFloat64Schema())
	case "bool", "boolean":
		return openapi3.NewSchemaRef("", openapi3.NewBoolSchema())
	case "uuid":
		schema := openapi3.NewStringSchema()
		schema.Format = constUUID
		return openapi3.NewSchemaRef("", schema)
	case "date":
		schema := openapi3.NewStringSchema()
		schema.Format = constDate
		return openapi3.NewSchemaRef("", schema)
	case "datetime", constDateTime:
		schema := openapi3.NewStringSchema()
		schema.Format = constDateTime
		return openapi3.NewSchemaRef("", schema)
	default:
		return openapi3.NewSchemaRef("", openapi3.NewStringSchema())
	}
}
func addSecurity(spec *openapi3.T, op *openapi3.Operation, r *Route) {
	if r.bearerAuth {
		op.Security = &openapi3.SecurityRequirements{
			openapi3.SecurityRequirement{
				"BearerAuth": {},
			},
		}
	}
	if r.basicAuth {
		if op.Security == nil {
			op.Security = &openapi3.SecurityRequirements{}
		}
		*op.Security = append(*op.Security, openapi3.SecurityRequirement{
			"BasicAuth": {},
		})
	}
	if len(r.security) != 0 {
		// Initialize an empty slice for security requirements
		op.Security = &openapi3.SecurityRequirements{}
		for _, sec := range r.security {
			valid := true
			for scheme := range sec {
				if _, exists := spec.Components.SecuritySchemes[scheme]; !exists {
					slog.Warn("Security scheme not defined in OpenAPI spec", "scheme", scheme)
					valid = false
					break
				}
			}
			if valid {
				*op.Security = append(*op.Security, sec)
			}
		}
	}

}

// normalizeToStructPointer ensures the input is a pointer to a struct.
// It accepts both struct values and struct pointers, auto-converting
// structs to pointers when needed.
func normalizeToStructPointer(input any, inputType string) reflect.Value {
	v := reflect.ValueOf(input)

	// If a struct was passed, wrap it into a pointer
	if v.Kind() == reflect.Struct {
		_ptr := reflect.New(v.Type())
		_ptr.Elem().Set(v)
		v = _ptr
	}

	if v.Kind() != reflect.Pointer || v.IsNil() {
		panic(fmt.Sprintf(
			"Invalid %s: expected struct or non-nil pointer to struct, but got %T. "+
				"Example: My%s{} or &My%s{}",
			inputType, input, capitalize(inputType), capitalize(inputType),
		))
	}

	elem := v.Elem()
	if elem.Kind() != reflect.Struct {
		panic(fmt.Sprintf(
			"Invalid %s: expected struct or non-nil pointer to struct, but got %T",
			inputType, input,
		))
	}

	return elem
}

// extractFieldInfo extracts common field information
func extractFieldInfo(field reflect.StructField) fieldInfo {
	description := field.Tag.Get(tagDescription)
	if description == "" {
		description = field.Tag.Get(tagDoc)
	}
	return fieldInfo{
		field:       field,
		required:    isRequiredParam(field),
		description: description,
	}
}

// isRequiredParam reports whether a parameter or form field is required,
// through a `required:"true"` tag or a `required` validate rule.
func isRequiredParam(field reflect.StructField) bool {
	if field.Tag.Get(tagRequired) == constTRUE {
		return true
	}
	for _, rule := range strings.Split(field.Tag.Get("validate"), ",") {
		if strings.TrimSpace(rule) == "required" {
			return true
		}
	}
	return false
}

// fieldValueSchema returns the schema of a parameter, header or form field,
// with the constraints its tags declare.
func fieldValueSchema(field reflect.StructField) *openapi3.SchemaRef {
	t := field.Type
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	schema := typeToSchemaWithInfo(t, make(map[reflect.Type]*openapi3.Schema))
	if schema.Value == nil {
		return schema
	}
	applyValidationTags(schema.Value, field.Tag, t)
	if def := field.Tag.Get(tagDefault); def != "" {
		schema.Value.Default = parseTagValue(def, t)
	}
	if field.Tag.Get(tagDeprecated) == constTRUE {
		schema.Value.Deprecated = true
	}
	// The description belongs to the parameter
	schema.Value.Description = ""
	return schema
}

// createParameter creates an OpenAPI parameter
func createParameter(name, location string, info fieldInfo) *openapi3.ParameterRef {
	return &openapi3.ParameterRef{
		Value: &openapi3.Parameter{
			Name:        name,
			In:          location,
			Required:    info.required,
			Schema:      fieldValueSchema(info.field),
			Description: info.description,
			Deprecated:  info.field.Tag.Get(tagDeprecated) == constTRUE,
		},
	}
}

// parameters returns the route's documented parameters: path, query, header
// and cookie, in that order.
func (r *Route) parameters() openapi3.Parameters {
	params := make(openapi3.Parameters, 0, len(r.pathParams)+len(r.queryParams)+len(r.headers)+len(r.cookies))
	params = append(params, r.pathParams...)
	params = append(params, r.queryParams...)
	params = append(params, r.headers...)
	return append(params, r.cookies...)
}

// createHeader creates an OpenAPI Response Header
// The name is the key of the headers map: OpenAPI forbids repeating it.
func createHeader(info fieldInfo) *openapi3.HeaderRef {
	return &openapi3.HeaderRef{
		Value: &openapi3.Header{
			Parameter: openapi3.Parameter{
				Required:    info.required,
				Schema:      fieldValueSchema(info.field),
				Description: info.description,
			},
		},
	}
}

// processField processes a single struct field for parameter extraction
// status is the status code a response struct is documented for.
func (r *Route) processField(info fieldInfo, isRequest bool, status int) bool {
	sf := info.field

	// Header parameter
	if isRequest {
		if key := sf.Tag.Get(tagHeader); key != "" {
			param := createParameter(key, paramHeader, info)
			r.headers = append(r.headers, param)
			return true
		}
	} else if key := sf.Tag.Get(tagHeader); key != "" {
		// A response struct's headers belong to its status only
		r.addStatusHeader(status, key, createHeader(info))
		return true
	}

	// Cookie parameter. A response cookie is a Set-Cookie header, not a
	// parameter, so it is only recognized as a binding.
	if key := sf.Tag.Get(tagCookie); key != "" {
		if isRequest {
			r.cookies = append(r.cookies, createParameter(key, paramCookie, info))
		}
		return true
	}

	// Query parameter (request only)
	if isRequest {
		if key := sf.Tag.Get(tagQuery); key != "" {
			param := createParameter(key, paramQuery, info)
			r.queryParams = append(r.queryParams, param)
			return true
		}

		// Path parameter (request only)
		if key := sf.Tag.Get(tagPath); key != "" {
			// Path params are handled elsewhere
			return true
		}
		// Path parameter (request only)
		if key := sf.Tag.Get(tagParam); key != "" {
			return true
		}
	}

	// Body field
	if sf.Name == bodyField {
		r.processBodyField(sf, isRequest, status)
		return true
	}

	return false
}

// processBodyField processes a body field, of a response for status when
// isRequest is false
func (r *Route) processBodyField(field reflect.StructField, isRequest bool, status int) {
	if isRequest {
		r.setRequestBody(reflect.New(field.Type).Interface())
		// A nil pointer body is allowed
		r.requestOptional = field.Type.Kind() == reflect.Pointer
		return
	}
	bodyPtr := reflect.New(field.Type)
	r.responses[status] = reflectToSchemaWithInfo(bodyPtr.Interface()).Schema
}

// setRequestBody documents v as the request body, as a form when v is a
// struct with form fields and as JSON otherwise.
func (r *Route) setRequestBody(v any) {
	r.requestOptional = false
	t := reflect.TypeOf(v)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t != nil && t.Kind() == reflect.Struct {
		if schema, contentTypes := formSchema(t, false); schema != nil {
			r.request = schema
			r.requestContentTypes = contentTypes
			return
		}
	}
	r.request = reflectToSchemaWithInfo(v).Schema
	r.requestContentTypes = nil
}

// formSchema returns the schema of the fields of struct type t that are bound
// from a form, with the media types it is accepted as: multipart/form-data
// when one of them is a file, and URL-encoded or multipart forms otherwise. It
// returns nil when t has no form field. With skipParams, fields that are also
// tagged as a path, query, header or cookie parameter are left out, as they
// are documented as parameters.
func formSchema(t reflect.Type, skipParams bool) (*openapi3.SchemaRef, []string) {
	schema := openapi3.NewObjectSchema()
	schema.Title = schemaTypeName(t)
	markGoType(schema, t, fmt.Sprintf("#form,skipParams=%t", skipParams))
	hasFile := false
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		name := parseTagName(field.Tag.Get(tagForm))
		if name == "" || !field.IsExported() || field.Tag.Get(tagHidden) == constTRUE {
			continue
		}
		if skipParams && hasParamTag(field) {
			continue
		}
		hasFile = hasFile || isFileType(field.Type)

		fieldSchema := fieldValueSchema(field)
		if fieldSchema.Value != nil {
			if desc := extractFieldInfo(field).description; desc != "" {
				fieldSchema.Value.Description = desc
			}
		}
		schema.WithPropertyRef(name, fieldSchema)
		if isRequiredParam(field) {
			schema.Required = append(schema.Required, name)
		}
	}
	if len(schema.Properties) == 0 {
		return nil, nil
	}
	if hasFile {
		return openapi3.NewSchemaRef("", schema), []string{constFormData}
	}
	return openapi3.NewSchemaRef("", schema), []string{constFormURLEncoded, constFormData}
}

// hasBody reports whether requests to the route carry a body. A GET or HEAD
// request has none: its form values come from the query string.
func (r *Route) hasBody() bool {
	return r.Method != http.MethodGet && r.Method != http.MethodHead
}

// hasParamTag reports whether field is bound from a path, query, header or
// cookie parameter.
func hasParamTag(field reflect.StructField) bool {
	for _, tag := range []string{tagPath, tagParam, tagQuery, tagHeader, tagCookie} {
		if field.Tag.Get(tag) != "" {
			return true
		}
	}
	return false
}

// isFileType reports whether a field of type t is bound from an uploaded file.
func isFileType(t reflect.Type) bool {
	if t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	return t == reflect.PointerTo(fileHeaderType) || t == multipartFileType
}

// processFields processes all fields in a struct, a response for status when
// isRequest is false
func (r *Route) processFields(v reflect.Value, t reflect.Type, isRequest bool, status int) bool {
	hasExplicitBinding := false

	for i := 0; i < v.NumField(); i++ {
		fInfo := extractFieldInfo(t.Field(i))
		if r.processField(fInfo, isRequest, status) {
			hasExplicitBinding = true
		}
	}

	// Without a Body field, form fields are bound from the request body
	if isRequest && r.hasBody() && !hasBodyField(v.Addr().Interface()) {
		if schema, contentTypes := formSchema(t, true); schema != nil {
			r.request = schema
			r.requestContentTypes = contentTypes
			r.requestOptional = false
			hasExplicitBinding = true
		}
	}

	return hasExplicitBinding
}

// getResponseStatus extracts the HTTP status code from response struct
func getResponseStatus(v reflect.Value) int {
	return responseStatusOr(v, defaultStatus)
}

func responseStatusOr(v reflect.Value, fallback int) int {
	if statusField := v.FieldByName("Status"); statusField.IsValid() && statusField.Kind() == reflect.Int && int(statusField.Int()) > 0 {
		return int(statusField.Int())
	}
	return fallback
}

func (r *Route) generateResponseSchema(input any) {
	r.generateResponseSchemaAt(input, defaultStatus)
}

// generateResponseSchemaAt documents input under fallback when its struct sets no Status.
func (r *Route) generateResponseSchemaAt(input any, fallback int) {
	v := normalizeToStructPointer(input, "response")
	t := v.Type()
	status := responseStatusOr(v, fallback)

	// A description on the Status field describes the response
	if sf, ok := t.FieldByName("Status"); ok {
		if desc := extractFieldInfo(sf).description; desc != "" {
			DocResponseDescription(status, desc)(r)
		}
	}

	hasExplicitBinding := r.processFields(v, t, false, status)

	// Fallback: if no explicit binding, use whole struct as body
	if !hasExplicitBinding {
		r.responses[status] = reflectToSchemaWithInfo(input).Schema
	}
}

func (r *Route) generateRequestSchema(input any) {
	v := normalizeToStructPointer(input, "request")
	t := v.Type()

	hasExplicitBinding := r.processFields(v, t, true, 0)

	// Fallback: if no explicit binding, use whole struct as body
	if !hasExplicitBinding {
		if r.hasBody() {
			r.setRequestBody(input)
		} else {
			r.request = reflectToSchemaWithInfo(input).Schema
		}
	}
	r.mergePathParams(extractPathParamsFromStruct(input))
}

// mergePathParams adds params to the route's path parameters, replacing any
// already documented under the same name.
func (r *Route) mergePathParams(params []*openapi3.ParameterRef) {
	for _, param := range params {
		replaced := false
		for i, existing := range r.pathParams {
			if existing.Value != nil && existing.Value.Name == param.Value.Name {
				r.pathParams[i] = param
				replaced = true
				break
			}
		}
		if !replaced {
			r.pathParams = append(r.pathParams, param)
		}
	}
}
