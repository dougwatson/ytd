package main

import (
	"io"
	"strings"
	"testing"

	"github.com/dougwatson/ytd/youtube"
)

func TestPickFormats(t *testing.T) {
	formats := youtube.FormatList{
		{ItagNo: 18, MimeType: `video/mp4; codecs="avc1.42001E, mp4a.40.2"`, Width: 640, Height: 360, AudioChannels: 2},
		{ItagNo: 401, MimeType: `video/mp4; codecs="av01.0.12M.08"`, Width: 3840, Height: 2160, Bitrate: 9},
		{ItagNo: 399, MimeType: `video/mp4; codecs="av01.0.08M.08"`, Width: 1920, Height: 1080, Bitrate: 9},
		{ItagNo: 137, MimeType: `video/mp4; codecs="avc1.640028"`, Width: 1920, Height: 1080, Bitrate: 5},
		{ItagNo: 248, MimeType: `video/webm; codecs="vp9"`, Width: 1920, Height: 1080, Bitrate: 10},
		{ItagNo: 136, MimeType: `video/mp4; codecs="avc1.4d401f"`, Width: 1280, Height: 720, Bitrate: 3},
		{ItagNo: 139, MimeType: `audio/mp4; codecs="mp4a.40.5"`, Bitrate: 1, AudioChannels: 2},
		{ItagNo: 140, MimeType: `audio/mp4; codecs="mp4a.40.2"`, Bitrate: 2, AudioChannels: 2},
		{ItagNo: 380, MimeType: `audio/mp4; codecs="ac-3"`, Bitrate: 5, AudioChannels: 6},
		{ItagNo: 251, MimeType: `audio/webm; codecs="opus"`, Bitrate: 4, AudioChannels: 2},
	}
	for maxHeight, want := range map[int]int{2160: 401, 1080: 137, 800: 136} {
		picture, sound, err := pickFormats(formats, maxHeight)
		if err != nil || picture.ItagNo != want || sound.ItagNo != 140 {
			t.Errorf("max %d: got %v, %v, %v", maxHeight, picture, sound, err)
		}
	}
	if _, _, err := pickFormats(formats, 100); err == nil {
		t.Error("no error when every picture is too large")
	}
}

func TestFileName(t *testing.T) {
	for title, want := range map[string]string{
		"AC/DC: What?  Live": "AC DC What Live.mp4",
		"../../etc/passwd":   "etc passwd.mp4",
		"???":                "id.mp4",
	} {
		got := fileName(title, "id")
		if strings.TrimSpace(got) != want {
			t.Errorf("fileName(%q) = %q, want %q", title, got, want)
		}
	}
	if n := len(fileName(strings.Repeat("ä", 300), "id")); n > 255 {
		t.Errorf("a long title gives a name of %d bytes", n)
	}
}

// Files that are cut off or damaged give an error, not a panic.
func TestJoinDamaged(t *testing.T) {
	for _, data := range []string{"", "x", "\x00\x00\x00\x08moov", "\x00\x00\x00\x00moov", "\xff\xff\xff\xffmoov", "\x00\x00\x00\x10moov\x00\x00\x00\x08mvhd"} {
		if err := join(io.Discard, []byte(data), []byte(data)); err == nil {
			t.Errorf("join(%q): no error", data)
		}
	}
}
