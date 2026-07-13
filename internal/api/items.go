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

// uploadResult is returned by SYNO.Foto.Upload.Item.upload.
type uploadResult struct {
	Action string `json:"action"`
	ID     int    `json:"id"`
	UnitID int    `json:"unit_id"`
}

// UploadFile uploads a local file into folderPath (creating folders as needed) and
// returns the resulting item id. duplicate is one of ignore|rename|overwrite.
func (c *Client) UploadFile(localPath, folderPath, duplicate string) (int, error) {
	f, err := os.Open(localPath)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	// Ensure the destination folder exists so the item lands where expected.
	if _, err := c.EnsureFolderPath(folderPath); err != nil {
		return 0, err
	}

	data, err := c.Upload(filepath.Base(localPath), f, splitPath(folderPath), duplicate)
	if err != nil {
		return 0, err
	}
	var res uploadResult
	if len(data) > 0 {
		_ = json.Unmarshal(data, &res)
	}
	return res.ID, nil
}
