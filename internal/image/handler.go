package image

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/CodeAfu/go-ducc-api/internal/adapters/http/httputil"
	repo "github.com/CodeAfu/go-ducc-api/internal/adapters/postgresql/sqlc"
	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/jackc/pgx/v5"
)

type handler struct {
	service ImageService
}

func NewHandler(s ImageService) *handler {
	return &handler{
		service: s,
	}
}

// @Summary  Get all images
// @Tags     images
// @Produce  json
// @Success  200 {array} image.ImageResponse
// @Failure  500 {object} map[string]string
// @Router   /api/v3/images [get]
func (h *handler) GetImages(w http.ResponseWriter, r *http.Request) {
	images, err := h.service.GetImages(r.Context())
	if err != nil {
		slog.Error("error while fetching images from db", "err", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	httputil.Write(w, http.StatusOK, images)
}

// @Summary  Get image by ID
// @Tags     images
// @Accept   json
// @Produce  json
// @Param    body body     image.CreateImageRequest true "Image"
// @Success  201  {object} image.ImageResponse
// @Failure  400  {object} map[string]string
// @Security BearerAuth
// @Router   /api/v3/images [post]
func (h *handler) GetImageById(w http.ResponseWriter, r *http.Request) {
	id, ok := httputil.ParseID(w, r, "id")
	if !ok {
		return
	}
	image, err := h.service.GetImageById(r.Context(), id)
	if err != nil {
		slog.Error("error while fetching image from db", "err", err)
		switch {
		case errors.Is(err, ErrDoesNotExist):
			http.Error(w, err.Error(), http.StatusNotFound)
		case errors.Is(err, ErrDuplicateImage), errors.Is(err, ErrInvalidImage):
			http.Error(w, err.Error(), http.StatusBadRequest)
		default:
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	mimeType := http.DetectContentType(image.ImgData)
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Cache-Control", "public, max-age=21600") // 6 hours
	w.WriteHeader(http.StatusOK)
	w.Write(image.ImgData)
}

// @Summary  Upload image
// @Tags     images
// @Accept   json
// @Produce  json
// @Param    body body     image.CreateImageRequest true "Image"
// @Success  201  {object} image.ImageResponse
// @Failure  400  {object} map[string]string
// @Security BearerAuth
// @Router   /api/v3/images [post]
func (h *handler) CreateImage(w http.ResponseWriter, r *http.Request) {
	claims, ok := clerk.SessionClaimsFromContext(r.Context())
	if !ok {
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		token, bearer_ok := strings.CutPrefix(auth, "Bearer ")
		slog.Warn("image upload missing Clerk claims",
			"auth_present", auth != "",
			"bearer_prefix", bearer_ok,
			"jwt_segments", strings.Split(token, "."),
		)
		http.Error(w, "no session claims found", http.StatusUnauthorized)
		return
	}
	var req repo.CreateImageParams
	if err := httputil.Read(r, &req); err != nil {
		slog.Error("failed to read request body", "err", err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	userID := claims.Subject
	slog.Info("request payload: ",
		"filename", req.Filename,
		"fileext", req.Fileext,
		"added_by", req.AddedBy,
		"clerk_id", userID,
	)
	createdImage, err := h.service.CreateImage(r.Context(), req)
	if err != nil {
		if errors.Is(err, ErrDuplicateImage) {
			slog.Error("duplicate image detected", "err", err)
			http.Error(w, "image already exists", http.StatusConflict)
			return
		}
		slog.Error("error occurred while creating image", "err", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	httputil.Write(w, http.StatusCreated, createdImage)
}

// @Summary  Delete image
// @Tags     images
// @Param    id  path     int  true  "Image ID"
// @Success  204
// @Failure  404 {object} map[string]string
// @Security BearerAuth
// @Router   /api/v3/images/{id} [delete]
func (h *handler) DeleteImage(w http.ResponseWriter, r *http.Request) {
	id, ok := httputil.ParseID(w, r, "id")
	if !ok {
		return
	}
	if err := h.service.DeleteImage(r.Context(), id); err != nil {
		if errors.Is(err, ErrProtectedImage) {
			slog.Error("this image is protected from deletion", "err", err)
			http.Error(w, "you are not allowed to delete this image", http.StatusConflict)
		}
		slog.Error("error occurred while attempting to delete image", "err", err, "id", id)
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
