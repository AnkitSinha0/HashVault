package handlers

import (
	"net/http"
	"strconv"

	"github.com/AnkitSinha0/HashVault/internal/dto"
	"github.com/AnkitSinha0/HashVault/internal/middleware"
	"github.com/AnkitSinha0/HashVault/internal/services"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type FileHandler struct {
	svc services.FileService
}

func NewFileHandler(svc services.FileService) *FileHandler {
	return &FileHandler{svc: svc}
}

// POST /api/v1/files/init-upload
func (h *FileHandler) InitUpload(c *gin.Context) {
	var req dto.InitUploadRequest
	if !bindJSON(c, &req) {
		return
	}

	userID := middleware.MustGetUserID(c)
	resp, err := h.svc.InitUpload(c.Request.Context(), userID, req)
	if err != nil {
		respondServiceError(c, err)
		return
	}
	respondOK(c, resp)
}

// POST /api/v1/files/confirm
func (h *FileHandler) Confirm(c *gin.Context) {
	var req dto.ConfirmUploadRequest
	if !bindJSON(c, &req) {
		return
	}

	userID := middleware.MustGetUserID(c)
	resp, err := h.svc.ConfirmUpload(c.Request.Context(), userID, req)
	if err != nil {
		respondServiceError(c, err)
		return
	}
	respondCreated(c, resp)
}

// GET /api/v1/files?folder_id=<uuid>&limit=<n>&cursor=<next_cursor>
// Without folder_id it lists the files at the root.
func (h *FileHandler) List(c *gin.Context) {
	var folderID *uuid.UUID
	if raw := c.Query("folder_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			respondError(c, http.StatusBadRequest, "invalid folder_id")
			return
		}
		folderID = &id
	}
	limit := 0
	if raw := c.Query("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			respondError(c, http.StatusBadRequest, "limit must be a positive number")
			return
		}
		limit = n
	}

	userID := middleware.MustGetUserID(c)
	resp, err := h.svc.List(c.Request.Context(), userID, folderID, c.Query("cursor"), limit)
	if err != nil {
		respondServiceError(c, err)
		return
	}
	respondOK(c, resp)
}

// GET /api/v1/files/:id/download
func (h *FileHandler) Download(c *gin.Context) {
	fileID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, http.StatusBadRequest, "invalid file id")
		return
	}

	userID := middleware.MustGetUserID(c)
	resp, err := h.svc.Download(c.Request.Context(), userID, fileID)
	if err != nil {
		respondServiceError(c, err)
		return
	}
	respondOK(c, resp)
}

// DELETE /api/v1/files/:id
func (h *FileHandler) Delete(c *gin.Context) {
	fileID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, http.StatusBadRequest, "invalid file id")
		return
	}

	userID := middleware.MustGetUserID(c)
	if err := h.svc.Delete(c.Request.Context(), userID, fileID); err != nil {
		respondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
