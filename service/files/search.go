package files

// SearchVersion is the version of the files search data format.
const SearchVersion = "v1"

// DocumentProperties are the search properties for files documents.
type DocumentProperties struct {
	V1 *DocumentPropertiesV1 `json:"v1,omitempty"`
}

// DocumentPropertiesV1 is version 1 of the files document properties.
type DocumentPropertiesV1 struct {
	UID int64 `json:"uid"`
}

// DocumentRef identifies a file in the files service.
type DocumentRef struct {
	V1 *DocumentRefV1 `json:"v1,omitempty"`
}

// DocumentRefV1 is version 1 of the files document reference.
type DocumentRefV1 struct {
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

// ChunkBytes locates a passage with source byte offsets.
type ChunkBytes struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// ChunkPDF locates a passage with a PDF page and rectangle.
type ChunkPDF struct {
	Page int       `json:"page"`
	Rect ChunkRect `json:"rect"`
}

// ChunkRange locates a passage in a file.
type ChunkRange struct {
	V1 *ChunkRangeV1 `json:"v1,omitempty"`
}

// ChunkRangeV1 is version 1 of a chunk range.
type ChunkRangeV1 struct {
	Bytes *ChunkBytes `json:"bytes,omitempty"`
	PDF   *ChunkPDF   `json:"pdf,omitempty"`
}
