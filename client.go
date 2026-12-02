package trivec

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
	"text/template"
	"unicode"
	"unicode/utf8"

	"github.com/omniboost/go-httperr"
	"gitlab.com/tozd/go/errors"
)

const (
	libraryVersion     = "0.0.1"
	userAgent          = "go-trivec/" + libraryVersion
	mediaType          = "application/json"
	charset            = "utf-8"
	defaultEnvironment = "staging"
)

var (
	BaseURL = url.URL{
		Scheme: "https",
		Host:   "{{.service_id}}.trivecgateway.com",
		Path:   "",
	}
)

// NewClient returns a new Exact Globe Client client
func NewClient(httpClient *http.Client, subscriptionKey, serviceKey, serviceID, appID string) *Client {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	client := &Client{}

	client.SetHTTPClient(httpClient)
	client.SetSubscriptionKey(subscriptionKey)
	client.SetServiceKey(serviceKey)
	client.SetServiceID(serviceID)
	client.SetAppID(appID)
	client.SetBaseURLExportService(BaseURL)
	client.SetBaseURLLiteAPI(BaseURL)
	client.SetDebug(false)
	client.SetUserAgent(userAgent)
	client.SetMediaType(mediaType)
	client.SetCharset(charset)
	client.SetEnvironment(defaultEnvironment)

	return client
}

// Client manages communication with Exact Globe Client
type Client struct {
	// HTTP client used to communicate with the Client.
	http *http.Client

	debug                bool
	baseURLExportService url.URL
	baseURLLiteAPI       url.URL

	// credentials
	subscriptionKey string
	serviceKey      string
	serviceID       string
	appID           string
	secret          string
	environment     string

	// User agent for client
	userAgent string

	mediaType             string
	charset               string
	disallowUnknownFields bool

	// Optional function called after every successful request made to the DO Clients
	beforeRequestDo    BeforeRequestDoCallback
	onRequestCompleted RequestCompletionCallback
}

type BeforeRequestDoCallback func(*http.Client, *http.Request, interface{})

// RequestCompletionCallback defines the type of the request callback function
type RequestCompletionCallback func(*http.Request, *http.Response)

func (c *Client) SetHTTPClient(client *http.Client) {
	c.http = client
}

func (c Client) Debug() bool {
	return c.debug
}

func (c *Client) SetDebug(debug bool) {
	c.debug = debug
}

func (c Client) SubscriptionKey() string {
	return c.subscriptionKey
}

func (c *Client) SetSubscriptionKey(subscriptionKey string) {
	c.subscriptionKey = subscriptionKey
}

func (c Client) ServiceKey() string {
	return c.serviceKey
}

func (c *Client) SetServiceKey(serviceKey string) {
	c.serviceKey = serviceKey
}

func (c Client) ServiceID() string {
	return c.serviceID
}

func (c *Client) SetServiceID(serviceID string) {
	c.serviceID = serviceID
}

func (c Client) AppID() string {
	return c.appID
}

func (c *Client) SetAppID(appID string) {
	c.appID = appID
}

func (c Client) Secret() string {
	return c.secret
}

func (c *Client) SetSecret(secret string) {
	c.secret = secret
}

func (c Client) Environment() string {
	return c.environment
}

func (c *Client) SetEnvironment(environment string) {
	c.environment = environment
}

func (c Client) BaseURLExportService() url.URL {
	return c.baseURLExportService
}

func (c *Client) SetBaseURLExportService(baseURL url.URL) {
	c.baseURLExportService = baseURL
}

func (c Client) BaseURLLiteAPI() url.URL {
	return c.baseURLLiteAPI
}

func (c *Client) SetBaseURLLiteAPI(baseURL url.URL) {
	c.baseURLLiteAPI = baseURL
}

func (c *Client) SetMediaType(mediaType string) {
	c.mediaType = mediaType
}

func (c Client) MediaType() string {
	return mediaType
}

func (c *Client) SetCharset(charset string) {
	c.charset = charset
}

func (c Client) Charset() string {
	return charset
}

func (c *Client) SetUserAgent(userAgent string) {
	c.userAgent = userAgent
}

func (c Client) UserAgent() string {
	return userAgent
}

func (c *Client) SetDisallowUnknownFields(disallowUnknownFields bool) {
	c.disallowUnknownFields = disallowUnknownFields
}

func (c *Client) SetBeforeRequestDo(fun BeforeRequestDoCallback) {
	c.beforeRequestDo = fun
}

func (c *Client) GetEndpointURLExportService(p string, pathParams PathParams) url.URL {
	return c.GetEndpointURL(c.BaseURLExportService(), p, pathParams)
}

