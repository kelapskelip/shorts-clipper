// Command shorts-clipper cuts a vertical 9:16 clip out of a longer
// video, for YouTube Shorts or TikTok.
//
// The picture is either kept whole over a blurred copy of itself
// (the default, so a landscape frame loses nothing and gains no
// black bars) or centre-cropped to fill the vertical frame. The
// audio is the original sound from that stretch of the input: a
// clip that promotes a full album should sound like the album.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type probe struct {
	duration float64
	width    int
	height   int
	fps      float64
	hasAudio bool
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	input := flag.String("input", "", "input video file (required)")
	output := flag.String("output", "", "output video file (required)")
	startText := flag.String("start", "0", "where the clip begins, in seconds or mm:ss")
	durationText := flag.String("duration", "60", "clip length in seconds, or mm:ss (max 180)")
	mode := flag.String("mode", "blur", "blur (whole picture over a blurred fill) or crop (centre-crop to fill)")
	width := flag.Int("width", 1080, "output width in pixels")
	height := flag.Int("height", 1920, "output height in pixels")
	title := flag.String("title", "", "optional text drawn near the top of the clip")
	overwrite := flag.Bool("overwrite", false, "overwrite the output file if it already exists")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: shorts-clipper --input INPUT.mp4 --output OUT.mp4 [flags]\n\n")
		fmt.Fprintf(os.Stderr, "Cuts a vertical 9:16 clip from a longer video, keeping the original audio.\n\nFlags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *input == "" || *output == "" {
		flag.Usage()
		return fmt.Errorf("--input and --output are both required")
	}
	if *mode != "blur" && *mode != "crop" {
		return fmt.Errorf("invalid --mode %q: use blur or crop", *mode)
	}
	start, err := parseTime(*startText)
	if err != nil {
		return fmt.Errorf("invalid --start %q: use seconds or mm:ss", *startText)
	}
	duration, err := parseTime(*durationText)
	if err != nil {
		return fmt.Errorf("invalid --duration %q: use seconds or mm:ss", *durationText)
	}
	if start < 0 {
		return fmt.Errorf("--start must not be negative")
	}
	if duration <= 0 {
		return fmt.Errorf("--duration must be greater than zero")
	}
	if duration > 180 {
		return fmt.Errorf("--duration must be at most 180 seconds, got %s", trimSeconds(duration))
	}
	if *width <= 0 || *height <= 0 {
		return fmt.Errorf("--width and --height must be greater than zero")
	}
	if *width%2 != 0 || *height%2 != 0 {
		return fmt.Errorf("--width and --height must be even, got %dx%d", *width, *height)
	}
	if math.Abs(float64(*width)/float64(*height)-9.0/16.0) > 0.01 {
		return fmt.Errorf("output size %dx%d is not 9:16; try 1080x1920 or 720x1280", *width, *height)
	}

	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			return fmt.Errorf("%s was not found on PATH; install FFmpeg first", tool)
		}
	}
	info, err := os.Stat(*input)
	if err != nil {
		return fmt.Errorf("input file not found: %s", *input)
	}
	if info.IsDir() {
		return fmt.Errorf("input is a directory, not a video file: %s", *input)
	}
	if _, err := os.Stat(*output); err == nil && !*overwrite {
		return fmt.Errorf("output already exists: %s (pass --overwrite to replace it)", *output)
	}

	in, err := probeFile(*input)
	if err != nil {
		return err
	}
	if start >= in.duration {
		return fmt.Errorf("--start %s is at or past the end of the input, which is %s long",
			trimSeconds(start), trimSeconds(in.duration))
	}
	// A clip that would run off the end is shortened to what is
	// left, and the shortening is said out loud rather than hidden.
	if start+duration > in.duration {
		duration = in.duration - start
		fmt.Printf("Note: only %s remains after --start, so the clip will be that long.\n", trimSeconds(duration))
	}
	if !in.hasAudio {
		fmt.Println("Warning: the input has no audio stream, so the clip will be silent.")
	}

	filter, cleanup, err := buildFilter(*mode, *width, *height, in.fps, *title)
	if err != nil {
		return err
	}
	defer cleanup()

	args := []string{"-hide_banner", "-loglevel", "error",
		"-ss", strconv.FormatFloat(start, 'f', 3, 64),
		"-i", *input,
		"-t", strconv.FormatFloat(duration, 'f', 3, 64),
		"-filter_complex", filter,
		"-map", "[v]",
	}
	if in.hasAudio {
		args = append(args, "-map", "0:a:0", "-c:a", "aac", "-b:a", "160k")
	}
	args = append(args,
		"-c:v", "libx264", "-crf", "21", "-preset", "medium",
		"-pix_fmt", "yuv420p", "-movflags", "+faststart",
	)
	if *overwrite {
		args = append(args, "-y")
	} else {
		args = append(args, "-n")
	}
	args = append(args, *output)

	fmt.Printf("Input:  %s (%dx%d, %s, %.1f MB)\n", *input, in.width, in.height,
		trimSeconds(in.duration), float64(info.Size())/(1024*1024))
	fmt.Printf("Clip:   %s from %s, %s mode, %dx%d\n",
		trimSeconds(duration), trimSeconds(start), *mode, *width, *height)

	cmd := exec.Command("ffmpeg", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg failed: %w", err)
	}

	out, err := probeFile(*output)
	if err != nil {
		return err
	}
	if out.width != *width || out.height != *height {
		return fmt.Errorf("output is %dx%d, expected %dx%d", out.width, out.height, *width, *height)
	}
	if math.Abs(out.duration-duration) > 0.5 {
		return fmt.Errorf("output is %s long, expected about %s",
			trimSeconds(out.duration), trimSeconds(duration))
	}
	outInfo, err := os.Stat(*output)
	if err != nil {
		return err
	}
	fmt.Printf("Output: %s (%dx%d, %s, %.1f MB)\n", *output, out.width, out.height,
		trimSeconds(out.duration), float64(outInfo.Size())/(1024*1024))
	return nil
}

