package restful

// Copyright 2013 Ernest Micklei. All rights reserved.
// Use of this source code is governed by a license
// that can be found in the LICENSE file.

import (
	"net/http"
	"strconv"
	"strings"
)

// RouteFunction declares the signature of a function that can be bound to a Route.
type RouteFunction func(*Request, *Response)

// RouteSelectionConditionFunction declares the signature of a function that
// can be used to add extra conditional logic when selecting whether the route
// matches the HTTP request.
type RouteSelectionConditionFunction func(httpRequest *http.Request) bool

// Route binds a HTTP Method,Path,Consumes combination to a RouteFunction.
type Route struct {
	ExtensionProperties
	Method   string
	Produces []string
	Consumes []string
	Path     string // webservice root path + described path
	Function RouteFunction
	Filters  []FilterFunction
	If       []RouteSelectionConditionFunction

	// cached values for dispatching
	relativePath string
	pathParts    []string
	pathExpr     *pathExpression // cached compilation of relativePath as RegExp

	// documentation
	Doc                     string
	Notes                   string
	Operation               string
	ParameterDocs           []*Parameter
	ResponseErrors          map[int]ResponseError
	DefaultResponse         *ResponseError
	ReadSample, WriteSample interface{}   // structs that model an example request or response payload
	WriteSamples            []interface{} // if more than one return types is possible (oneof) then this will contain multiple values

	// Extra information used to store custom information about the route.
	Metadata map[string]interface{}

	// marks a route as deprecated
	Deprecated bool

	//Overrides the container.contentEncodingEnabled
	contentEncodingEnabled *bool

	// indicate route path has custom verb
	hasCustomVerb bool

	// if a request does not include a content-type header then
	// depending on the method, it may return a 415 Unsupported Media
	// Must have uppercase HTTP Method names such as GET,HEAD,OPTIONS,...
	allowedMethodsWithoutContentType []string
}

// Initialize for Route
func (r *Route) postBuild() {
	r.pathParts = tokenizePath(r.Path)
	r.hasCustomVerb = hasCustomVerb(r.Path)
}

// Create Request and Response from their http versions
func (r *Route) wrapRequestResponse(httpWriter http.ResponseWriter, httpRequest *http.Request, pathParams map[string]string) (*Request, *Response) {
	wrappedRequest := NewRequest(httpRequest)
	wrappedRequest.pathParameters = pathParams
	wrappedRequest.selectedRoute = r
	wrappedResponse := NewResponse(httpWriter)
	wrappedResponse.requestAccept = httpRequest.Header.Get(HEADER_Accept)
	wrappedResponse.routeProduces = r.Produces
	return wrappedRequest, wrappedResponse
}

// normalizeMediaType lowercases a media type and strips its parameters;
// media types and parameter names are case-insensitive (RFC 9110, 8.3.1).
func normalizeMediaType(mediaType string) string {
	if params := strings.Index(mediaType, ";"); params != -1 {
		mediaType = mediaType[:params]
	}
	return strings.ToLower(strings.TrimSpace(mediaType))
}

// mediaRangeMatches reports whether a media range ("*/*", "type/*" or an
// exact type) matches a concrete media type. Both must be normalized.
func mediaRangeMatches(mediaRange, mediaType string) bool {
	if mediaRange == "*/*" {
		return true
	}
	if strings.HasSuffix(mediaRange, "/*") {
		return strings.HasPrefix(mediaType, mediaRange[:len(mediaRange)-1])
	}
	return mediaRange == mediaType
}

type acceptRange struct {
	mediaRange  string
	quality     float64
	specificity int // 0 for */*, 1 for type/*, 2 for an exact type
}

// parseAcceptRanges parses an Accept header value into media ranges with
// their quality. A range whose q parameter cannot be parsed is dropped,
// as sortedMimes drops it.
func parseAcceptRanges(accept string) []acceptRange {
	var ranges []acceptRange
	for _, each := range strings.Split(accept, ",") {
		parts := strings.Split(each, ";")
		mediaRange := normalizeMediaType(parts[0])
		if mediaRange == "" {
			continue
		}
		quality := 1.0
		valid := true
		for _, param := range parts[1:] {
			name, value, found := strings.Cut(param, "=")
			if !found || !strings.EqualFold(strings.TrimSpace(name), qFactorWeightingKey) {
				continue
			}
			f, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				valid = false
			} else {
				quality = f
			}
			break
		}
		if !valid {
			continue
		}
		specificity := 2
		switch {
		case mediaRange == "*/*":
			specificity = 0
		case strings.HasSuffix(mediaRange, "/*"):
			specificity = 1
		}
		ranges = append(ranges, acceptRange{mediaRange, quality, specificity})
	}
	return ranges
}

