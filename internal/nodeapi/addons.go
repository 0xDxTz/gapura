package nodeapi

// HashRequest asks for the SHA-512 sums of files in the server directory.
type HashRequest struct {
	Paths []string `json:"paths"`
}

// HashResponse leaves out paths that are not readable files.
type HashResponse struct {
	SHA512 map[string]string `json:"sha512"` // by path as asked, hex
}
