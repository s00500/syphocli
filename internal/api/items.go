package api

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
)

// Item is a photo/video item.
type Item struct {
	ID       int    `json:"id"`
	Filename string `json:"filename"`
	FolderID int    `json:"folder_id"`
	Filesize int64  `json:"filesize"`
	Time     int64  `json:"time"`
}

// ListItems returns items within a folder (use 0 for the space root folder).
func (c *Client) ListItems(folderID, offset, limit int) ([]Item, error) {
	params := url.Values{}
	params.Set("folder_id", strconv.Itoa(folderID))
	params.Set("offset", strconv.Itoa(offset))
	params.Set("limit", strconv.Itoa(limit))
	params.Set("additional", `["thumbnail"]`)
	var res struct {
		List []Item `json:"list"`
	}
	if err := c.Request(c.api("Browse.Item"), "list", params, &res); err != nil {
		return nil, err
	}
	return res.List, nil
}

// DeleteItems deletes photo/video items by id.
func (c *Client) DeleteItems(ids []int) error {
	params := url.Values{}
	params.Set("id", jsonIntArray(ids))
	return c.Request(c.api("Browse.Item"), "delete", params, nil)
}

// ListItemsRecursive returns all items in folderID and, since the upload API date-buckets
// into subfolders, all items in its descendant folders too.
func (c *Client) ListItemsRecursive(folderID int) ([]Item, error) {
	var all []Item
	// Items directly in this folder (paged).
	offset := 0
	for {
		items, err := c.ListItems(folderID, offset, 500)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if len(items) < 500 {
			break
		}
		offset += 500
	}
	// Recurse into child folders.
	children, err := c.ListFolders(folderID)
	if err != nil {
		return nil, err
	}
	for _, ch := range children {
		sub, err := c.ListItemsRecursive(ch.ID)
		if err != nil {
			return nil, err
		}
		all = append(all, sub...)
	}
	return all, nil
}

// uploadResult is returned by SYNO.Foto.Upload.Item.upload.
type uploadResult struct {
	Action string `json:"action"`
	ID     int    `json:"id"`
	UnitID int    `json:"unit_id"`
}

// UploadFile uploads a local file into folderPath (creating folders as needed) and
// returns the resulting item id. duplicate is one of ignore|rename|overwrite. On an
// auth error it re-logs-in once (reopening the file) and retries, mirroring the retry
// that Request performs for non-multipart calls.
func (c *Client) UploadFile(localPath, folderPath, duplicate string) (int, error) {
	segments := splitPath(folderPath)

	data, err := c.uploadOnce(localPath, segments, duplicate)
	if err != nil && IsAuthError(err) && c.ReLogin != nil {
		if rlErr := c.ReLogin(); rlErr == nil {
			data, err = c.uploadOnce(localPath, segments, duplicate)
		}
	}
	if err != nil {
		return 0, err
	}
	var res uploadResult
	if len(data) > 0 {
		_ = json.Unmarshal(data, &res)
	}
	return res.ID, nil
}

// uploadOnce opens the file and performs a single upload attempt.
func (c *Client) uploadOnce(localPath string, folderSegments []string, duplicate string) (json.RawMessage, error) {
	f, err := os.Open(localPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return c.Upload(filepath.Base(localPath), f, folderSegments, duplicate)
}
