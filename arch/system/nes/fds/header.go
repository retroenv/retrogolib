// Package fds identifies Famicom Disk System images.
package fds

import "bytes"

// HeaderSize is the number of bytes to read from the start of an image for
// SideOffset. It includes the optional file header and the signature of the first disk side.
const HeaderSize = 32

const (
	fileHeaderMagic = "FDS\x1a"
	fileHeaderSize  = 16

	// The disk information block at the start of a side has block code 1 and this text.
	// See https://www.nesdev.org/wiki/FDS_disk_format
	sideSignature = "\x01*NINTENDO-HVC*"
)

// SideOffset returns the offset of the first disk side. The result is true
// if the signature of a disk side is at that offset.
//
// An image can have a 16-byte file header before the first side. The function
// needs the first HeaderSize bytes of the image or all bytes of a shorter image.
// It does not check the number of sides in the header or the size of the image.
// See https://www.nesdev.org/wiki/FDS_file_format
func SideOffset(data []byte) (uint32, bool) {
	offset := 0
	if bytes.HasPrefix(data, []byte(fileHeaderMagic)) {
		offset = fileHeaderSize
	}

	valid := len(data) >= offset && bytes.HasPrefix(data[offset:], []byte(sideSignature))

	return uint32(offset), valid
}
