import React, { useState } from 'react';

function FileUpload() {
  const [selectedFile, setSelectedFile] = useState(null);
  const [message, setMessage] = useState('');
  const [fileUrl, setFileUrl] = useState('');
  const [error, setError] = useState('');

  const handleFileChange = (event) => {
    setSelectedFile(event.target.files[0]);
    setMessage('');
    setFileUrl('');
    setError('');
  };

  const handleSubmit = async (event) => {
    event.preventDefault();
    if (!selectedFile) {
      setError('Please select a file first.');
      return;
    }

    const formData = new FormData();
    formData.append('file', selectedFile);

    setMessage('Uploading...');
    setError('');
    setFileUrl('');

    try {
      const response = await fetch('http://localhost:8080/upload', {
        method: 'POST',
        body: formData,
        // Note: Don't set 'Content-Type': 'multipart/form-data' manually when using FormData with fetch.
        // The browser will set it automatically with the correct boundary.
      });

      const data = await response.json();

      if (response.ok) {
        setMessage('File uploaded successfully!');
        setFileUrl(data.fileUrl);
        console.log('Upload successful:', data);
      } else {
        setError(data.error || 'Upload failed. Server responded with an error.');
        console.error('Upload error response:', data);
      }
    } catch (err) {
      console.error('Upload request failed:', err);
      setError(`Upload failed: ${err.message}. Is the server running at http://localhost:8080?`);
    } finally {
      if(!error && !fileUrl) setMessage(''); // Clear "Uploading..." if it didn't succeed or fail with a message
    }
  };

  return (
    <div>
      <h2>File Upload</h2>
      <form onSubmit={handleSubmit}>
        <div>
          <input type="file" onChange={handleFileChange} />
        </div>
        <button type="submit" disabled={!selectedFile || message === 'Uploading...'}>
          {message === 'Uploading...' ? 'Uploading...' : 'Upload'}
        </button>
      </form>
      {message && !error && !fileUrl && <p style={{ color: 'blue' }}>{message}</p>}
      {error && <p style={{ color: 'red' }}>Error: {error}</p>}
      {fileUrl && (
        <div style={{ marginTop: '20px' }}>
          <p style={{ color: 'green' }}>{message}</p>
          <p>
            Uploaded File URL: <a href={fileUrl} target="_blank" rel="noopener noreferrer">{fileUrl}</a>
          </p>
          <p>File Name: {selectedFile?.name}</p>
        </div>
      )}
    </div>
  );
}

export default FileUpload; 