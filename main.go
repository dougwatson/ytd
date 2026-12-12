// ytd downloads a YouTube video as an mp4 file.
//
//	ytd [-max 1080] [-o folder] <video link or id>
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/dougwatson/ytd/youtube"
)

// pieceSize is how much of a file is asked for at a time. YouTube refuses large pieces, and
// several at once.
const pieceSize = 1_000_000

func main() {
	maxHeight := flag.Int("max", 1080, "the largest picture `height` to download, such as 720 or 2160")
	folder := flag.String("o", "downloads", "the `folder` to save the video in")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: ytd [options] <video link or id>")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	file, err := download(ctx, flag.Arg(0), *maxHeight, *folder)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ytd:", err)
		os.Exit(1)
	}
	fmt.Println("Saved", file)
}

// download saves a video in folder and returns the name of the file.
func download(ctx context.Context, link string, maxHeight int, folder string) (string, error) {
	client := youtube.Client{MaxRoutines: 1, ChunkSize: pieceSize}
	if proxy := os.Getenv("PROXY"); proxy != "" && runtime.GOOS == "js" {
		client.HTTPClient = &http.Client{Transport: viaProxy(proxy)}
	}
	video, err := client.GetVideoContext(ctx, link)
	if err != nil {
		return "", err
	}
	picture, sound, err := pickFormats(video.Formats, maxHeight)
	if err != nil {
		return "", err
	}
	fmt.Printf("%s (%v, %s)\n", video.Title, video.Duration, picture.QualityLabel)

	// YouTube has the picture and the sound in separate files.
	pictureFile, err := fetch(ctx, &client, video, picture, "picture")
	if err != nil {
		return "", err
	}
	soundFile, err := fetch(ctx, &client, video, sound, "sound")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	// Under another name until it is complete.
	file := filepath.Join(folder, fileName(video.Title, video.ID))
	out, err := os.Create(file + ".part")
	if err != nil {
		return "", err
	}
	err = errors.Join(join(out, pictureFile, soundFile), out.Close())
	if err != nil {
		os.Remove(out.Name())
		return "", err
	}
	return file, os.Rename(out.Name(), file)
}

// viaProxy puts the address of a proxy in front of every address. In GoCoder a program runs
// in a web page, which cannot fetch from YouTube itself.
type viaProxy string

func (p viaProxy) RoundTrip(r *http.Request) (*http.Response, error) {
	address, err := url.Parse(string(p) + r.URL.String())
	if err != nil {
		return nil, err
	}
	r = r.Clone(r.Context())
	r.URL, r.Host = address, ""
	return http.DefaultTransport.RoundTrip(r)
}

// pickFormats returns the best picture that is not higher than maxHeight, and the best sound.
// It only takes H.264 and AAC, which every player knows, unless there is no such picture.
func pickFormats(formats youtube.FormatList, maxHeight int) (picture, sound *youtube.Format, err error) {
	better := func(f, than *youtube.Format) bool {
		if than == nil {
			return true
		}
		if f.Height != than.Height {
			return f.Height > than.Height
		}
		if a, b := strings.Contains(f.MimeType, "avc1"), strings.Contains(than.MimeType, "avc1"); a != b {
			return a
		}
		return f.Bitrate > than.Bitrate
	}
	original := func(f *youtube.Format) bool { return f.AudioTrack == nil || f.AudioTrack.AudioIsDefault }
	for i := range formats {
		f := &formats[i]
		switch {
		case strings.HasPrefix(f.MimeType, "video/mp4") && f.AudioChannels == 0:
			if min(f.Height, f.Width) <= maxHeight && better(f, picture) {
				picture = f
			}
		case strings.HasPrefix(f.MimeType, "audio/mp4") && strings.Contains(f.MimeType, "mp4a"):
			// A video can have sound in several languages: take the original one.
			if sound == nil || original(f) && !original(sound) ||
				original(f) == original(sound) && f.Bitrate > sound.Bitrate {
				sound = f
			}
		}
	}
	if picture == nil {
		return nil, nil, fmt.Errorf("no mp4 picture of at most %dp", maxHeight)
	}
	if sound == nil {
		return nil, nil, errors.New("no mp4 sound")
	}
	return picture, sound, nil
}

// fetch downloads one format of a video, and shows how far it is.
func fetch(ctx context.Context, client *youtube.Client, video *youtube.Video, format *youtube.Format, what string) ([]byte, error) {
	stream, size, err := client.GetStreamContext(ctx, video, format)
	if err != nil {
		return nil, fmt.Errorf("downloading the %s: %w", what, err)
	}
	defer stream.Close()
	var data bytes.Buffer
	n, err := io.Copy(&data, io.TeeReader(stream, &progress{what: what, size: size}))
	fmt.Println()
	if errors.Is(err, youtube.ErrUnexpectedStatusCode(http.StatusForbidden)) {
		return nil, fmt.Errorf("YouTube stopped sending the %s after %.1f of %.1f MB. It does this after about one minute of a longer video", what, float64(n)/1e6, float64(size)/1e6)
	}
	if err != nil {
		return nil, fmt.Errorf("downloading the %s: %w", what, err)
	}
	if size > 0 && n != size {
		return nil, fmt.Errorf("downloading the %s: got %d of %d bytes", what, n, size)
	}
	return data.Bytes(), nil
}

// progress shows on one line how much was written to it.
type progress struct {
	what       string
	size, done int64
}

func (p *progress) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	fmt.Printf("\r%-8s %.1f of %.1f MB", p.what, float64(p.done)/1e6, float64(p.size)/1e6)
	return len(b), nil
}

var notInFileNames = regexp.MustCompile(`[\x00-\x1f/\\:*?"<>|]+`)

// fileName makes a file name of a video's title.
func fileName(title, id string) string {
	name := strings.Join(strings.Fields(notInFileNames.ReplaceAllString(title, " ")), " ")
	name = strings.TrimLeft(name, ". ")
	for len(name) > 200 { // file systems allow 255 bytes
		r := []rune(name)
		name = string(r[:len(r)-1])
	}
	if name == "" {
		name = id
	}
	return name + ".mp4"
}
