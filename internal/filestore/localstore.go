package filestore

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"filesystem-server/pkg/api"
)

// LocalFileStore implements the FileStore interface for storing files on the local disk.
// It requires a base path for storage and a base URL for constructing file access URLs.
type LocalFileStore struct {
	StorageBasePath string // e.g., "./uploads"
	ServerBaseURL   string // e.g., "http://localhost:8080"
}

// NewLocalFileStore creates a new LocalFileStore.
// It also ensures the base storage directory exists.
func NewLocalFileStore(storageBasePath string, serverBaseURL string) (*LocalFileStore, error) {
	if storageBasePath == "" {
		storageBasePath = "./uploads" // Default storage path
	}
	if serverBaseURL == "" {
		serverBaseURL = "http://localhost:8080" // Default server URL for links
	}

	// Ensure the storage directory exists
	if err := os.MkdirAll(storageBasePath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create storage directory %s: %w", storageBasePath, err)
	}

	return &LocalFileStore{
		StorageBasePath: storageBasePath,
		ServerBaseURL:   serverBaseURL,
	}, nil
}

// Upload saves the file (which is expected to be named with .gz by the handler if compressed)
// to the local disk. The response will contain the original filename and URL (without .gz).
func (s *LocalFileStore) Upload(fileNameWithGz string, content io.Reader) (*api.UploadResponse, error) {
	destPath := filepath.Join(s.StorageBasePath, fileNameWithGz) // File is saved with .gz

	// Create the destination file
	dst, err := os.Create(destPath)
	if err != nil {
		return nil, fmt.Errorf("failed to create destination file %s: %w", destPath, err)
	}
	defer dst.Close()

	// Copy the content
	writtenBytes, err := io.Copy(dst, content)
	if err != nil {
		return nil, fmt.Errorf("failed to copy content to file %s: %w", destPath, err)
	}

	// Determine original filename for the response (strip .gz)
	originalFileName := fileNameWithGz
	if strings.HasSuffix(fileNameWithGz, ".gz") {
		originalFileName = strings.TrimSuffix(fileNameWithGz, ".gz")
	}

	fileURL := fmt.Sprintf("%s/files/%s", s.ServerBaseURL, originalFileName) // URL without .gz

	return &api.UploadResponse{
		FileName: originalFileName, // Original name without .gz for the response
		FileURL:  fileURL,          // Clean URL for the response
		FileSize: writtenBytes,     // Size of the (potentially compressed) file on disk
	}, nil
}
