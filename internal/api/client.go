// Package api implements a thin typed client over the (undocumented) Synology
// Photos WebAPI. It handles session cookies, the X-SYNO-TOKEN header, API version
// resolution via SYNO.API.Info, and the {success,data,error} response envelope.
package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

// Space selects which Photos namespace API calls target.
type Space string

const (
	Personal Space = "personal"
	Shared   Space = "shared"
)

// DefaultWebAPIRoot is the DSM WebAPI base path. On a reverse-proxied, Photos-only
// hostname (e.g. photos.example.com) the APIs live under /webapi/ and each resolves to
// entry.cgi; a NAS accessed at its root may instead serve them under /photo/webapi/.
const DefaultWebAPIRoot = "/webapi/"

// Client talks to a single Synology Photos instance.
type Client struct {
	BaseURL    string // e.g. https://photos.example.com
	WebAPIRoot string // WebAPI base path, default /webapi/
	Space      Space
	http       *http.Client
	sid        string             // session id, sent as _sid (proxy-safe) alongside the cookie
	synoToken  string             // X-SYNO-TOKEN, set on login
	info       map[string]apiInfo // resolved api name -> {path, maxVersion}

	// ReLogin, if set, is invoked once when a request fails with an auth error so
	// the client can transparently re-establish the session and retry.
	ReLogin func() error
}

// NewClient builds a client with a cookie jar for the session SID.
func NewClient(baseURL string, space Space) (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	if space == "" {
		space = Personal
	}
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		WebAPIRoot: DefaultWebAPIRoot,
		Space:      space,
		http: &http.Client{
			Jar:     jar,
			Timeout: 120 * time.Second,
		},
	}, nil
}

// endpoint builds a full WebAPI URL for a resolved cgi path (e.g. "entry.cgi").
func (c *Client) endpoint(cgiPath string) string {
	root := c.WebAPIRoot
	if root == "" {
		root = DefaultWebAPIRoot
	}
	return c.BaseURL + "/" + strings.Trim(root, "/") + "/" + strings.TrimLeft(cgiPath, "/")
}

// api returns the fully-qualified API name for the given base ("Browse.Album" ->
// "SYNO.Foto.Browse.Album" or "SYNO.FotoTeam.Browse.Album") honoring the client space.
func (c *Client) api(base string) string {
	prefix := "SYNO.Foto."
	if c.Space == Shared {
		prefix = "SYNO.FotoTeam."
	}
	return prefix + base
}

// envelope is the standard Synology WebAPI response wrapper.
type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code int `json:"code"`
	} `json:"error"`
}

// Request performs a form-encoded call to entry.cgi for the given fully-qualified
// api name and method, decoding data into out (which may be nil). It resolves the
// endpoint path and version via SYNO.API.Info and retries once after a silent
// re-login on auth errors.
func (c *Client) Request(apiName, method string, params url.Values, out any) error {
	return c.request(apiName, method, params, out, true)
}

func (c *Client) request(apiName, method string, params url.Values, out any, allowRelogin bool) error {
	info, err := c.resolve(apiName)
	if err != nil {
		return err
	}
	form := url.Values{}
	maps.Copy(form, params)
	form.Del("_version")
	form.Set("api", apiName)
	form.Set("method", method)
	form.Set("version", fmt.Sprintf("%d", info.version(params)))
	if c.sid != "" {
		form.Set("_sid", c.sid)
	}

	data, err := c.postForm(c.endpoint(info.Path), apiName, method, form, out)
	if err != nil {
		if allowRelogin && IsAuthError(err) && c.ReLogin != nil {
			if rlErr := c.ReLogin(); rlErr == nil {
				return c.request(apiName, method, params, out, false)
			}
		}
		return err
	}
	_ = data
	return nil
}

func (c *Client) postForm(endpoint, apiName, method string, form url.Values, out any) (json.RawMessage, error) {
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.do(req, apiName, method, out)
}

// do sends req, applies the X-SYNO-TOKEN header, decodes the envelope, and unmarshals
// the data payload into out.
func (c *Client) do(req *http.Request, apiName, method string, out any) (json.RawMessage, error) {
	if c.synoToken != "" {
		req.Header.Set("X-SYNO-TOKEN", c.synoToken)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s.%s: HTTP %d: %s", apiName, method, resp.StatusCode, snippet(body))
	}
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("%s.%s: decoding response: %w (body: %s)", apiName, method, err, snippet(body))
	}
	if !env.Success {
		code := 0
		if env.Error != nil {
			code = env.Error.Code
		}
		return nil, &APIError{API: apiName, Method: method, Code: code}
	}
	if out != nil && len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return nil, fmt.Errorf("%s.%s: decoding data: %w", apiName, method, err)
		}
	}
	return env.Data, nil
}

// Upload streams a multipart upload to the Upload.Item endpoint. folderPath is the
// destination folder path split into segments (e.g. ["2026","trip"]); an empty slice
// uploads to the library's default location. Note the server organizes items by date
// under the named folder (<path>/YYYY/MM) — this is the only placement mechanism the
// upload API honors (target_folder_id is ignored on this DSM).
func (c *Client) Upload(filename string, r io.Reader, folderPath []string, duplicate string) (json.RawMessage, error) {
	apiName := c.api("Upload.Item")
	info, err := c.resolve(apiName)
	if err != nil {
		return nil, err
	}

	folderJSON, _ := json.Marshal(folderPath)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	writeField := func(k, v string) error { return mw.WriteField(k, v) }
	_ = writeField("api", apiName)
	_ = writeField("method", "upload")
	_ = writeField("version", fmt.Sprintf("%d", info.MaxVersion))
	_ = writeField("name", quoteJSON(filename))
	_ = writeField("duplicate", quoteJSON(duplicate))
	if len(folderPath) > 0 {
		_ = writeField("folder", string(folderJSON))
	}
	if c.sid != "" {
		_ = writeField("_sid", c.sid)
	}

	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(fw, r); err != nil {
		return nil, err
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, c.endpoint(info.Path), &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return c.do(req, apiName, "upload", nil)
}

func quoteJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}
