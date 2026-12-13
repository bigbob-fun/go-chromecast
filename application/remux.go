package application

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pkg/errors"
)

// Remuxing: a live transcoded stream cannot be seeked (the receiver only gets
// a growing fragmented MP4 with no duration, and every new request restarts
// ffmpeg from the beginning). When the video is already H.264, copying the
// streams into a regular MP4 file only takes the time to copy the file
// (seconds), and that file is then served with HTTP ranges: seeking from the
// remote or with `seek-to` works natively and the duration is known.

const remuxPrefix = "remux-"

var (
	remuxMu    sync.Mutex
	remuxFiles []string
	remuxOnce  sync.Once
)

// remuxAudioArgs picks the audio stream and how to write it: copied when the
// receiver can decode it (AAC up to 2 channels, AC-3, E-AC-3, MP3),
// re-encoded to stereo AAC otherwise (slow: the whole track is encoded).
func remuxAudioArgs(streams []probeStream) (args []string, encode bool) {
	first := -1
	for _, s := range streams {
		if s.CodecType != "audio" {
			continue
		}
		if s.CodecName == "aac" && s.Channels > 0 && s.Channels <= 2 {
			return []string{"-map", fmt.Sprintf("0:%d", s.Index), "-c:a", "copy"}, false
		}
		if first < 0 {
			first = s.Index
		}
	}
	if first < 0 {
		return nil, false
	}
	for _, s := range streams {
		if s.Index == first {
			switch s.CodecName {
			case "ac3", "eac3", "mp3":
				return []string{"-map", fmt.Sprintf("0:%d", first), "-c:a", "copy"}, false
			}
		}
	}
	return []string{"-map", fmt.Sprintf("0:%d", first), "-c:a", "aac", "-ac", "2"}, true
}

// remuxToMP4 copies the H.264 video and a playable audio track of filename
// into a temporary MP4 file in the user cache directory, removed when
// go-chromecast exits. It returns an error when the video is not H.264.
func (a *Application) remuxToMP4(filename string) (string, error) {
	streams := probeStreams(filename)
	h264 := false
	for _, s := range streams {
		if s.CodecType == "video" && s.CodecName == "h264" {
			h264 = true
			break
		}
	}
	if !h264 {
		return "", fmt.Errorf("video is not H.264")
	}
	audio, encode := remuxAudioArgs(streams)

	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cache, "go-chromecast")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	purgeStaleRemux(dir)
	f, err := os.CreateTemp(dir, remuxPrefix+"*.mp4")
	if err != nil {
		return "", err
	}
	out := f.Name()
	f.Close()
	registerRemux(out)

	if encode {
		fmt.Fprintln(os.Stderr, "Copying to MP4 for seeking, the audio has to be re-encoded: this can take a few minutes...")
	} else {
		fmt.Fprintln(os.Stderr, "Copying to MP4 for seeking (no re-encoding, a few seconds)...")
	}
	args := []string{"-v", "error", "-nostdin", "-y", "-i", filename, "-map", "0:v:0", "-c:v", "copy"}
	args = append(args, audio...)
	args = append(args, "-sn", "-dn", "-map_chapters", "-1", "-f", "mp4", out)
	t0 := time.Now()
	if msg, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		RemoveRemuxFiles()
		return "", errors.Wrapf(err, "ffmpeg remux failed: %s", strings.TrimSpace(string(msg)))
	}
	a.log("remuxed %s to %s in %s", filename, out, time.Since(t0).Round(time.Millisecond))
	return out, nil
}

func registerRemux(path string) {
	remuxMu.Lock()
	remuxFiles = append(remuxFiles, path)
	remuxMu.Unlock()
	remuxOnce.Do(func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		go func() {
			s := <-c
			RemoveRemuxFiles()
			if sig, ok := s.(syscall.Signal); ok {
				os.Exit(128 + int(sig))
			}
			os.Exit(1)
		}()
	})
}

// RemoveRemuxFiles deletes the temporary MP4 files made by this process.
func RemoveRemuxFiles() {
	remuxMu.Lock()
	defer remuxMu.Unlock()
	for _, p := range remuxFiles {
		os.Remove(p)
	}
	remuxFiles = nil
}

// purgeStaleRemux removes leftovers of killed processes (older than a day).
func purgeStaleRemux(dir string) {
	old, _ := filepath.Glob(filepath.Join(dir, remuxPrefix+"*.mp4"))
	for _, p := range old {
		if st, err := os.Stat(p); err == nil && time.Since(st.ModTime()) > 24*time.Hour {
			os.Remove(p)
		}
	}
}

// SetLiveTranscode disables the MP4 copy: files the receiver cannot play are
// transcoded on the fly instead (starts at once, but seeking is impossible).
func (a *Application) SetLiveTranscode(live bool) {
	a.liveTranscode = live
}
