package api

import (
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
)

// Share describes a public share link for an album.
type Share struct {
	Passphrase string `json:"passphrase"`
	Enabled    bool   `json:"enabled"`
	Permission string `json:"permission"`
}

// ShareURL composes the public URL a passphrase resolves to on this server. The
// sharing UI lives alongside the WebAPI root's parent: for a Photos-only host with
// root /webapi/ that is /mo/sharing/, while a NAS at its root (/photo/webapi/) serves
// /photo/mo/sharing/.
func (c *Client) ShareURL(passphrase string) string {
	if passphrase == "" {
		return ""
	}
	root := c.WebAPIRoot
	if root == "" {
		root = DefaultWebAPIRoot
	}
	// Parent of the webapi segment: "/webapi/" -> "", "/photo/webapi/" -> "/photo".
	parent := path.Dir("/" + strings.Trim(root, "/"))
	if parent == "/" || parent == "." {
		parent = ""
	}
	return fmt.Sprintf("%s%s/mo/sharing/%s", c.BaseURL, parent, passphrase)
}

// ShareOptions configures a share link.
type ShareOptions struct {
	Password   string // optional link password
	Expiration string // optional expiry; "0" or "" means no expiry
}

// ShareAlbum enables (or refreshes) a public share link for an album and returns the
// resulting passphrase. It performs set_shared, then update to apply password/expiry.
func (c *Client) ShareAlbum(albumID int, opts ShareOptions) (string, error) {
	setParams := url.Values{}
	setParams.Set("policy", quoteJSON("album"))
	setParams.Set("album_id", strconv.Itoa(albumID))
	setParams.Set("enabled", "true")
	var res struct {
		Passphrase string `json:"passphrase"`
		Sharing    struct {
			Passphrase string `json:"passphrase"`
		} `json:"sharing"`
	}
	if err := c.Request(c.api("Sharing.Passphrase"), "set_shared", setParams, &res); err != nil {
		return "", err
	}
	passphrase := res.Passphrase
	if passphrase == "" {
		passphrase = res.Sharing.Passphrase
	}
	if passphrase != "" && (opts.Password != "" || opts.Expiration != "") {
		if err := c.UpdateShare(passphrase, opts); err != nil {
			return passphrase, err
		}
	}
	return passphrase, nil
}

// UpdateShare applies password/expiration settings to an existing share.
func (c *Client) UpdateShare(passphrase string, opts ShareOptions) error {
	params := url.Values{}
	params.Set("passphrase", quoteJSON(passphrase))
	if opts.Password != "" {
		params.Set("password", quoteJSON(opts.Password))
	}
	if opts.Expiration != "" {
		params.Set("expiration", opts.Expiration)
	}
	return c.Request(c.api("Sharing.Passphrase"), "update", params, nil)
}

// UnshareAlbum disables the public share link for an album.
func (c *Client) UnshareAlbum(albumID int) error {
	params := url.Values{}
	params.Set("policy", quoteJSON("album"))
	params.Set("album_id", strconv.Itoa(albumID))
	params.Set("enabled", "false")
	return c.Request(c.api("Sharing.Passphrase"), "set_shared", params, nil)
}

// GetShare returns the share record for a passphrase.
func (c *Client) GetShare(passphrase string) (Share, error) {
	params := url.Values{}
	params.Set("passphrase", quoteJSON(passphrase))
	var res struct {
		Sharing Share `json:"sharing"`
	}
	err := c.Request(c.api("Sharing.Passphrase"), "get", params, &res)
	return res.Sharing, err
}
