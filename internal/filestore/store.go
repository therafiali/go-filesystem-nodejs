package filestore

import (
	"filesystem-server/pkg/api"
	"io"
)

// FileStore defines the interface for file storage operations.
// This allows for different implementations (e.g., local disk, S3, GCS).
type FileStore interface {
	// Upload saves the content of the reader to the store with the given filename
	// and returns metadata about the stored file or an error.
	Upload(fileName string, content io.Reader) (*api.UploadResponse, error)

	// GetPresignedURL generates a presigned URL for accessing a file.
	// This might not be directly used if we serve files through our server,
	// but it's good practice for bucket-based storage.
	// GetPresignedURL(fileName string) (string, error)

	// Delete removes a file from the store.
	// Delete(fileName string) error
}

// We will add concrete implementations of this interface later.
// For example, a LocalFileStore or an S3FileStore.
