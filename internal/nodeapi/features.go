package nodeapi

// UploadTarget makes a backup go to object storage instead of the node's disk:
// the node uploads part n to URLs[n] and returns the ETags in BackupResult.
// The panel starts and completes the multipart upload.
type UploadTarget struct {
	PartSize int64    `json:"part_size"`
	URLs     []string `json:"urls"` // presigned; running out of them fails the backup
}

type UploadedPart struct {
	Number int    `json:"number"` // from 1
	ETag   string `json:"etag"`
}

// RestoreFromURLRequest restores an archive that is not on this node: from
// object storage, or (URL empty) from the request body with the other fields
// as query parameters, which is how a server moves in from another node.
type RestoreFromURLRequest struct {
	URL    string `json:"url,omitempty"`
	SHA256 string `json:"sha256"`
	Wipe   bool   `json:"wipe"`
}

// FetchRequest downloads one file into the server directory.
type FetchRequest struct {
	URL      string `json:"url"`
	SHA512   string `json:"sha512,omitempty"` // hex; one of the two is required
	SHA256   string `json:"sha256,omitempty"`
	Path     string `json:"path"`
	MaxBytes int64  `json:"max_bytes"`
	Replace  string `json:"replace,omitempty"` // an older file that goes when this one is in place
}
