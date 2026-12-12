# YouTube video downloader

Downloads a video as an mp4 file, picture and sound. It needs only Go: `join.go` puts the picture and the sound, which YouTube has in separate files, in one file.

```
go run . "https://www.youtube.com/watch?v=jNQXAC9IVRw"
go run . -max 720 -o ~/Movies jNQXAC9IVRw
```

`-max` is the largest picture height (1080 when not given), `-o` the folder to save in (`downloads`).

**Most videos longer than a minute do not work.** YouTube usually stops sending after about one minute of a video (December 2026), and then nothing is saved.

In [GoCoder](https://gocoder.io/app/) it fetches through GoCoder's proxy, where YouTube usually answers "sign in to confirm you're not a bot". Run it on your own computer instead. When YouTube changes and downloads stop working, update the library that does the work, in [youtube](youtube/README.md).
