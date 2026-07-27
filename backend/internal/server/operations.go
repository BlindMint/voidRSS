package server

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"voidrss/internal/store"
)

func (s *Server) getBackground(response http.ResponseWriter, request *http.Request) {
	imagePath, typePath := s.backgroundPaths()
	contentType := readContentType(typePath)
	if contentType == "" {
		http.NotFound(response, request)
		return
	}
	response.Header().Set("Content-Type", contentType)
	response.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeFile(response, request, imagePath)
}

func (s *Server) putBackground(response http.ResponseWriter, request *http.Request) {
	if err := s.requireSameOrigin(request); err != nil {
		writeError(response, http.StatusForbidden, err.Error())
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, 8<<20)
	file, _, err := request.FormFile("background")
	if err != nil {
		writeError(response, http.StatusBadRequest, "a background image is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		writeError(response, http.StatusBadRequest, "could not read background")
		return
	}
	contentType := http.DetectContentType(data)
	switch contentType {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
	default:
		writeError(response, http.StatusBadRequest, "background must be JPEG, PNG, GIF, or WebP")
		return
	}
	imagePath, typePath := s.backgroundPaths()
	if err := os.MkdirAll(filepath.Dir(imagePath), 0o750); err != nil {
		handleStoreError(response, err)
		return
	}
	temp, err := os.CreateTemp(filepath.Dir(imagePath), "background-*")
	if err != nil {
		handleStoreError(response, err)
		return
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		handleStoreError(response, err)
		return
	}
	if err := temp.Chmod(0o640); err != nil {
		temp.Close()
		handleStoreError(response, err)
		return
	}
	if err := temp.Close(); err != nil {
		handleStoreError(response, err)
		return
	}
	if err := os.Rename(tempName, imagePath); err != nil {
		handleStoreError(response, err)
		return
	}
	if err := os.WriteFile(typePath, []byte(contentType+"\n"), 0o640); err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]string{
		"url": "/background?v=" + fmt.Sprint(time.Now().UnixMilli()),
	})
}

func (s *Server) deleteBackground(response http.ResponseWriter, request *http.Request) {
	if err := s.requireSameOrigin(request); err != nil {
		writeError(response, http.StatusForbidden, err.Error())
		return
	}
	imagePath, typePath := s.backgroundPaths()
	for _, path := range []string{imagePath, typePath} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			handleStoreError(response, err)
			return
		}
	}
	response.WriteHeader(http.StatusNoContent)
}

type opmlDocument struct {
	XMLName xml.Name `xml:"opml"`
	Version string   `xml:"version,attr,omitempty"`
	Head    opmlHead `xml:"head"`
	Body    opmlBody `xml:"body"`
}

type opmlHead struct {
	Title       string `xml:"title"`
	DateCreated string `xml:"dateCreated,omitempty"`
}

type opmlBody struct {
	Outlines []opmlOutline `xml:"outline"`
}

type opmlOutline struct {
	Text     string        `xml:"text,attr,omitempty"`
	Title    string        `xml:"title,attr,omitempty"`
	Type     string        `xml:"type,attr,omitempty"`
	XMLURL   string        `xml:"xmlUrl,attr,omitempty"`
	HTMLURL  string        `xml:"htmlUrl,attr,omitempty"`
	Outlines []opmlOutline `xml:"outline,omitempty"`
}

