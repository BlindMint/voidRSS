package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"voidrss/internal/store"
)

func (s *Server) startRefresh(response http.ResponseWriter, request *http.Request) {
	if err := s.requireSameOrigin(request); err != nil {
		writeError(response, http.StatusForbidden, err.Error())
		return
	}
	var body struct {
		FeedID   int64 `json:"feedId"`
		FolderID int64 `json:"folderId"`
	}
	if !s.decodeJSON(response, request, &body) {
		return
	}
	operation, reused, err := s.beginRefresh(request.Context(), body.FeedID, body.FolderID)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	status := http.StatusAccepted
	if reused {
		status = http.StatusOK
	}
	writeJSON(response, status, operation)
}

func (s *Server) getRefresh(response http.ResponseWriter, request *http.Request) {
	operation, err := s.store.RefreshOperation(
		request.Context(), chi.URLParam(request, "operationID"),
	)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, operation)
}

func (s *Server) activeRefresh(response http.ResponseWriter, request *http.Request) {
	operation, err := s.store.LatestActiveRefresh(request.Context())
	if store.IsNoRefreshOperation(err) {
		response.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, operation)
}

func (s *Server) beginRefresh(
	ctx context.Context,
	feedID int64,
	folderID int64,
) (store.RefreshOperation, bool, error) {
	scope := "all"
	if feedID > 0 {
		scope = fmt.Sprintf("feed:%d", feedID)
	} else if folderID > 0 {
		scope = fmt.Sprintf("folder:%d", folderID)
	} else if folderID < 0 {
		scope = "unfoldered"
	}
	if operation, err := s.store.ActiveRefreshByScope(ctx, scope); err == nil {
		return operation, true, nil
	} else if !store.IsNoRefreshOperation(err) {
		return store.RefreshOperation{}, false, err
	}
	feeds, err := s.store.Feeds(ctx)
	if err != nil {
		return store.RefreshOperation{}, false, err
	}
	activeFeedIDs, err := s.store.ActiveRefreshFeedIDs(ctx)
	if err != nil {
		return store.RefreshOperation{}, false, err
	}
	folderIDs := map[int64]bool{}
	if folderID > 0 {
		descendants, err := s.store.FolderAndDescendantIDs(ctx, folderID)
		if err != nil {
			return store.RefreshOperation{}, false, err
		}
		for _, id := range descendants {
			folderIDs[id] = true
		}
	}
	feedIDs := make([]int64, 0, len(feeds))
	for _, subscription := range feeds {
		if !subscription.Enabled {
			continue
		}
		if feedID > 0 && subscription.ID != feedID {
			continue
		}
		if folderID > 0 {
			inScope := false
			for _, membershipID := range subscription.FolderIDs {
				if folderIDs[membershipID] {
					inScope = true
					break
				}
			}
			if !inScope {
				continue
			}
		} else if folderID < 0 && len(subscription.FolderIDs) > 0 {
			continue
		}
		if _, active := activeFeedIDs[subscription.ID]; active {
			continue
		}
		feedIDs = append(feedIDs, subscription.ID)
	}
	operationID, err := randomOperationID()
	if err != nil {
		return store.RefreshOperation{}, false, err
	}
	operation, err := s.store.CreateRefreshOperation(ctx, operationID, scope, feedIDs)
	if err != nil {
		return store.RefreshOperation{}, false, err
	}
	if len(feedIDs) > 0 {
		go s.runRefresh(operationID, feedIDs)
	}
	return operation, false, nil
}

func (s *Server) runRefresh(operationID string, feedIDs []int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	workers := s.cfg.FetchWorkers
	if workers < 1 {
		workers = 1
	}
	semaphore := make(chan struct{}, workers)
	done := make(chan struct{}, len(feedIDs))
	for _, feedID := range feedIDs {
		semaphore <- struct{}{}
		go func(id int64) {
			defer func() {
				<-semaphore
				done <- struct{}{}
			}()
			fetchErr := s.fetcher.Fetch(ctx, id)
			if err := s.store.CompleteRefreshFeed(
				context.WithoutCancel(ctx), operationID, id, fetchErr,
			); err != nil {
				s.logger.Error("update refresh progress",
					"operation_id", operationID, "feed_id", id, "error", err)
			}
		}(feedID)
	}
	for range feedIDs {
		<-done
	}
}

func randomOperationID() (string, error) {
	value := make([]byte, 12)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}
