package api

import (
	"fmt"
	"maps"
	"net/url"
	"strconv"
)

// apiInfo is the path/version metadata returned by SYNO.API.Info for one API name.
type apiInfo struct {
	Path       string `json:"path"`
	MinVersion int    `json:"minVersion"`
	MaxVersion int    `json:"maxVersion"`
}

// version picks the version for a call: an explicit "_version" override in params
// (used for the rare method that needs a non-max version), else MaxVersion.
func (i apiInfo) version(params url.Values) int {
	if v := params.Get("_version"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return i.MaxVersion
}

// resolve returns cached path/version metadata for apiName, querying SYNO.API.Info
// (a public, no-auth endpoint) on first use so we adapt to the DSM build in front of us.
func (c *Client) resolve(apiName string) (apiInfo, error) {
	if info, ok := c.info[apiName]; ok {
		return info, nil
	}
	if err := c.loadInfo(apiName); err != nil {
		return apiInfo{}, err
	}
	info, ok := c.info[apiName]
	if !ok {
		return apiInfo{}, fmt.Errorf("API %q not available on this server", apiName)
	}
	return info, nil
}

// loadInfo queries SYNO.API.Info for the given api name (plus SYNO.API.Auth so login
// works) and caches the result. entry.cgi resolves to itself and is always present.
func (c *Client) loadInfo(apiName string) error {
	if c.info == nil {
		c.info = map[string]apiInfo{}
	}
	form := url.Values{}
	form.Set("api", "SYNO.API.Info")
	form.Set("version", "1")
	form.Set("method", "query")
	form.Set("query", apiName+",SYNO.API.Auth,SYNO.API.Info")

	var result map[string]apiInfo
	if _, err := c.postForm(c.endpoint("query.cgi"), "SYNO.API.Info", "query", form, &result); err != nil {
		return err
	}
	maps.Copy(c.info, result)
	return nil
}
