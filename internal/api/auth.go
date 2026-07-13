package api

import (
	"fmt"
	"net/url"
)

// loginResult is the subset of SYNO.API.Auth login data we need.
type loginResult struct {
	SID       string `json:"sid"`
	SynoToken string `json:"synotoken"`
}

// Credentials for a password (optionally 2FA) login.
type Credentials struct {
	Account string
	Passwd  string
	OTPCode string // optional; empty when 2FA is not in use
}

// SetSession restores a client's session from a previously cached SID/token without a
// fresh password login. The session is validated lazily on the next authed call.
func (c *Client) SetSession(sid, synoToken string) {
	c.sid = sid
	c.synoToken = synoToken
}

// Session returns the current SID and X-SYNO-TOKEN for caching.
func (c *Client) Session() (sid, synoToken string) {
	return c.sid, c.synoToken
}

// Login authenticates against SYNO.API.Auth (auth.cgi) and stores the resulting SID
// and X-SYNO-TOKEN on the client.
func (c *Client) Login(creds Credentials) error {
	if err := c.loadInfo("SYNO.API.Auth"); err != nil {
		return err
	}
	info, ok := c.info["SYNO.API.Auth"]
	if !ok {
		return fmt.Errorf("server does not expose SYNO.API.Auth")
	}

	form := url.Values{}
	form.Set("api", "SYNO.API.Auth")
	form.Set("version", fmt.Sprintf("%d", minVer(info.MaxVersion, 6)))
	form.Set("method", "login")
	form.Set("account", creds.Account)
	form.Set("passwd", creds.Passwd)
	form.Set("enable_syno_token", "yes")
	form.Set("format", "sid")
	if creds.OTPCode != "" {
		form.Set("otp_code", creds.OTPCode)
	}

	var res loginResult
	if _, err := c.postForm(c.endpoint(info.Path), "SYNO.API.Auth", "login", form, &res); err != nil {
		return err
	}
	c.sid = res.SID
	c.synoToken = res.SynoToken
	return nil
}

// Logout invalidates the current session on the server.
func (c *Client) Logout() error {
	form := url.Values{}
	form.Set("api", "SYNO.API.Auth")
	form.Set("version", "6")
	form.Set("method", "logout")
	form.Set("session", "photo")
	if c.sid != "" {
		form.Set("_sid", c.sid)
	}
	path := "entry.cgi"
	if info, err := c.resolve("SYNO.API.Auth"); err == nil {
		path = info.Path
	}
	_, err := c.postForm(c.endpoint(path), "SYNO.API.Auth", "logout", form, nil)
	c.sid = ""
	c.synoToken = ""
	return err
}

// Whoami validates the session by making a lightweight authed request. It returns an
// error if the session is missing or expired.
func (c *Client) Whoami() (string, error) {
	var res struct {
		Username string `json:"username"`
	}
	// SYNO.Foto.UserInfo.me returns the logged-in user; if unavailable we fall back to
	// a trivial album list which also proves the session is valid.
	err := c.Request("SYNO.Foto.UserInfo", "me", url.Values{}, &res)
	if err == nil && res.Username != "" {
		return res.Username, nil
	}
	albums := url.Values{}
	albums.Set("offset", "0")
	albums.Set("limit", "1")
	if err2 := c.Request(c.api("Browse.Album"), "list", albums, nil); err2 != nil {
		if err != nil {
			return "", err
		}
		return "", err2
	}
	return "", nil
}

func minVer(a, b int) int {
	if a < b {
		return a
	}
	return b
}
