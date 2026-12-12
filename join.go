package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
)

// An mp4 file is a list of boxes: a length of 4 bytes, a name of 4 bytes, and the contents,
// which can be boxes again. YouTube's files begin with a moov box, which describes the one
// track that is in the file, and then have the track in pieces of a few seconds: a moof box,
// which describes the piece, and an mdat box, with the data.

// box is a box in a file. Its data is the file's own, and includes the length and the name.
type box struct {
	name string
	data []byte
}

func (b box) contents() []byte { return b.data[8:] }

var errMP4 = errors.New("YouTube's file is not the kind of mp4 that this program can join")

// boxes returns the boxes that data consists of.
func boxes(data []byte) ([]box, error) {
	var list []box
	for len(data) > 0 {
		if len(data) < 8 {
			return nil, errMP4
		}
		size := uint64(binary.BigEndian.Uint32(data))
		if size < 8 || size > uint64(len(data)) { // also the special lengths 0 and 1, for huge files
			return nil, errMP4
		}
		list = append(list, box{string(data[4:8]), data[:size]})
		data = data[size:]
	}
	return list, nil
}

// find returns the box that the names lead to, each in the one before it.
func find(data []byte, names ...string) (box, error) {
	list, err := boxes(data)
	if err != nil {
		return box{}, err
	}
	i := slices.IndexFunc(list, func(b box) bool { return b.name == names[0] })
	if i < 0 {
		return box{}, fmt.Errorf("%w: it has no %s", errMP4, names[0])
	}
	if len(names) == 1 {
		return list[i], nil
	}
	return find(list[i].contents(), names[1:]...)
}

// newBox makes a box of its contents.
func newBox(name string, contents ...[]byte) []byte {
	data := append(make([]byte, 4, 8), name...)
	data = append(data, slices.Concat(contents...)...)
	binary.BigEndian.PutUint32(data, uint32(len(data)))
	return data
}

// number returns the 4 bytes at offset at of a box's contents, to read or change as a number.
func number(b box, at int) (word, error) {
	if len(b.contents()) < at+4 {
		return nil, errMP4
	}
	return word(b.contents()[at : at+4]), nil
}

type word []byte

func (w word) get() uint32  { return binary.BigEndian.Uint32(w) }
func (w word) set(n uint32) { binary.BigEndian.PutUint32(w, n) }

// piece is a moof box with its mdat box.
type piece struct {
	start      float64 // in seconds
	moof, mdat box
}

// track is what join needs of a file.
type track struct {
	ftyp, mvhd, trak, trex box
	scale                  uint32 // the time units in a second, for the whole file
	length                 uint32 // of the track, in those units
	pieces                 []piece
}