// Return whether the mimeType matches to what this Route can produce.
// A quality of 0 means "not acceptable" (RFC 9110, 12.4.2) and the most
// specific matching media range decides, so "application/json;q=0" does
// not match a route producing only JSON even next to "*/*;q=0.5".
func (r Route) matchesAccept(mimeTypesWithQuality string) bool {
	ranges := parseAcceptRanges(mimeTypesWithQuality)
	if len(r.Produces) == 0 {
		// Preserve the previous behaviour for a route without Produces:
		// only a wildcard range matches.
		for _, each := range ranges {
			if each.mediaRange == "*/*" && each.quality > 0 {
				return true
			}
		}
		return false
	}
	for _, producibleType := range r.Produces {
		producibleType = normalizeMediaType(producibleType)
		if producibleType == "*/*" || strings.HasSuffix(producibleType, "/*") {
			// The route can produce a range of types. It matches when an
			// exact type inside that range is acceptable, or when the
			// most specific range covering the whole producible type is
			// acceptable (so "application/*;q=0" next to "*/*;q=0.5"
			// does not match a route producing only application types).
			for _, each := range ranges {
				if each.specificity == 2 && each.quality > 0 &&
					mediaRangeMatches(producibleType, each.mediaRange) {
					return true
				}
			}
			bestSpecificity := -1
			bestQuality := 0.0
			for _, each := range ranges {
				if each.specificity == 2 || !mediaRangeMatches(each.mediaRange, producibleType) {
					continue
				}
				if each.specificity > bestSpecificity ||
					(each.specificity == bestSpecificity && each.quality > bestQuality) {
					bestSpecificity = each.specificity
					bestQuality = each.quality
				}
			}
			if bestSpecificity >= 0 && bestQuality > 0 {
				return true
			}
			continue
		}
		bestSpecificity := -1
		bestQuality := 0.0
		for _, each := range ranges {
			if !mediaRangeMatches(each.mediaRange, producibleType) {
				continue
			}
			if each.specificity > bestSpecificity ||
				(each.specificity == bestSpecificity && each.quality > bestQuality) {
				bestSpecificity = each.specificity
				bestQuality = each.quality
			}
		}
		if bestSpecificity >= 0 && bestQuality > 0 {
			return true
		}
	}
	return false
}

// Return whether this Route can consume content with a type specified by mimeTypes (can be empty).
// If the route does not specify Consumes then return true (*/*).
// If no content type is set then return true for GET,HEAD,OPTIONS,DELETE and TRACE.
func (r Route) matchesContentType(mimeTypes string) bool {

	if len(r.Consumes) == 0 {
		// did not specify what it can consume ;  any media type (“*/*”) is assumed
		return true
	}

	if len(mimeTypes) == 0 {
		// idempotent methods with (most-likely or guaranteed) empty content match missing Content-Type
		m := r.Method
		// if route specifies less or non-idempotent methods then use that
		if len(r.allowedMethodsWithoutContentType) > 0 {
			for _, each := range r.allowedMethodsWithoutContentType {
				if m == each {
					return true
				}
			}
		} else {
			if m == "GET" || m == "HEAD" || m == "OPTIONS" || m == "DELETE" || m == "TRACE" {
				return true
			}
		}
		// proceed with default
		mimeTypes = MIME_OCTET
	}

	remaining := mimeTypes
	for {
		var mimeType string
		if end := strings.Index(remaining, ","); end == -1 {
			mimeType, remaining = remaining, ""
		} else {
			mimeType, remaining = remaining[:end], remaining[end+1:]
		}
		if quality := strings.Index(mimeType, ";"); quality != -1 {
			mimeType = mimeType[:quality]
		}
		mimeType = normalizeMediaType(mimeType)
		for _, consumeableType := range r.Consumes {
			if mediaRangeMatches(normalizeMediaType(consumeableType), mimeType) {
				return true
			}
		}
		if len(remaining) == 0 {
			return false
		}
	}
}

// Tokenize an URL path using the slash separator ; the result does not have empty tokens
func tokenizePath(path string) []string {
	if "/" == path {
		return nil
	}
	if TrimRightSlashEnabled {
		// 3.9.0
		return strings.Split(strings.Trim(path, "/"), "/")
	} else {
		// 3.10.2
		return strings.Split(strings.TrimLeft(path, "/"), "/")
	}
}

// for debugging
func (r *Route) String() string {
	return r.Method + " " + r.Path
}

// EnableContentEncoding (default=false) allows for GZIP or DEFLATE encoding of responses. Overrides the container.contentEncodingEnabled value.
func (r *Route) EnableContentEncoding(enabled bool) {
	r.contentEncodingEnabled = &enabled
}

// TrimRightSlashEnabled controls whether
// - path on route building is using path.Join
// - the path of the incoming request is trimmed of its slash suffux.
// Value of true matches the behavior of <= 3.9.0
var TrimRightSlashEnabled = true
