package handlers

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"

	"filesystem-server/internal/filestore"
	"filesystem-server/pkg/api"
)

// MaxUploadSize defines the maximum allowed file size for uploads (e.g., 10 MB)
const MaxUploadSize = 10 << 20 // 10 MB

// UploadHandler holds dependencies for the upload handlers, like the FileStore.
type UploadHandler struct {
	Store filestore.FileStore
}

// NewUploadHandler creates a new UploadHandler with the given FileStore.
func NewUploadHandler(store filestore.FileStore) *UploadHandler {
	return &UploadHandler{Store: store}
}

// ServeHTTP makes UploadHandler satisfy the http.Handler interface.
// It specifically handles file uploads, now with gzip compression.
func (h *UploadHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		jsonError(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	// Parse the multipart form, with a limit on the memory used for parts
	if err := r.ParseMultipartForm(int64(MaxUploadSize)); err != nil {
		msg := fmt.Sprintf("Failed to parse multipart form: %v. Ensure Content-Type is multipart/form-data and size <= %dMB", err, MaxUploadSize/(1<<20))
		jsonError(w, msg, http.StatusBadRequest)
		return
	}

	// Retrieve the file from form data
	// "file" is the key of the file in the form
	file, handler, err := r.FormFile("file")
	if err != nil {
		jsonError(w, "Invalid file key in form or no file uploaded. Expected key 'file'.", http.StatusBadRequest)
		return
	}
	defer file.Close()

	// Basic validation: filename
	if handler.Filename == "" {
		jsonError(w, "Uploaded file must have a name.", http.StatusBadRequest)
		return
	}

	// Potentially sanitize the filename to prevent path traversal or invalid characters
	// For simplicity, we're using it directly but in production, sanitize it.
	safeFileName := filepath.Clean(filepath.Base(handler.Filename))
	if safeFileName == "." || safeFileName == ".." {
		jsonError(w, "Invalid filename.", http.StatusBadRequest)
		return
	}

	compressedFileName := safeFileName + ".gz"
	log.Printf("Received file: %s, compressing to: %s, Original Size: %d\n", handler.Filename, compressedFileName, handler.Size)

	// Use io.Pipe to stream the compression
	pipeReader, pipeWriter := io.Pipe()
	gzipWriter := gzip.NewWriter(pipeWriter)

	go func() {
		defer pipeWriter.Close() // Close writer to signal reader that we're done
		defer gzipWriter.Close() // Ensure gzip writer is closed to flush compressed data

		_, copyErr := io.Copy(gzipWriter, file)
		if copyErr != nil {
			// This error needs to be propagated to the main goroutine if possible,
			// or at least logged. pipeReader will see an error from the broken pipe.
			log.Printf("Error copying to gzip writer for %s: %v", handler.Filename, copyErr)
			// Closing the pipeWriter with an error will make the pipeReader return this error.
			pipeWriter.CloseWithError(fmt.Errorf("failed during compression: %w", copyErr))
			return
		}
	}()

	// Upload the compressed stream
	uploadResponse, err := h.Store.Upload(compressedFileName, pipeReader)
	if err != nil {
		log.Printf("Error uploading compressed file %s: %v\n", compressedFileName, err)
		// Ensure pipeReader is closed if not already, though CloseWithError in goroutine should handle it.
		pipeReader.Close() // Or pipeReader.CloseWithError(err)
		jsonError(w, fmt.Sprintf("Failed to upload compressed file: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(uploadResponse); err != nil {
		log.Printf("Error encoding success response: %v\n", err)
	}
}

// jsonError is a helper to return JSON formatted errors
func jsonError(w http.ResponseWriter, message string, statusCode int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	response := api.ErrorResponse{Error: message}
	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("Error encoding error response: %v\n", err)
		// Fallback if JSON encoding fails for the error itself
		http.Error(w, message, statusCode)
	}
}
