package api

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Album is a Photos album.
type Album struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	ItemCount  int    `json:"item_count"`
	OwnerID    int    `json:"owner_user_id"`
	Shared     bool   `json:"shared"`
	Passphrase string `json:"passphrase"` // non-empty when a share link exists
	Type       string `json:"type"`
}

// ListAlbums returns all albums in the current space, paging through results.
func (c *Client) ListAlbums() ([]Album, error) {
	var all []Album
	offset := 0
	const page = 100
	for {
		params := url.Values{}
		params.Set("offset", strconv.Itoa(offset))
		params.Set("limit", strconv.Itoa(page))
		params.Set("additional", `["sharing_info","thumbnail"]`)
		var res struct {
			List []Album `json:"list"`
		}
		if err := c.Request(c.api("Browse.Album"), "list", params, &res); err != nil {
			return nil, err
		}
		all = append(all, res.List...)
		if len(res.List) < page {
			break
		}
		offset += page
	}
	return all, nil
}

// FindAlbum resolves an album by exact (case-insensitive) name. It errors on no match
// or on ambiguity so the caller can ask the user to disambiguate with --id.
func (c *Client) FindAlbum(name string) (Album, error) {
	albums, err := c.ListAlbums()
	if err != nil {
		return Album{}, err
	}
	var matches []Album
	for _, a := range albums {
		if strings.EqualFold(a.Name, name) {
			matches = append(matches, a)
		}
	}
	switch len(matches) {
	case 0:
		return Album{}, fmt.Errorf("no album named %q", name)
	case 1:
		return matches[0], nil
	default:
		return Album{}, fmt.Errorf("%d albums named %q; use --id to disambiguate", len(matches), name)
	}
}

// GetAlbum returns a single album by id.
func (c *Client) GetAlbum(id int) (Album, error) {
	params := url.Values{}
	params.Set("id", jsonIntArray([]int{id}))
	params.Set("additional", `["sharing_info","thumbnail"]`)
	var res struct {
		List []Album `json:"list"`
	}
	if err := c.Request(c.api("Browse.Album"), "get", params, &res); err != nil {
		return Album{}, err
	}
	if len(res.List) == 0 {
		return Album{}, fmt.Errorf("album %d not found", id)
	}
	return res.List[0], nil
}

// CreateAlbum creates a normal (manual) album containing the given item ids.
func (c *Client) CreateAlbum(name string, itemIDs []int) (Album, error) {
	params := url.Values{}
	params.Set("name", quoteJSON(name))
	params.Set("item", jsonIntArray(itemIDs))
	var res struct {
		Album Album `json:"album"`
	}
	if err := c.Request(c.api("Browse.NormalAlbum"), "create", params, &res); err != nil {
		return Album{}, err
	}
	return res.Album, nil
}

// RenameAlbum renames an album by id. Rename lives on Browse.Album (set_name), not on
// NormalAlbum which only handles create/delete/membership.
func (c *Client) RenameAlbum(id int, newName string) error {
	params := url.Values{}
	params.Set("id", strconv.Itoa(id))
	params.Set("name", quoteJSON(newName))
	return c.Request(c.api("Browse.Album"), "set_name", params, nil)
}

// DeleteAlbum deletes an album by id. Like rename, delete lives on Browse.Album.
func (c *Client) DeleteAlbum(id int) error {
	params := url.Values{}
	params.Set("id", jsonIntArray([]int{id}))
	return c.Request(c.api("Browse.Album"), "delete", params, nil)
}

// AddItemsToAlbum adds item ids to an existing normal album.
func (c *Client) AddItemsToAlbum(albumID int, itemIDs []int) error {
	params := url.Values{}
	params.Set("id", strconv.Itoa(albumID))
	params.Set("item", jsonIntArray(itemIDs))
	return c.Request(c.api("Browse.NormalAlbum"), "add_item", params, nil)
}

// jsonIntArray renders [1,2,3] as Synology expects for id/item params.
func jsonIntArray(ids []int) string {
	b, _ := json.Marshal(ids)
	return string(b)
}