func (s *Server) exportOPML(response http.ResponseWriter, request *http.Request) {
	feeds, err := s.store.Feeds(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	folders, err := s.store.Folders(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	byParent := make(map[int64][]store.Folder)
	for _, folder := range folders {
		parent := int64(0)
		if folder.ParentID != nil {
			parent = *folder.ParentID
		}
		byParent[parent] = append(byParent[parent], folder)
	}
	var makeFolder func(store.Folder) opmlOutline
	makeFolder = func(folder store.Folder) opmlOutline {
		outline := opmlOutline{Text: folder.Name, Title: folder.Name}
		for _, subscription := range feeds {
			if containsID(subscription.FolderIDs, folder.ID) {
				outline.Outlines = append(outline.Outlines, feedOutline(subscription))
			}
		}
		for _, child := range byParent[folder.ID] {
			outline.Outlines = append(outline.Outlines, makeFolder(child))
		}
		return outline
	}
	document := opmlDocument{
		Version: "2.0",
		Head: opmlHead{
			Title: "VoidRSS subscriptions", DateCreated: time.Now().Format(time.RFC1123Z),
		},
	}
	for _, folder := range byParent[0] {
		document.Body.Outlines = append(document.Body.Outlines, makeFolder(folder))
	}
	for _, subscription := range feeds {
		if len(subscription.FolderIDs) == 0 {
			document.Body.Outlines = append(document.Body.Outlines, feedOutline(subscription))
		}
	}
	response.Header().Set("Content-Type", "text/x-opml; charset=utf-8")
	response.Header().Set("Content-Disposition", `attachment; filename="voidrss-subscriptions.opml"`)
	_, _ = response.Write([]byte(xml.Header))
	encoder := xml.NewEncoder(response)
	encoder.Indent("", "  ")
	_ = encoder.Encode(document)
}

func feedOutline(subscription store.Feed) opmlOutline {
	return opmlOutline{
		Text: subscription.Title, Title: subscription.Title, Type: "rss",
		XMLURL: subscription.URL, HTMLURL: subscription.SiteURL,
	}
}

func (s *Server) importOPML(response http.ResponseWriter, request *http.Request) {
	if err := s.requireSameOrigin(request); err != nil {
		writeError(response, http.StatusForbidden, err.Error())
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, 12<<20)
	var reader io.Reader = request.Body
	if strings.HasPrefix(request.Header.Get("Content-Type"), "multipart/form-data") {
		file, _, err := request.FormFile("opml")
		if err != nil {
			writeError(response, http.StatusBadRequest, "an OPML file is required")
			return
		}
		defer file.Close()
		reader = file
	}
	var document opmlDocument
	decoder := xml.NewDecoder(reader)
	if err := decoder.Decode(&document); err != nil {
		writeError(response, http.StatusBadRequest, "invalid OPML: "+err.Error())
		return
	}

	existingFolders, _ := s.store.Folders(request.Context())
	folderIndex := make(map[string]int64)
	for _, folder := range existingFolders {
		folderIndex[folderKey(folder.ParentID, folder.Name)] = folder.ID
	}
	imported, skipped, foldersCreated, membershipsMerged := 0, 0, 0, 0
	var walk func([]opmlOutline, *int64)
	walk = func(outlines []opmlOutline, parentID *int64) {
		for _, outline := range outlines {
			title := strings.TrimSpace(outline.Title)
			if title == "" {
				title = strings.TrimSpace(outline.Text)
			}
			if strings.TrimSpace(outline.XMLURL) != "" {
				folderIDs := []int64(nil)
				if parentID != nil {
					folderIDs = []int64{*parentID}
				}
				if exists, err := s.store.MergeFeedFoldersByURL(
					request.Context(), outline.XMLURL, folderIDs,
				); err == nil && exists {
					skipped++
					if len(folderIDs) > 0 {
						membershipsMerged++
					}
					continue
				}
				if _, err := s.store.CreateFeed(request.Context(), outline.XMLURL, title, folderIDs); err != nil {
					skipped++
				} else {
					imported++
				}
				continue
			}
			nextParent := parentID
			if title != "" {
				key := folderKey(parentID, title)
				if id, exists := folderIndex[key]; exists {
					nextParent = &id
				} else if folder, err := s.store.CreateFolder(request.Context(), title, parentID); err == nil {
					folderIndex[key] = folder.ID
					nextParent = &folder.ID
					foldersCreated++
				}
			}
			walk(outline.Outlines, nextParent)
		}
	}
	walk(document.Body.Outlines, nil)
	writeJSON(response, http.StatusOK, map[string]int{
		"imported": imported, "skipped": skipped, "foldersCreated": foldersCreated,
		"membershipsMerged": membershipsMerged,
	})
}

func folderKey(parentID *int64, name string) string {
	parent := int64(0)
	if parentID != nil {
		parent = *parentID
	}
	return fmt.Sprintf("%d:%s", parent, strings.ToLower(strings.TrimSpace(name)))
}

func containsID(values []int64, expected int64) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}
