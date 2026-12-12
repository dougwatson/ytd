# YouTube video downloader

Downloads a video as an mp4 file, picture and sound. It is written in Go only, and also runs in your web browser.

**Most videos longer than a minute do not work.** YouTube usually stops sending after about one minute of a video (December 2026), and then nothing is saved.

## In your browser

Open it in [GoCoder](https://gocoder.io/app/#github.com/dougwatson/ytd) and click **Run**. It downloads a video of 19 seconds, with a button to play it. For another video, put its link or id in **Options**, under **Arguments**.

If YouTube answers "sign in to confirm you're not a bot", it has refused GoCoder's proxy, which it does at times. Try again later, or run GoCoder on your own computer, where it uses your own internet connection:

```
go run github.com/gocoderio/gocoder/local@latest
```

Then open `http://localhost:7878/app/#github.com/dougwatson/ytd`.

## In a terminal

```
go run github.com/dougwatson/ytd@latest jNQXAC9IVRw
go run github.com/dougwatson/ytd@latest -max 720 -o ~/Movies "https://www.youtube.com/watch?v=jNQXAC9IVRw"
```

- `-max` is the largest picture height: 1080 when not given
- `-o` is the folder to save in: `downloads` when not given

## How it works

YouTube has the picture and the sound in separate files. `join.go` puts them in one, without any other program. When YouTube changes and downloads stop working, update the library that does the rest, in [youtube](youtube/README.md).
