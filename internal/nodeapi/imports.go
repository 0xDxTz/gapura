package nodeapi

// UnpackResult answers POST /v1/servers/{id}/files/unpack: a tar.gz in the
// request body goes into the server directory as it arrives, over what is there.
type UnpackResult struct {
	// DroppedLinks led out of the server directory and were left out.
	DroppedLinks []string `json:"dropped_links"`
}