func (c *Client) GetEndpointURLLiteAPI(p string, pathParams PathParams) url.URL {
	return c.GetEndpointURL(c.BaseURLLiteAPI(), p, pathParams)
}

func (c *Client) GetEndpointURL(baseURL url.URL, p string, pathParams PathParams) url.URL {
	baseURL.Host = strings.Replace(baseURL.Host, "{{.service_id}}", c.ServiceID(), -1)

	parsed, err := url.Parse(p)
	if err != nil {
		log.Fatal(err)
	}
	q := baseURL.Query()
	q.Add("appid", c.AppID())
	for k, vv := range parsed.Query() {
		for _, v := range vv {
			q.Add(k, v)
		}
	}
	baseURL.RawQuery = q.Encode()

	baseURL.Path = path.Join(baseURL.Path, parsed.Path)

	tmpl, err := template.New("path").Parse(baseURL.Path)
	if err != nil {
		log.Fatal(err)
	}

	buf := new(bytes.Buffer)
	params := pathParams.Params()
	// params["app_id"] = c.AppID()
	err = tmpl.Execute(buf, params)
	if err != nil {
		log.Fatal(err)
	}

	baseURL.Path = buf.String()
	return baseURL
}

func (c *Client) NewRequest(ctx context.Context, req Request) (*http.Request, error) {
	// convert body struct to json
	buf := new(bytes.Buffer)
	if req.RequestBodyInterface() != nil {
		err := json.NewEncoder(buf).Encode(req.RequestBodyInterface())
		if err != nil {
			return nil, err
		}
	}

	// create new http request
	r, err := http.NewRequest(req.Method(), req.URL().String(), buf)
	if err != nil {
		return nil, err
	}

	// values := url.Values{}
	// err = utils.AddURLValuesToRequest(values, req, true)
	// if err != nil {
	// 	return nil, err
	// }

	// optionally pass along context
	if ctx != nil {
		r = r.WithContext(ctx)
	}

	// set other headers
	r.Header.Add("Content-Type", fmt.Sprintf("%s; charset=%s", c.MediaType(), c.Charset()))
	r.Header.Add("Accept", c.MediaType())
	r.Header.Add("User-Agent", c.UserAgent())
	r.Header.Add("Subscription-Key", c.SubscriptionKey())
	r.Header.Add("Appid", c.AppID())
	r.Header.Add("ServiceKey", c.ServiceKey())
	r.Header.Add("Secret", c.Secret())
	if c.Environment() != "" {
		r.Header.Add("Environment", c.Environment())
	}

	return r, nil
}

// Do sends an Client request and returns the Client response. The Client response is json decoded and stored in the value
// pointed to by v, or returned as an error if an Client error has occurred. If v implements the io.Writer interface,
// the raw response will be written to v, without attempting to decode it.
func (c *Client) Do(req *http.Request, body interface{}) (*http.Response, error) {
	if c.beforeRequestDo != nil {
		c.beforeRequestDo(c.http, req, body)
	}

	if c.debug {
		dump, _ := httputil.DumpRequestOut(req, true)
		log.Println(string(dump))
	}

	httpResp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}

	if c.onRequestCompleted != nil {
		c.onRequestCompleted(req, httpResp)
	}

	// close body io.Reader
	defer func() {
		if rerr := httpResp.Body.Close(); err == nil {
			err = rerr
		}
	}()

	if c.debug {
		dump, _ := httputil.DumpResponse(httpResp, true)
		log.Println(string(dump))
	}

	// check if the response isn't an error
	err = CheckResponse(httpResp)
	if err != nil {
		return httpResp, err
	}

	// check the provided interface parameter
	if httpResp == nil {
		return httpResp, nil
	}

	if body == nil {
		return httpResp, err
	}

	if httpResp.ContentLength == 0 {
		return httpResp, nil
	}

	errResp := &ErrorResponse{Response: httpResp}
	httpErr := &HTTPError{Response: httpResp}
	err = c.Unmarshal(httpResp.Body, []any{body}, []any{errResp, httpErr})

	// if we get back an error response, return it
	for _, v := range []error{errResp, httpErr} {
		if v.Error() != "" {
			return httpResp, v
		}
	}

	// the unmarshal failed, return the error
	if err != nil {
		return httpResp, err
	}

	return httpResp, nil
}

func (c *Client) Unmarshal(r io.Reader, vv []interface{}, optionalVv []interface{}) error {
	if len(vv) == 0 && len(optionalVv) == 0 {
		return nil
	}

	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}

	for _, v := range vv {
		r := bytes.NewReader(b)
		dec := json.NewDecoder(r)
		if c.disallowUnknownFields {
			dec.DisallowUnknownFields()
		}

		err := dec.Decode(v)
		if err != nil && err != io.EOF {
			return errors.WithStack((err))
		}
	}

	for _, v := range optionalVv {
		r := bytes.NewReader(b)
		dec := json.NewDecoder(r)

		_ = dec.Decode(v)
	}

	return nil
}

