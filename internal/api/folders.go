package api

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Folder is a folder node in a Photos space.
type Folder struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Parent int    `json:"parent"`
}

// ListFolders returns the child folders of parentID (use 0 for the space root).
func (c *Client) ListFolders(parentID int) ([]Folder, error) {
	params := url.Values{}
	params.Set("id", strconv.Itoa(parentID))
	params.Set("offset", "0")
	params.Set("limit", "1000")
	var res struct {
		List []Folder `json:"list"`
	}
	if err := c.Request(c.api("Browse.Folder"), "list", params, &res); err != nil {
		return nil, err
	}
	return res.List, nil
}

// GetFolder returns metadata for a single folder id.
func (c *Client) GetFolder(id int) (Folder, error) {
	params := url.Values{}
	params.Set("id", strconv.Itoa(id))
	var res struct {
		Folder Folder `json:"folder"`
	}
	err := c.Request(c.api("Browse.Folder"), "get", params, &res)
	return res.Folder, err
}

// RootFolderID returns the id of the space's root folder. The personal library root
// is not 0 (it varies, e.g. id 2); folder creation requires this real id as target.
func (c *Client) RootFolderID() (int, error) {
	var res struct {
		Folder Folder `json:"folder"`
	}
	if err := c.Request(c.api("Browse.Folder"), "get", url.Values{}, &res); err != nil {
		return 0, err
	}
	return res.Folder.ID, nil
}

// CreateFolder creates a folder named name under targetID and returns it.
func (c *Client) CreateFolder(targetID int, name string) (Folder, error) {
	params := url.Values{}
	params.Set("target_id", strconv.Itoa(targetID))
	params.Set("name", quoteJSON(name))
	var res struct {
		Folder Folder `json:"folder"`
	}
	err := c.Request(c.api("Browse.Folder"), "create", params, &res)
	return res.Folder, err
}

// ResolveFolderPath resolves a "/a/b/c" path within the space without creating any
// segments, and returns the id of the deepest folder. An empty path returns the root.
// It errors if any path segment does not exist.
func (c *Client) ResolveFolderPath(path string) (int, error) {
	segments := splitPath(path)
	current, err := c.RootFolderID()
	if err != nil {
		return 0, err
	}
	traversed := ""
	for _, seg := range segments {
		children, err := c.ListFolders(current)
		if err != nil {
			return 0, err
		}
		found := -1
		for _, f := range children {
			if baseName(f.Name) == seg {
				found = f.ID
				break
			}
		}
		if found < 0 {
			return 0, fmt.Errorf("folder %q not found under %q", seg, traversed)
		}
		current = found
		traversed += "/" + seg
	}
	return current, nil
}

// EnsureFolderPath resolves a "/a/b/c" path within the space, creating any missing
// segments, and returns the id of the deepest folder. An empty path returns the root (0).
func (c *Client) EnsureFolderPath(path string) (int, error) {
	segments := splitPath(path)
	current, err := c.RootFolderID()
	if err != nil {
		return 0, err
	}
	if len(segments) == 0 {
		return current, nil
	}
	for _, seg := range segments {
		children, err := c.ListFolders(current)
		if err != nil {
			return 0, err
		}
		found := -1
		for _, f := range children {
			if baseName(f.Name) == seg {
				found = f.ID
				break
			}
		}
		if found >= 0 {
			current = found
			continue
		}
		created, err := c.CreateFolder(current, seg)
		if err != nil {
			return 0, err
		}
		current = created.ID
	}
	return current, nil
}

// splitPath breaks "/2026/trip" into ["2026","trip"], dropping empty segments.
func splitPath(p string) []string {
	var out []string
	for s := range strings.SplitSeq(p, "/") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// baseName returns the last path segment of a folder's (often absolute) Name.
func baseName(name string) string {
	name = strings.TrimRight(name, "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		return name[i+1:]
	}
	return name
}
