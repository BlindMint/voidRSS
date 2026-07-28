package server

import (
	"bytes"
	"context"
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
	scope := strings.TrimSpace(request.URL.Query().Get("scope"))
	if scope == "" {
		scope = "all"
	}
	folderID := parseQueryInt(request, "folderId")
	document, filename, err := scopedOPML(feeds, folders, scope, folderID)
	if err != nil {
		writeError(response, http.StatusBadRequest, err.Error())
		return
	}
	encoded, err := encodeOPML(document)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	response.Header().Set("Content-Type", "text/x-opml; charset=utf-8")
	response.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	_, _ = response.Write(encoded)
}

func scopedOPML(
	feeds []store.Feed,
	folders []store.Folder,
	scope string,
	folderID int64,
) (opmlDocument, string, error) {
	selectedFolders := make(map[int64]bool)
	selectedFeeds := make(map[int64]bool)
	filename := "voidrss-subscriptions.opml"
	switch scope {
	case "all":
		for _, subscription := range feeds {
			selectedFeeds[subscription.ID] = true
		}
		for _, folder := range folders {
			selectedFolders[folder.ID] = true
		}
	case "enabled", "disabled", "errors", "unfoldered":
		filename = "voidrss-" + scope + ".opml"
		for _, subscription := range feeds {
			matches := scope == "enabled" && subscription.Enabled ||
				scope == "disabled" && !subscription.Enabled ||
				scope == "errors" && subscription.LastError != "" ||
				scope == "unfoldered" && len(subscription.FolderIDs) == 0
			if matches {
				selectedFeeds[subscription.ID] = true
				for _, id := range subscription.FolderIDs {
					selectedFolders[id] = true
				}
			}
		}
		includeFolderAncestors(selectedFolders, folders)
	case "folder":
		if folderID <= 0 {
			return opmlDocument{}, "", errors.New("a folder is required for folder export")
		}
		found := false
		for _, folder := range folders {
			if folder.ID == folderID {
				found = true
				break
			}
		}
		if !found {
			return opmlDocument{}, "", errors.New("folder not found")
		}
		selectedFolders[folderID] = true
		changed := true
		for changed {
			changed = false
			for _, folder := range folders {
				if folder.ParentID != nil && selectedFolders[*folder.ParentID] &&
					!selectedFolders[folder.ID] {
					selectedFolders[folder.ID] = true
					changed = true
				}
			}
		}
		for _, subscription := range feeds {
			for _, id := range subscription.FolderIDs {
				if selectedFolders[id] {
					selectedFeeds[subscription.ID] = true
					break
				}
			}
		}
		filename = fmt.Sprintf("voidrss-folder-%d.opml", folderID)
	default:
		return opmlDocument{}, "", errors.New("unknown OPML export scope")
	}

	byParent := make(map[int64][]store.Folder)
	for _, folder := range folders {
		if !selectedFolders[folder.ID] {
			continue
		}
		parent := int64(0)
		if folder.ParentID != nil && selectedFolders[*folder.ParentID] {
			parent = *folder.ParentID
		}
		byParent[parent] = append(byParent[parent], folder)
	}
	var makeFolder func(store.Folder) opmlOutline
	makeFolder = func(folder store.Folder) opmlOutline {
		outline := opmlOutline{Text: folder.Name, Title: folder.Name}
		for _, subscription := range feeds {
			if selectedFeeds[subscription.ID] &&
				containsID(subscription.FolderIDs, folder.ID) {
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
		if selectedFeeds[subscription.ID] && len(subscription.FolderIDs) == 0 {
			document.Body.Outlines = append(document.Body.Outlines, feedOutline(subscription))
		}
	}
	return document, filename, nil
}

func includeFolderAncestors(selected map[int64]bool, folders []store.Folder) {
	parentByID := make(map[int64]*int64, len(folders))
	for index := range folders {
		parentByID[folders[index].ID] = folders[index].ParentID
	}
	for id := range selected {
		parent := parentByID[id]
		for parent != nil {
			selected[*parent] = true
			parent = parentByID[*parent]
		}
	}
}

func encodeOPML(document opmlDocument) ([]byte, error) {
	var output bytes.Buffer
	output.WriteString(xml.Header)
	encoder := xml.NewEncoder(&output)
	encoder.Indent("", "  ")
	if err := encoder.Encode(document); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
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
	report := s.importOPMLDocument(request.Context(), document)
	writeJSON(response, http.StatusOK, report)
}

type opmlImportReport struct {
	Imported          int `json:"imported"`
	Skipped           int `json:"skipped"`
	FoldersCreated    int `json:"foldersCreated"`
	MembershipsMerged int `json:"membershipsMerged"`
}

func (s *Server) importOPMLDocument(
	ctx context.Context,
	document opmlDocument,
) opmlImportReport {
	existingFolders, _ := s.store.Folders(ctx)
	folderIndex := make(map[string]int64)
	for _, folder := range existingFolders {
		folderIndex[folderKey(folder.ParentID, folder.Name)] = folder.ID
	}
	report := opmlImportReport{}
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
					ctx, outline.XMLURL, folderIDs,
				); err == nil && exists {
					report.Skipped++
					if len(folderIDs) > 0 {
						report.MembershipsMerged++
					}
					continue
				}
				if _, err := s.store.CreateFeed(ctx, outline.XMLURL, title, folderIDs); err != nil {
					report.Skipped++
				} else {
					report.Imported++
				}
				continue
			}
			nextParent := parentID
			if title != "" {
				key := folderKey(parentID, title)
				if id, exists := folderIndex[key]; exists {
					nextParent = &id
				} else if folder, err := s.store.CreateFolder(ctx, title, parentID); err == nil {
					folderIndex[key] = folder.ID
					nextParent = &folder.ID
					report.FoldersCreated++
				}
			}
			walk(outline.Outlines, nextParent)
		}
	}
	walk(document.Body.Outlines, nil)
	return report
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