// CheckResponse checks the Client response for errors, and returns them if
// present. A response is considered an error if it has a status code outside
// the 200 range. Every error carries the HTTP status code (*httperr.Error).
// A json body that maps to ErrorResponse or HTTPError is returned as is; a plain
// text body (e.g. from a proxy like ngrok or http.sys) is added to the message;
// any other body is reduced to the HTTP status.
func CheckResponse(r *http.Response) error {
	if c := r.StatusCode; c >= 200 && c <= 299 {
		return nil
	}

	// read data and copy it back
	data, err := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(data))
	if err != nil {
		return &httperr.Error{StatusCode: r.StatusCode, Err: errors.Errorf("%s: reading response body: %w", r.Status, err)}
	}

	if len(bytes.TrimSpace(data)) == 0 {
		return &httperr.Error{StatusCode: r.StatusCode, Err: errors.Errorf("%s: response body is empty", r.Status)}
	}

	// a non-json error (e.g. a text/plain or html page from a proxy) can't be
	// parsed: return the body if it's plain text, otherwise the HTTP status
	if checkContentType(r) != nil {
		if isPlainText(data) {
			return &httperr.Error{StatusCode: r.StatusCode, Err: errors.Errorf("%s: %s", r.Status, truncate(bytes.TrimSpace(data), 512))}
		}
		return &httperr.Error{StatusCode: r.StatusCode, Err: errors.Errorf("%s (Content-Type %q)", r.Status, r.Header.Get("Content-Type"))}
	}

	errorResponse := &ErrorResponse{Response: r}
	httpErr := &HTTPError{Response: r}
	_ = json.Unmarshal(data, errorResponse)
	_ = json.Unmarshal(data, httpErr)
	for _, e := range []error{errorResponse, httpErr} {
		if msg := e.Error(); msg != "" {
			return &httperr.Error{StatusCode: r.StatusCode, Err: errors.Errorf("%s: %w", r.Status, e)}
		}
	}

	if errorResponse.Title != "" {
		return &httperr.Error{StatusCode: r.StatusCode, Err: errors.Errorf("%s: %s", r.Status, errorResponse.Title)}
	}

	return &httperr.Error{StatusCode: r.StatusCode, Err: errors.Errorf("%s: %s", r.Status, truncate(bytes.TrimSpace(data), 512))}
}

// isPlainText reports whether b looks like a human readable message (letters,
// digits, whitespace and common punctuation only), so not html or binary.
func isPlainText(b []byte) bool {
	s := bytes.TrimSpace(b)
	return len(s) > 0 && utf8.Valid(s) && bytes.IndexFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) &&
			!unicode.IsDigit(r) &&
			!unicode.IsSpace(r) &&
			!strings.ContainsRune(`.,!?;:'"()-_/\@#%&*+=[]{}|~$`, r)
	}) == -1
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "..."
}

type ErrorResponse struct {
	// HTTP response that caused this error
	Response *http.Response

	Errors struct {
		Date []string `json:"date"`
	} `json:"errors"`
	Type    string `json:"type"`
	Title   string `json:"title"`
	Status  int    `json:"status"`
	TraceID string `json:"traceId"`
}

func (r *ErrorResponse) Error() string {
	var err error
	for _, m := range r.Errors.Date {
		err = errors.Join(err, errors.New(m))
	}

	if err != nil {
		return err.Error()
	}
	return ""
}

// {
//   "$type": "System.Web.Http.HttpError, System.Web.Http",
//   "Message": "No HTTP resource was found that matches the request URI 'http://6676-92-70-210-65.ngrok-free.app/Catalog/PaymodeList.json?appid=d8f44c37d2d4465cbc03c55b45d6ab43'.",
//   "MessageDetail": "No action was found on the controller 'Catalog' that matches the name 'PaymodeList.json'."
// }

type HTTPError struct {
	// HTTP response that caused this error
	Response *http.Response

	Type          string `json:"$type"`
	Message       string `json:"Message"`
	MessageDetail string `json:"MessageDetail"`
}

func (e HTTPError) Error() string {
	if e.Type != "" || e.Message != "" || e.MessageDetail != "" {
		return fmt.Sprintf("%s: %s: %s", e.Type, e.Message, e.MessageDetail)
	}
	return ""
}

func checkContentType(response *http.Response) error {
	header := response.Header.Get("Content-Type")
	contentType := strings.Split(header, ";")[0]
	if contentType != mediaType {
		return fmt.Errorf("Expected Content-Type \"%s\", got \"%s\"", mediaType, contentType)
	}

	return nil
}
