package nodeapi

// UploadTarget makes a backup go to object storage instead of the node's disk:
// the node uploads part n to URLs[n] and returns the ETags in BackupResult.
// The panel starts and completes the multipart upload.
type UploadTarget struct {
	PartSize int64    `json:"part_size"`
	URLs     []string `json:"urls"` // presigned; running out of them fails the backup
	// Private: the admin's bucket is on a private network. Without it the node
	// refuses to connect to one.
	Private bool `json:"private,omitempty"`
}

// MoveID is the backup that carries a server to another node. The node deletes
// it as soon as the server is no longer moving.
const MoveID = "move"

type UploadedPart struct {
	Number int    `json:"number"` // from 1
	ETag   string `json:"etag"`
}

// RestoreFromURLRequest restores an archive that is not on this node: from
// object storage. The restore event names BackupID.
//
// A server moves in from another node on the same route: the archive is the
// body (Content-Type application/zstd) and ?sha256= its checksum. The answer
// comes when everything is unpacked and verified: 204, no event.
type RestoreFromURLRequest struct {
	BackupID string `json:"backup_id"`
	URL      string `json:"url"`
	SHA256   string `json:"sha256"`
	Wipe     bool   `json:"wipe"`
	Private  bool   `json:"private,omitempty"` // as in UploadTarget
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
