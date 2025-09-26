const express = require('express');
const multer = require('multer');
const zlib = require('zlib');
const fs = require('fs');
const path = require('path');
const mime = require('mime-types'); // For determining MIME types

const app = express();
const port = 3001; // Node.js server on a different port than Go server

// --- Configuration ---
// Relative to the filesystem-server root, not node-server
const UPLOADS_DIR_RELATIVE_TO_PROJECT_ROOT = 'uploads'; 
const uploadsDir = path.join(__dirname, '..', UPLOADS_DIR_RELATIVE_TO_PROJECT_ROOT);

// Ensure uploads directory exists at the project root level
if (!fs.existsSync(uploadsDir)) {
    fs.mkdirSync(uploadsDir, { recursive: true });
    console.log(`Created uploads directory: ${uploadsDir}`);
}

// --- CORS Middleware ---
app.use((req, res, next) => {
    res.setHeader('Access-Control-Allow-Origin', '*'); // Adjust for production
    res.setHeader('Access-Control-Allow-Methods', 'GET, POST, OPTIONS, PUT, DELETE');
    res.setHeader('Access-Control-Allow-Headers', 'Content-Type, Authorization, Accept-Encoding');
    if (req.method === 'OPTIONS') {
        return res.sendStatus(200);
    }
    next();
});

// --- Multer Setup (for file uploads) ---
// We'll handle saving manually to allow for compression stream
const storage = multer.memoryStorage(); // Store file in memory first
const upload = multer({ storage: storage });

// --- Routes ---
app.get('/health', (req, res) => {
    res.status(200).json({ status: 'healthy', message: 'Node.js server is running' });
});

// POST /upload - Handles file uploads and compresses them
app.post('/upload', upload.single('file'), (req, res) => {
    if (!req.file) {
        return res.status(400).json({ error: "No file uploaded. Expected key 'file'." });
    }

    const originalFileName = req.file.originalname;
    const safeOriginalFileName = path.basename(originalFileName); // Basic sanitization
    const compressedFileNameOnDisk = `${safeOriginalFileName}.gz`;
    const filePathOnDisk = path.join(uploadsDir, compressedFileNameOnDisk);

    console.log(`Received file: ${originalFileName}, compressing to: ${compressedFileNameOnDisk}`);

    const readableStream = require('stream').Readable.from(req.file.buffer);
    const gzip = zlib.createGzip();
    const writableStream = fs.createWriteStream(filePathOnDisk);

    readableStream.pipe(gzip).pipe(writableStream);

    writableStream.on('finish', () => {
        fs.stat(filePathOnDisk, (err, stats) => {
            if (err) {
                console.error('Error getting file stats after upload:', err);
                return res.status(500).json({ error: 'Failed to finalize file upload.' });
            }
            const serverBaseURL = `${req.protocol}://${req.get('host').replace(port, 8080)}`; // Assuming Go server handles /files
            // OR if Node server handles /files itself: const serverBaseURL = `${req.protocol}://${req.get('host')}`;
            
            // If Go server (port 8080) is serving /files/
            // Then the URL should point to the Go server for consistency with the existing setup.
            // The Go server already knows how to handle the .gz extension transparently.
            const fileUrl = `${serverBaseURL}/files/${safeOriginalFileName}`;

            res.status(200).json({
                fileName: safeOriginalFileName, // Original name without .gz
                fileUrl: fileUrl,             // Clean URL (Go server will handle .gz lookup)
                fileSize: stats.size,         // Size of the compressed file on disk
                message: 'File compressed and saved successfully.'
            });
        });
    });

    writableStream.on('error', (err) => {
        console.error('Error writing compressed file:', err);
        res.status(500).json({ error: 'Failed to save compressed file.' });
    });

    gzip.on('error', (err) => {
        console.error('Error during gzip compression:', err);
        res.status(500).json({ error: 'Failed during file compression.' });
    });
    readableStream.on('error', (err) => {
        console.error('Error reading uploaded file buffer:', err);
        res.status(500).json({ error: 'Failed to read uploaded file.' });
    });
});

// GET /files/:filename - Serves files, handling .gz transparently
app.get('/:filename', (req, res) => {
    const requestedCleanFileName = path.basename(req.params.filename); // Sanitize
    const diskFilePathGzipped = path.join(uploadsDir, `${requestedCleanFileName}.gz`);
    const diskFilePathAsIs = path.join(uploadsDir, requestedCleanFileName);

    // Security check: Ensure the path doesn't try to escape uploadsDir
    const resolvedGzippedPath = path.resolve(diskFilePathGzipped);
    const resolvedAsIsPath = path.resolve(diskFilePathAsIs);
    const resolvedUploadsDir = path.resolve(uploadsDir);

    if (!resolvedGzippedPath.startsWith(resolvedUploadsDir) && !resolvedAsIsPath.startsWith(resolvedUploadsDir) ) {
        console.warn(`Path traversal attempt: ${req.params.filename}`);
        return res.status(403).send('Forbidden');
    }

    // Check for .gz file first
    fs.stat(diskFilePathGzipped, (errGz, statsGz) => {
        if (errGz == null && !statsGz.isDirectory()) {
            // .gz file exists
            const contentType = mime.lookup(requestedCleanFileName) || 'application/octet-stream';
            res.setHeader('Content-Disposition', `inline; filename="${requestedCleanFileName}"`);
            
            const acceptEncoding = req.headers['accept-encoding'] || '';
            if (acceptEncoding.includes('gzip')) {
                res.setHeader('Content-Type', contentType);
                res.setHeader('Content-Encoding', 'gzip');
                fs.createReadStream(diskFilePathGzipped).pipe(res);
            } else {
                res.setHeader('Content-Type', contentType);
                const gunzip = zlib.createGunzip();
                fs.createReadStream(diskFilePathGzipped).pipe(gunzip).pipe(res);
            }
        } else {
            // .gz not found, try as-is (non-compressed)
            fs.stat(diskFilePathAsIs, (errAsIs, statsAsIs) => {
                if (errAsIs == null && !statsAsIs.isDirectory()) {
                    const contentType = mime.lookup(requestedCleanFileName) || 'application/octet-stream';
                    res.setHeader('Content-Disposition', `inline; filename="${requestedCleanFileName}"`);
                    res.setHeader('Content-Type', contentType);
                    fs.createReadStream(diskFilePathAsIs).pipe(res);
                } else {
                    console.log(`File not found: ${requestedCleanFileName} (checked .gz and as-is)`);
                    res.status(404).send('File not found');
                }
            });
        }
    });
});

// --- Start Server ---
app.listen(port, () => {
    console.log(`Node.js file server listening on port ${port}`);
    console.log(`Uploads will be stored in: ${uploadsDir}`);
    console.log(`Files will be served from /files/ relative to ${uploadsDir}`);
});

// Helper for Readable from buffer (if not available in older Node versions)
if (!require('stream').Readable.from) {
    require('stream').Readable.from = function(source) {
        const readable = new require('stream').Readable();
        if (Buffer.isBuffer(source) || typeof source === 'string') {
            readable.push(source);
            readable.push(null);
        } else if (Symbol.iterator in source) {
            for (const chunk of source) {
                readable.push(chunk);
            }
            readable.push(null);
        }
        return readable;
    };
}
