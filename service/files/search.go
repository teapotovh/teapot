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

// ChunkRange locates a chunk in an extracted passage.
type ChunkRange struct {
	Passage int        `json:"passage"`
	Start   int        `json:"start"`
	End     int        `json:"end"`
	Page    int        `json:"page,omitempty"`
	Rect    *ChunkRect `json:"rect,omitempty"`
}
