package files

// DocumentProperties are the custom search properties for files documents.
type DocumentProperties struct {
	UID int64 `json:"uid"`
}

// DocumentRef identifies a file in the files service.
type DocumentRef struct {
	UID    int64  `json:"uid"`
	NodeID uint64 `json:"nodeId"`
	Path   string `json:"path"`
}

// ChunkRect is a bounding box in a document chunk position.
type ChunkRect struct {
	XMin float64 `json:"xMin"`
	YMin float64 `json:"yMin"`
	XMax float64 `json:"xMax"`
	YMax float64 `json:"yMax"`
}

// ChunkRange locates a chunk in a file.
type ChunkRange struct {
	// Start is the byte offset in the file where the chunk starts.
	Start *int `json:"start,omitempty"`
	// End is the byte offset in the file where the chunk ends.
	End *int `json:"end,omitempty"`
	// Page is the 1-based PDF page number.
	Page int `json:"page,omitempty"`
	// Rect is the bounding box of the PDF passage in PDF points.
	Rect *ChunkRect `json:"rect,omitempty"`
}
