package api

// UploadResponse defines the structure for the response after a successful file upload.
// It contains the URL of the uploaded file.
// We might add more fields later, like file ID, size, or type.

type UploadResponse struct {
	FileName string `json:"fileName"`
	FileURL  string `json:"fileUrl"`
	FileSize int64  `json:"fileSize"`
}

// ErrorResponse defines a standard structure for API error responses.
type ErrorResponse struct {
	Error string `json:"error"`
} 