package debugbar

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// HandlerResponse is a response produced by one of the handlers.
type HandlerResponse struct {
	// Status is the HTTP status code.
	Status      int
	ContentType string
	// Headers holds extra headers, besides the content type.
	Headers []Header
	Body    string
}

// WriteTo writes the response to w.
func (r *HandlerResponse) WriteTo(w http.ResponseWriter) {
	header := w.Header()
	header.Set("Content-Type", r.ContentType)
	for _, h := range r.Headers {
		header.Set(h.Name, h.Value)
	}
	w.WriteHeader(r.Status)
	_, _ = w.Write([]byte(r.Body))
}

// errorResponse turns a handler error into a "bad request" response.
func errorResponse(err error) *HandlerResponse {
	return &HandlerResponse{
		Status:      http.StatusBadRequest,
		ContentType: "text/plain; charset=utf-8",
		Body:        err.Error(),
	}
}

func serveHandler(w http.ResponseWriter, r *http.Request, handle func(url.Values) (*HandlerResponse, error)) {
	response, err := handle(r.URL.Query())
	if err != nil {
		response = errorResponse(err)
	}
	response.WriteTo(w)
}

// OpenHandler lists and opens saved datasets.
//
// Anyone who can reach this handler can read everything the debug bar has
// collected, so never expose it in production.
type OpenHandler struct {
	storage Storage
}

// NewOpenHandler creates the handler for the storage of a debug bar. It
// fails when the debug bar has no storage backend.
func NewOpenHandler(bar *DebugBar) (*OpenHandler, error) {
	storage := bar.Storage()
	if storage == nil {
		return nil, errNoStorage
	}
	return NewOpenHandlerWithStorage(storage), nil
}

var errNoStorage = errors.New("DebugBar must have a storage backend to use OpenHandler")

// NewOpenHandlerWithStorage creates the handler for a storage.
func NewOpenHandlerWithStorage(storage Storage) *OpenHandler {
	return &OpenHandler{storage: storage}
}

// Handle handles a request given its (decoded) query parameters and returns
// JSON. The "op" parameter is "find", "get" or "clear".
func (h *OpenHandler) Handle(params url.Values) (*HandlerResponse, error) {
	if !params.Has("op") {
		return nil, errors.New("Missing operation parameter 'op' in request")
	}
	var result any
	switch op := params.Get("op"); op {
	case "find":
		filters := map[string]string{}
		for _, key := range []string{"utime", "ip", "uri", "method", "rid"} {
			if params.Has(key) {
				filters[key] = params.Get(key)
			}
		}
		found, err := h.storage.Find(filters, intParam(params, "max", 20), intParam(params, "offset", 0))
		if err != nil {
			return nil, err
		}
		result = found
	case "get":
		if !params.Has("id") {
			return nil, errors.New("Missing 'id' parameter in 'get' operation")
		}
		data, err := h.storage.Get(params.Get("id"))
		if err != nil {
			return nil, err
		}
		result = data
	case "clear":
		if err := h.storage.Clear(); err != nil {
			return nil, err
		}
		result = Object{{Key: "success", Value: true}}
	default:
		return nil, fmt.Errorf("Invalid operation '%s'", op)
	}
	return &HandlerResponse{
		Status:      http.StatusOK,
		ContentType: "application/json",
		Body:        encodeString(result),
	}, nil
}

func intParam(params url.Values, name string, fallback int) int {
	if n, err := strconv.Atoi(params.Get(name)); err == nil && n >= 0 {
		return n
	}
	return fallback
}

// ServeHTTP implements [http.Handler]; errors are answered with status 400.
func (h *OpenHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	serveHandler(w, r, h.Handle)
}

// AssetHandler serves the CSS and JavaScript of the debug bar.
type AssetHandler struct {
	renderer *JavascriptRenderer
	bar      *DebugBar
}

// NewAssetHandler creates the handler. The debug bar is only used for the
// assets of its collectors, so any debug bar with the same collectors as
// the ones being rendered will do.
func NewAssetHandler(renderer *JavascriptRenderer, bar *DebugBar) *AssetHandler {
	return &AssetHandler{renderer: renderer, bar: bar}
}

// Handle handles a request given its (decoded) query parameters; "type" is
// "css" or "js".
func (h *AssetHandler) Handle(params url.Values) (*HandlerResponse, error) {
	if !params.Has("type") {
		return nil, errors.New("Missing type parameter in request")
	}
	assets := h.renderer.Assets(h.bar, RelativeToPath)
	var files []string
	var contentType string
	switch assetType := params.Get("type"); assetType {
	case "css":
		files, contentType = assets.CSS, "text/css"
	case "js":
		files, contentType = assets.JS, "text/javascript"
	default:
		return nil, fmt.Errorf("Invalid type '%s'", assetType)
	}
	body, err := h.renderer.DumpAssets(files, nil)
	if err != nil {
		return nil, err
	}
	return &HandlerResponse{
		Status:      http.StatusOK,
		ContentType: contentType,
		Headers: []Header{
			{Name: "Cache-Control", Value: "public,max-age=86400"},
			{Name: "ETag", Value: `"` + hashHex([]byte(body)) + `"`},
		},
		Body: body,
	}, nil
}

// ServeHTTP implements [http.Handler]; errors are answered with status 400.
func (h *AssetHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	serveHandler(w, r, h.Handle)
}
