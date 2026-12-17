package webdav

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/teapotovh/teapot/service/files/store"
)

func TestFileInfoContentType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file string
		want string
	}{
		{
			// Example in RFC 4918, section 9.1.5:
			// https://www.rfc-editor.org/rfc/rfc4918#section-9.1.5
			name: "rfc 4918 example",
			file: "front.html",
			want: "text/html; charset=utf-8",
		},
		{
			// RFC 4918 15.5 and RFC 9110 8.3: https://www.rfc-editor.org/rfc/rfc4918#section-15.5
			// https://www.rfc-editor.org/rfc/rfc9110#section-8.3
			name: "unknown extension",
			file: "claude-scan-x.zzzq",
			want: defaultType,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			info := fileInfo(store.Inode{Name: tt.file, Kind: store.KindFile}, "/"+tt.file)
			assert.Equal(t, tt.want, info.MIMEType)
		})
	}
}