// readTrack reads a file of YouTube, and changes the number of its track to id. It also sets
// the lengths in the moov box to 0: they are for what is outside the pieces, and some players
// add them to the length of the pieces.
func readTrack(file []byte, id uint32) (*track, error) {
	var t track
	var err error
	get := func(names ...string) box {
		b, e := find(file, names...)
		err = errors.Join(err, e)
		return b
	}
	t.ftyp, t.mvhd, t.trak, t.trex = get("ftyp"), get("moov", "mvhd"), get("moov", "trak"), get("moov", "mvex", "trex")
	tkhd, mdhd := get("moov", "trak", "tkhd"), get("moov", "trak", "mdia", "mdhd")
	if err != nil {
		return nil, err
	}
	var trackScale uint32 // the time units in a second, for the pieces
	for _, f := range []struct {
		b  box
		at int
		do func(word)
	}{
		{t.mvhd, 12, func(w word) { t.scale = w.get() }},
		{t.mvhd, 16, func(w word) { t.length = w.get(); w.set(0) }},
		{mdhd, 12, func(w word) { trackScale = w.get() }},
		{mdhd, 16, func(w word) { w.set(0) }},
		{tkhd, 12, func(w word) { w.set(id) }},
		{tkhd, 20, func(w word) { w.set(0) }},
		{t.trex, 4, func(w word) { w.set(id) }},
	} {
		if len(f.b.contents()) == 0 || f.b.contents()[0] != 0 { // version 1 has longer times
			return nil, errMP4
		}
		w, err := number(f.b, f.at)
		if err != nil {
			return nil, err
		}
		f.do(w)
	}
	if t.scale == 0 || trackScale == 0 {
		return nil, errMP4
	}
	if elst, err := find(t.trak.contents(), "edts", "elst"); err == nil { // what part of the track to play
		count, err1 := number(elst, 4)
		length, err2 := number(elst, 8)
		if err1 != nil || err2 != nil || count.get() != 1 || elst.contents()[0] != 0 {
			return nil, errMP4
		}
		length.set(0)
	}

	list, err := boxes(file)
	if err != nil {
		return nil, err
	}
	for i, b := range list {
		if b.name != "moof" {
			continue
		}
		if i+1 == len(list) || list[i+1].name != "mdat" {
			return nil, errMP4
		}
		tfhd, err1 := find(b.contents(), "traf", "tfhd")
		tfdt, err2 := find(b.contents(), "traf", "tfdt")
		if err := errors.Join(err1, err2); err != nil {
			return nil, err
		}
		flags, err1 := number(tfhd, 0)
		trackID, err2 := number(tfhd, 4)
		if err := errors.Join(err1, err2); err != nil {
			return nil, err
		}
		// The piece has to say where its data is as seen from its own start, as it will move.
		const fromOwnStart, fromFileStart = 0x20000, 1
		if flags.get()&fromOwnStart == 0 || flags.get()&fromFileStart != 0 {
			return nil, errMP4
		}
		trackID.set(id)
		var start uint64
		switch c := tfdt.contents(); {
		case len(c) >= 12 && c[0] == 1:
			start = binary.BigEndian.Uint64(c[4:])
		case len(c) >= 8 && c[0] == 0:
			start = uint64(binary.BigEndian.Uint32(c[4:]))
		default:
			return nil, errMP4
		}
		t.pieces = append(t.pieces, piece{float64(start) / float64(trackScale), b, list[i+1]})
	}
	if len(t.pieces) == 0 {
		return nil, errMP4
	}
	return &t, nil
}

// join writes one mp4 file to w, of a file with the picture and a file with the sound. It
// copies both as they are, without keeping another copy in memory. It changes the two files.
func join(w io.Writer, picture, sound []byte) error {
	p, err := readTrack(picture, 1)
	if err != nil {
		return err
	}
	s, err := readTrack(sound, 2)
	if err != nil {
		return err
	}

	nextTrack, err := number(p.mvhd, 96)
	if err != nil {
		return err
	}
	nextTrack.set(3)

	// The length of the whole file, in the time units of the picture, whose mvhd box it has.
	length := max(p.length, uint32(uint64(s.length)*uint64(p.scale)/uint64(s.scale)))
	mehd := newBox("mehd", make([]byte, 4), binary.BigEndian.AppendUint32(nil, length))

	moov := newBox("moov", p.mvhd.data, p.trak.data, s.trak.data, newBox("mvex", mehd, p.trex.data, s.trex.data))
	for _, data := range [][]byte{p.ftyp.data, moov} {
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	pieces := append(p.pieces, s.pieces...)
	slices.SortStableFunc(pieces, func(a, b piece) int {
		switch {
		case a.start < b.start:
			return -1
		case a.start > b.start:
			return 1
		}
		return 0
	})
	for i, piece := range pieces {
		mfhd, err := find(piece.moof.contents(), "mfhd")
		if err != nil {
			return err
		}
		order, err := number(mfhd, 4)
		if err != nil {
			return err
		}
		order.set(uint32(i + 1))
		for _, b := range []box{piece.moof, piece.mdat} {
			if _, err := w.Write(b.data); err != nil {
				return err
			}
		}
	}
	return nil
}