// buildFilter returns the filter graph that turns the input picture
// into a vertical frame. The returned cleanup removes any temporary
// file the graph depends on, and must run after ffmpeg finishes.
func buildFilter(mode string, width, height int, fps float64, title string) (string, func(), error) {
	cleanup := func() {}
	var graph string
	if mode == "crop" {
		graph = fmt.Sprintf(
			"[0:v]scale=%d:%d:force_original_aspect_ratio=increase:flags=lanczos,"+
				"crop=%d:%d,setsar=1[vbase]",
			width, height, width, height)
	} else {
		// The background copy fills the whole frame and is blurred
		// and darkened a little, so the sharp foreground reads as
		// the picture and the fill reads as fill, not as a second
		// picture competing with it.
		graph = fmt.Sprintf(
			"[0:v]split=2[bgsrc][fgsrc];"+
				"[bgsrc]scale=%d:%d:force_original_aspect_ratio=increase,"+
				"crop=%d:%d,gblur=sigma=40,eq=brightness=-0.08[bg];"+
				"[fgsrc]scale=%d:%d:force_original_aspect_ratio=decrease:"+
				"force_divisible_by=2:flags=lanczos,setsar=1[fg];"+
				"[bg][fg]overlay=(W-w)/2:(H-h)/2,setsar=1[vbase]",
			width, height, width, height, width, height)
	}

	// Shorts and TikTok both accept 60 fps, but a slow-motion promo
	// gains nothing from it and the file only grows. Cap at 30.
	if fps > 30 {
		graph += ";[vbase]fps=30[vfps]"
	} else {
		graph += ";[vbase]null[vfps]"
	}

	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		graph += ";[vfps]format=yuv420p[v]"
		return graph, cleanup, nil
	}

	font := findFont()
	if font == "" {
		// The clip matters more than the caption. Render without
		// the title and say so, instead of failing the whole run
		// over a missing font.
		fmt.Println("Warning: no usable font was found, so the clip will have no title.")
		graph += ";[vfps]format=yuv420p[v]"
		return graph, cleanup, nil
	}

	// The title goes through a file rather than the filter string,
	// so apostrophes and colons in it need no escaping and cannot
	// break the graph. Percent signs still need expansion=none
	// below: without it drawtext treats "%" as the start of a
	// %{...} expansion and silently drops the whole title.
	tmp, err := os.CreateTemp("", "shorts-clipper-title-*.txt")
	if err != nil {
		return "", cleanup, err
	}
	cleanup = func() { os.Remove(tmp.Name()) }
	if _, err := tmp.WriteString(title); err != nil {
		tmp.Close()
		cleanup()
		return "", func() {}, err
	}
	tmp.Close()

	fontSize := fitTitleFontSize(width, title)
	graph += fmt.Sprintf(
		";[vfps]drawtext=fontfile='%s':textfile='%s':expansion=none:fontsize=%d:"+
			"fontcolor=white:x=(w-text_w)/2:y=h*0.08:"+
			"box=1:boxcolor=black@0.45:boxborderw=%d:"+
			"shadowcolor=black@0.6:shadowx=2:shadowy=2,format=yuv420p[v]",
		escapeFilterPath(font), escapeFilterPath(tmp.Name()), fontSize, fontSize/3)
	return graph, cleanup, nil
}

