package store

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	filespb "github.com/teapotovh/teapot/proto/files"
)

const (
	// RootNodeID is the node id of the root directory.
	RootNodeID uint64 = 0

	// PageSize is the number of inodes returned by one list page.
	PageSize = 256
)

// storedKind is the persisted kind of an inode.
type storedKind int16

const (
	storedDirectory storedKind = iota
	storedFile
)

// Inode is the stored state of a file or a directory.
type Inode struct {
	UID      int64
	NodeID   uint64
	ParentID uint64
	Name     string
	Kind     Kind
	Size     int64
	ModTime  time.Time
	Hash     Hash
	S3Key    string
	Revision uint64
	Deleted  bool
}

// IsRoot reports whether the inode is the root directory. The root is its own parent.
func (i Inode) IsRoot() bool {
	return i.NodeID == i.ParentID
}

// Proto returns the wire form of the inode.
func (i Inode) Proto() *filespb.Inode {
	message := &filespb.Inode{
		Identifier: &filespb.InodeIdentifier{
			Uid:    i.UID,
			NodeId: i.NodeID,
		},
		Revision:   i.Revision,
		ParentId:   i.ParentID,
		Name:       i.Name,
		ModifiedAt: timestamppb.New(i.ModTime),
	}

	if i.Kind == KindFile {
		message.Kind = &filespb.Inode_File{File: &filespb.FileKind{
			Ref:  i.S3Key,
			Hash: []byte(i.Hash),
			Size: i.Size,
		}}
	} else {
		message.Kind = &filespb.Inode_Directory{Directory: &filespb.DirectoryKind{}}
	}

	return message
}

func storedKindOf(kind Kind) (storedKind, error) {
	switch kind {
	case KindDirectory:
		return storedDirectory, nil
	case KindFile:
		return storedFile, nil
	default:
		return 0, ErrInvalidKind
	}
}
