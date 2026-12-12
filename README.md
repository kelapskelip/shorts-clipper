# shorts-clipper

A full-album video can run for an hour, and most people will only ever meet it through a minute of it — the minute that shows up in a Shorts feed. This program cuts that minute out. You point it at the long video, say where the good stretch starts, and it hands back a vertical 9:16 clip with the original sound still on it.

Nothing is re-timed and nothing is re-scored. The clip is the same footage at the same speed, just reframed tall.

## Pick the minute

```sh
./shorts-clipper --input denny-slowmo.mp4 --output denny-short.mp4 --start 5:03
```

That takes sixty seconds starting at 5:03 — the point where the second song begins, say — and writes a 1080x1920 clip. Start times can be written the way a player shows them (`5:03`, `1:02:30`) or as plain seconds (`303`). A shorter or longer clip is one flag away, up to three minutes:

```sh
./shorts-clipper --input denny-slowmo.mp4 --output denny-short.mp4 \
  --start 303 --duration 45
```

If the stretch you asked for runs past the end of the input, the clip is shortened to what remains and the program says so before it starts. A start point beyond the end is an error, not an empty file.

## Two ways to fill a tall frame

A landscape picture does not fit a vertical frame, so something has to give. There are two honest options, and `--mode` chooses between them.

**`blur`, the default,** keeps the whole picture. The frame is filled with a blurred, slightly darkened copy of the footage itself, and the sharp original sits centred on top of it. Nothing is cut off and there are no black bars; the fill is the video's own colours, so it never clashes with the picture.

**`crop`** fills the frame with picture and nothing else. The footage is scaled until it covers 9:16 and the sides are cut away. This looks stronger when the subject is in the middle of the frame, and worse when it is not — on wide scenic footage you can lose exactly the part you wanted to show.

```sh
./shorts-clipper --input night-ride.mp4 --output night-short.mp4 \
  --start 0:30 --mode crop
```

Smaller output is allowed as long as it stays 9:16 with even dimensions: `--width 720 --height 1280` renders faster and uploads faster, at some cost in sharpness. Anything that is not 9:16 is refused up front rather than quietly stretched.

## Words on the picture

`--title` draws one line of white text near the top, on a translucent dark box so it stays readable over bright footage:

```sh
./shorts-clipper --input ajeng-slowmo.mp4 --output ajeng-short.mp4 \
  --start 0:00 --title "AJENG FEBRIA - DAHLIA"
```

The text is set in a bold sans font from the operating system — DejaVu Sans Bold or Liberation Sans Bold on Linux, Arial Bold on Windows and macOS. If none of those is present, the clip is still rendered, without the title, and a warning explains why. A missing font should not cost you the clip.

The title is drawn on one line at a size meant to be read on a phone. A long title shrinks to fit inside the frame instead of running off the edges, so short still reads better — but nothing gets cut off.

## Every flag, in plain terms

- `--input` and `--output` are required. The input is never modified.
- `--start` defaults to `0`. Seconds or `mm:ss`.
- `--duration` defaults to `60`, and may not exceed `180`. Seconds or `mm:ss`.
- `--mode` is `blur` or `crop`, defaulting to `blur`.
- `--width` and `--height` default to `1080` and `1920`. They must be even and in a 9:16 ratio.
- `--title` is optional, and off unless given.
- `--overwrite` allows replacing an existing output file. Without it, an existing file stops the run.

The output is H.264 at CRF 21 with the `medium` preset, `yuv420p`, and faststart, so it plays while it uploads. The frame rate is kept from the input, capped at 30. Audio is the input's own audio for that stretch, re-encoded to AAC at 160k; an input with no audio produces a silent clip and a warning.

Before it exits, the program probes the result and checks the resolution is exactly what was asked for and the duration is within half a second of the request. A clip that fails either check is reported as an error instead of being left behind as a surprise.

## Getting it running

Download the binary for your system from the [Releases page](https://github.com/kelapskelip/shorts-clipper/releases) — Linux, Windows, and macOS, each in the usual two architectures, with a `sha256sums.txt` alongside for checking the download. On Linux and macOS, make it executable first: `chmod +x shorts-clipper-*`.

FFmpeg is the one thing you install yourself, with both `ffmpeg` and `ffprobe` on PATH. The program checks for them at startup and stops with a clear message if either is missing.

To build from source instead, Go 1.22 or later:

```sh
git clone https://github.com/kelapskelip/shorts-clipper.git
cd shorts-clipper
go build -o shorts-clipper .
./shorts-clipper --help
```

There are no external Go dependencies, only the standard library, so the build works offline once Go is installed.

The output is a single local file. This program does not upload, stream, or host videos, and it does not choose the minute for you — that part is still taste.

License: MIT. See [LICENSE](LICENSE).
