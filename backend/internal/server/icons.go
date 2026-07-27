package server

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func (s *Server) feedIcon(response http.ResponseWriter, request *http.Request) {
	feedID, ok := s.parseID(response, request, "feedID")
	if !ok {
		return
	}
	iconDir := filepath.Join(s.cfg.DataDir, "icons")
	imagePath := filepath.Join(iconDir, fmt.Sprintf("%d.image", feedID))
	typePath := filepath.Join(iconDir, fmt.Sprintf("%d.type", feedID))
	missingPath := filepath.Join(iconDir, fmt.Sprintf("%d.missing", feedID))
	if contentType := readContentType(typePath); contentType != "" {
		response.Header().Set("Content-Type", contentType)
		response.Header().Set("Cache-Control", "private, max-age=86400")
		http.ServeFile(response, request, imagePath)
		return
	}
	if info, err := os.Stat(missingPath); err == nil &&
		time.Since(info.ModTime()) < 24*time.Hour {
		http.NotFound(response, request)
		return
	}
	subscription, err := s.store.Feed(request.Context(), feedID)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	if subscription.IconURL == "" {
		http.NotFound(response, request)
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), 20*time.Second)
	defer cancel()
	data, contentType, err := s.fetcher.FetchImage(ctx, subscription.IconURL)
	if err != nil {
		if makeErr := os.MkdirAll(iconDir, 0o750); makeErr == nil {
			_ = writePrivateFile(missingPath, []byte(time.Now().Format(time.RFC3339)+"\n"))
		}
		http.NotFound(response, request)
		return
	}
	if err := os.MkdirAll(iconDir, 0o750); err != nil {
		handleStoreError(response, err)
		return
	}
	if err := writePrivateFile(imagePath, data); err != nil {
		handleStoreError(response, err)
		return
	}
	if err := writePrivateFile(typePath, []byte(contentType+"\n")); err != nil {
		handleStoreError(response, err)
		return
	}
	_ = os.Remove(missingPath)
	response.Header().Set("Content-Type", contentType)
	response.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = response.Write(data)
}

func writePrivateFile(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".voidrss-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Chmod(0o640); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempName, path); err != nil {
		return err
	}
	return nil
}