// fitTitleFontSize picks the title size: width/18 for a short
// title, shrunk for a long one so the whole line fits inside the
// frame with its box. A fixed size clipped long titles at both
// edges. The width estimate is deliberately generous for a bold
// sans (wide capitals cost more than narrow ones), because a
// title a touch smaller than it could be beats one cut off.
func fitTitleFontSize(width int, title string) int {
	fontSize := width / 18
	// Leave room for the box border and a margin at each edge.
	maxTextWidth := float64(width) * 0.82
	ems := 0.0
	for _, r := range title {
		switch {
		case r == ' ':
			ems += 0.32
		case strings.ContainsRune("ILJilj.,'!|:;", r):
			ems += 0.35
		case r == 'M' || r == 'W' || r == 'm' || r == 'w':
			ems += 0.95
		case r >= '0' && r <= '9':
			ems += 0.62
		case r >= 'A' && r <= 'Z':
			ems += 0.70
		default:
			ems += 0.58
		}
	}
	if ems > 0 {
		if fit := int(maxTextWidth / ems); fit < fontSize {
			fontSize = fit
		}
	}
	if fontSize < 18 {
		fontSize = 18
	}
	return fontSize
}

// findFont looks for a bold sans font in the places each operating
// system keeps them. An empty result means the title is skipped.
func findFont() string {
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		candidates = []string{
			`C:\Windows\Fonts\arialbd.ttf`,
			`C:\Windows\Fonts\segoeuib.ttf`,
			`C:\Windows\Fonts\arial.ttf`,
		}
	case "darwin":
		candidates = []string{
			"/System/Library/Fonts/Supplemental/Arial Bold.ttf",
			"/Library/Fonts/Arial Bold.ttf",
			"/System/Library/Fonts/Helvetica.ttc",
		}
	default:
		candidates = []string{
			"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
			"/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf",
			"/usr/share/fonts/truetype/noto/NotoSans-Bold.ttf",
			"/usr/share/fonts/TTF/DejaVuSans-Bold.ttf",
		}
	}
	for _, path := range candidates {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

// escapeFilterPath makes a file path safe inside a filter argument:
// backslashes become forward slashes (which Windows accepts), and
// the colon in a drive letter and any apostrophe are escaped.
func escapeFilterPath(path string) string {
	path = filepath.ToSlash(path)
	path = strings.ReplaceAll(path, ":", `\:`)
	path = strings.ReplaceAll(path, "'", `\'`)
	return path
}

// parseTime accepts plain seconds ("90", "12.5") and clock forms
// ("1:30", "0:01:30"), because a start point in a long video is
// usually read off a player as mm:ss.
func parseTime(text string) (float64, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, fmt.Errorf("empty time")
	}
	parts := strings.Split(text, ":")
	if len(parts) > 3 {
		return 0, fmt.Errorf("too many parts")
	}
	total := 0.0
	for _, part := range parts {
		value, err := strconv.ParseFloat(part, 64)
		if err != nil || value < 0 {
			return 0, fmt.Errorf("not a number: %q", part)
		}
		total = total*60 + value
	}
	return total, nil
}

func trimSeconds(seconds float64) string {
	if seconds == math.Trunc(seconds) {
		return fmt.Sprintf("%.0fs", seconds)
	}
	return fmt.Sprintf("%.1fs", seconds)
}

func probeFile(path string) (probe, error) {
	out, err := exec.Command("ffprobe",
		"-v", "error",
		"-show_entries", "stream=codec_type,width,height,r_frame_rate",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1",
		path,
	).Output()
	if err != nil {
		return probe{}, fmt.Errorf("could not read %s with ffprobe: %w", path, err)
	}
	var result probe
	codecType := ""
	for _, line := range strings.Split(string(out), "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if !found {
			continue
		}
		switch key {
		case "codec_type":
			codecType = value
			if value == "audio" {
				result.hasAudio = true
			}
		case "width":
			if codecType == "video" {
				result.width, _ = strconv.Atoi(value)
			}
		case "height":
			if codecType == "video" {
				result.height, _ = strconv.Atoi(value)
			}
		case "r_frame_rate":
			if codecType == "video" {
				num, den, ok := strings.Cut(value, "/")
				if ok {
					n, _ := strconv.ParseFloat(num, 64)
					d, _ := strconv.ParseFloat(den, 64)
					if d != 0 {
						result.fps = n / d
					}
				}
			}
		case "duration":
			result.duration, _ = strconv.ParseFloat(value, 64)
		}
	}
	if result.width == 0 || result.height == 0 {
		return probe{}, fmt.Errorf("no video stream found in %s", path)
	}
	if result.duration <= 0 {
		return probe{}, fmt.Errorf("could not determine the duration of %s", path)
	}
	return result, nil
}
