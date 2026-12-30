package tags

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// The block types of FLAC's metadata.
const (
	blockStreamInfo = 0
	blockSeekTable  = 3
	blockComment    = 4
	blockPicture    = 6

	codecFLAC       = "flac"
	blockHeaderSize = 4
	streamInfoSize  = 34
	maxBlockSize    = 1<<24 - 1
	lastBlock       = 0x80
	frontCover      = 3
	vendor          = "sleeve"
)

var errNotFLAC = errors.New("not a FLAC file")

var errBigCover = errors.New("the cover is too large for FLAC")

type flacBlock struct {
	body []byte
	kind byte
}

// flacBlocks splits a file into its metadata and its audio. Unlike most
// readers it doesn't care about the order of the blocks: some programs put
// the cover first, which the format forbids.
func flacBlocks(b []byte) (blocks []flacBlock, audio []byte, err error) {
	b = b[id3Length(b):]
	if len(b) < 4 || string(b[:4]) != "fLaC" {
		return nil, nil, errNotFLAC
	}
	b = b[4:]
	for {
		if len(b) < blockHeaderSize {
			return nil, nil, errNotFLAC
		}
		n := int(b[1])<<16 | int(b[2])<<8 | int(b[3])
		if len(b) < blockHeaderSize+n {
			return nil, nil, errNotFLAC
		}
		blocks = append(blocks, flacBlock{kind: b[0] &^ lastBlock, body: b[blockHeaderSize : blockHeaderSize+n]})
		last := b[0]&lastBlock != 0
		if b = b[blockHeaderSize+n:]; last {
			break
		}
	}
	if !slices.ContainsFunc(blocks, func(x flacBlock) bool { return x.kind == blockStreamInfo && len(x.body) == streamInfoSize }) {
		return nil, nil, errNotFLAC
	}
	return blocks, b, nil
}

// writeFLAC keeps the stream info, the seek table and the audio, and writes
// everything else anew.
func writeFLAC(path string, s *Set, cover []byte) error {
	return remakeFLAC(path, func([]flacBlock) map[string][]string { return s.fields(codecFLAC) }, cover, false)
}

// editFLAC changes only the tags of the set, and the pictures only if there's
// a new one or if they have to go.
func editFLAC(path string, s *Set, cover []byte, keepPictures bool) error {
	return remakeFLAC(path, func(blocks []flacBlock) map[string][]string {
		old := map[string][]string{}
		for _, x := range blocks {
			if x.kind == blockComment {
				readComments(x.body, old)
			}
		}
		if !keepPictures {
			delete(old, "METADATA_BLOCK_PICTURE")
		}
		return merge(old, s.fields(codecFLAC))
	}, cover, keepPictures)
}

// remakeFLAC writes the metadata anew and copies the audio as it is.
func remakeFLAC(path string, tags func([]flacBlock) map[string][]string, cover []byte, keepPictures bool) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}
	blocks, audio, err := flacBlocks(b)
	if err != nil {
		return err
	}
	keep := func(kind byte) (out []flacBlock) {
		for _, x := range blocks {
			if x.kind == kind {
				return []flacBlock{x} // each may occur only once
			}
		}
		return nil
	}
	next := slices.Concat(keep(blockStreamInfo), keep(blockSeekTable), []flacBlock{{kind: blockComment, body: comments(tags(blocks))}})
	if keepPictures {
		for _, x := range blocks {
			if x.kind == blockPicture {
				next = append(next, x)
			}
		}
	}
	if len(cover) > 0 {
		pic := pictureBlock(cover)
		if len(pic) > maxBlockSize {
			return errBigCover
		}
		next = append(next, flacBlock{kind: blockPicture, body: pic})
	}
	next = append(next, flacBlock{kind: 1, body: make([]byte, padding)})
	out := make([]byte, 0, len(audio)+len(cover)+1<<16)
	out = append(out, "fLaC"...)
	for i, x := range next {
		kind := x.kind
		if i == len(next)-1 {
			kind |= lastBlock
		}
		n := len(x.body)
		out = append(out, kind, byte(n>>16), byte(n>>8), byte(n))
		out = append(out, x.body...)
	}
	return rewrite(path, append(out, audio...))
}

func comments(fields map[string][]string) []byte {
	keys, n := make([]string, 0, len(fields)), 0
	for k, vs := range fields {
		keys = append(keys, k)
		n += len(vs)
	}
	slices.Sort(keys)
	out := binary.LittleEndian.AppendUint32(nil, uint32(len(vendor)))
	out = append(out, vendor...)
	out = binary.LittleEndian.AppendUint32(out, uint32(n))
	for _, k := range keys {
		for _, v := range fields[k] {
			line := k + "=" + v
			out = binary.LittleEndian.AppendUint32(out, uint32(len(line)))
			out = append(out, line...)
		}
	}
	return out
}

// readFLAC returns the tags and the best picture of a FLAC file.
func readFLAC(b []byte) (fields map[string][]string, cover []byte, err error) {
	blocks, _, err := flacBlocks(b)
	if err != nil {
		return nil, nil, err
	}
	fields = map[string][]string{}
	front := false
	for _, x := range blocks {
		switch x.kind {
		case blockComment:
			readComments(x.body, fields)
		case blockPicture:
			if kind, img := readPicture(x.body); len(img) > 0 && (cover == nil || kind == frontCover && !front) {
				cover, front = img, kind == frontCover
			}
		}
	}
	for _, v := range fields["METADATA_BLOCK_PICTURE"] {
		if raw, err := base64.StdEncoding.DecodeString(v); err == nil && cover == nil {
			_, cover = readPicture(raw)
		}
	}
	return fields, cover, nil
}

// readComments is lenient: it keeps what it can read of a broken block.
func readComments(b []byte, into map[string][]string) {
	next := func() (string, bool) {
		if len(b) < 4 {
			return "", false
		}
		n := int(binary.LittleEndian.Uint32(b))
		if b = b[4:]; n < 0 || n > len(b) {
			return "", false
		}
		s := string(b[:n])
		b = b[n:]
		return s, true
	}
	if _, ok := next(); !ok || len(b) < 4 {
		return
	}
	n := binary.LittleEndian.Uint32(b)
	b = b[4:]
	for range n {
		line, ok := next()
		if !ok {
			return
		}
		if k, v, ok := strings.Cut(line, "="); ok && v != "" {
			k = strings.ToUpper(k)
			into[k] = append(into[k], strings.ToValidUTF8(v, "\ufffd"))
		}
	}
}

func readPicture(b []byte) (kind uint32, img []byte) {
	field := func() []byte {
		if len(b) < 4 {
			return nil
		}
		n := int(binary.BigEndian.Uint32(b))
		if b = b[4:]; n < 0 || n > len(b) {
			b = nil
			return nil
		}
		v := b[:n]
		b = b[n:]
		return v
	}
	if len(b) < 4 {
		return 0, nil
	}
	kind = binary.BigEndian.Uint32(b)
	b = b[4:]
	field() // type of the image
	field() // description
	if len(b) < 16 {
		return kind, nil
	}
	b = b[16:] // width, height, depth, colors
	return kind, field()
}

func pictureBlock(img []byte) []byte {
	const mime = "image/jpeg"
	w, h := jpegSize(img)
	out := binary.BigEndian.AppendUint32(nil, frontCover)
	out = binary.BigEndian.AppendUint32(out, uint32(len(mime)))
	out = append(out, mime...)
	for _, v := range []int{0, w, h, 24, 0, len(img)} { // empty description, size, depth, no palette
		out = binary.BigEndian.AppendUint32(out, uint32(v))
	}
	return append(out, img...)
}
