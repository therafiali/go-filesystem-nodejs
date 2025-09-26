package main

import (
	"compress/gzip"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"filesystem-server/internal/filestore"
	"filesystem-server/internal/handlers"
)

const (
	storageDir    = "../uploads"
	serverAddress = ":8080"
	baseURL       = "http://localhost:8080" // Base URL for file links
)

// corsMiddleware adds necessary CORS headers to each response.
// For development, it's often okay to allow all origins ("*").
// For production, you should restrict this to your frontend's actual origin.
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// You might want to restrict this to your frontend's development server URL
		// e.g., "http://localhost:5173" if using Vite on that port.
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE")
		w.Header().Set("Access-Control-Allow-Headers", "Accept, Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization")

		// If it's an OPTIONS preflight request, handle it and return.
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		// Call the next handler in the chain.
		next.ServeHTTP(w, r)
	})
}

// fileServingHandler creates a handler for serving files, with on-the-fly gzip decompression if needed.
func fileServingHandler(baseStorageDir string) http.Handler {
	absBaseStorageDir, err := filepath.Abs(baseStorageDir)
	if err != nil {
		log.Fatalf("FATAL: Failed to get absolute path for storage directory '%s': %v", baseStorageDir, err)
	}
	log.Printf("Serving files from absolute path: %s", absBaseStorageDir)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedCleanFileName := r.URL.Path // e.g., "myvideo.mp4" from URL /files/myvideo.mp4

		// Path to the potentially gzipped version on disk
		diskFilePathGzipped := filepath.Join(absBaseStorageDir, requestedCleanFileName+".gz")
		// Path to the file as requested (without .gz)
		diskFilePathAsIs := filepath.Join(absBaseStorageDir, requestedCleanFileName)

		var actualDiskFilePath string
		var isServedGzipped bool // True if the file on disk is .gz and we might serve it compressed or decompress it
		var resolvedFileInfo os.FileInfo

		// Try to find the .gz version first
		infoGz, errGz := os.Stat(diskFilePathGzipped)
		if errGz == nil && !infoGz.IsDir() {
			actualDiskFilePath = diskFilePathGzipped
			isServedGzipped = true
			resolvedFileInfo = infoGz
		} else {
			// .gz not found or is a dir, try the path as is
			infoAsIs, errAsIs := os.Stat(diskFilePathAsIs)
			if errAsIs == nil && !infoAsIs.IsDir() {
				actualDiskFilePath = diskFilePathAsIs
				isServedGzipped = false // Serving a file that is not stored with .gz extension
				resolvedFileInfo = infoAsIs
			} else {
				// Neither version found, or another error occurred
				log.Printf("File not found (checked '%s' and '%s'): %v, %v", diskFilePathGzipped, diskFilePathAsIs, errGz, errAsIs)
				http.NotFound(w, r)
				return
			}
		}

		// Security check: Ensure the final path is still within the intended storage directory
		absActualDiskFilePath, err := filepath.Abs(actualDiskFilePath)
		if err != nil {
			log.Printf("Error creating absolute path for '%s': %v", actualDiskFilePath, err)
			http.Error(w, "Invalid file path processing", http.StatusInternalServerError)
			return
		}
		if !strings.HasPrefix(absActualDiskFilePath, absBaseStorageDir) {
			log.Printf("Security: Path traversal attempt. Requested: '%s', Resolved to serve: '%s' from '%s'", requestedCleanFileName, filepath.Base(actualDiskFilePath), absActualDiskFilePath)
			http.Error(w, "Invalid file path", http.StatusForbidden)
			return
		}

		// This check is redundant if os.Stat calls already check !IsDir(), but explicit is good.
		if resolvedFileInfo.IsDir() {
			log.Printf("Attempt to access directory: %s", actualDiskFilePath)
			http.NotFound(w, r)
			return
		}

		// Determine content type from the clean/original filename
		contentType := mime.TypeByExtension(filepath.Ext(requestedCleanFileName))
		if contentType == "" {
			contentType = "application/octet-stream"
		}

		// Set Content-Disposition using the clean filename
		w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", filepath.Base(requestedCleanFileName)))

		if isServedGzipped {
			// We are serving a file that is stored as .gz (actualDiskFilePath points to something.ext.gz)
			if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				// Client accepts gzip, serve the .gz file directly with Content-Encoding header
				w.Header().Set("Content-Type", contentType)
				w.Header().Set("Content-Encoding", "gzip")
				http.ServeFile(w, r, actualDiskFilePath)
			} else {
				// Client does not accept gzip, decompress on the fly
				gzFile, err := os.Open(actualDiskFilePath)
				if err != nil {
					log.Printf("Error opening gzipped file '%s' for decompression: %v", actualDiskFilePath, err)
					http.Error(w, "Error reading file", http.StatusInternalServerError)
					return
				}
				defer gzFile.Close()

				gzReader, err := gzip.NewReader(gzFile)
				if err != nil {
					log.Printf("Error creating gzip reader for '%s': %v", actualDiskFilePath, err)
					http.Error(w, "Error processing file", http.StatusInternalServerError)
					return
				}
				defer gzReader.Close()

				w.Header().Set("Content-Type", contentType)
				// ServeContent is better here as it handles Range requests properly with an io.ReadSeeker
				// However, gzip.Reader is not an io.ReadSeeker. For simplicity, stick with io.Copy for now.
				// For production, consider pre-calculating uncompressed size and using http.ServeContent
				// or buffering the entire decompressed file if Range requests are critical.
				if _, copyErr := io.Copy(w, gzReader); copyErr != nil {
					log.Printf("Error copying decompressed data for '%s' to response: %v", actualDiskFilePath, copyErr)
				}
			}
		} else {
			// Serving a file that is NOT stored as .gz (actualDiskFilePath points to something.ext)
			w.Header().Set("Content-Type", contentType) // Ensure content type is set
			http.ServeFile(w, r, actualDiskFilePath)
		}
	})
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	// Create the local file store
	// It will create the 'storageDir' if it doesn't exist.
	localStore, err := filestore.NewLocalFileStore(storageDir, baseURL)
	if err != nil {
		log.Fatalf("Failed to create local file store: %v", err)
	}
	log.Printf("Serving files from directory: %s", storageDir)

	// Create the upload handler with the local store
	uploadHandler := handlers.NewUploadHandler(localStore)

	// Setupmux and routes
	mux := http.NewServeMux()

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"status":"healthy"}`)
	})

	// Use the upload handler instance for the /upload route
	mux.Handle("/upload", uploadHandler)

	// Use the new custom file serving handler
	customFileServer := fileServingHandler(storageDir)
	mux.Handle("/files/", http.StripPrefix("/files/", customFileServer))

	log.Printf("Server starting on %s", serverAddress)

	// Wrap the mux with the CORS middleware
	coursedMux := corsMiddleware(mux)

	if err := http.ListenAndServe(serverAddress, coursedMux); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
