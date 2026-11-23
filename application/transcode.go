package application

import (
	"encoding/json"
	"fmt"
	"os/exec"
)

type probeStream struct {
	Index     int    `json:"index"`
	CodecType string `json:"codec_type"`
	CodecName string `json:"codec_name"`
	Channels  int    `json:"channels"`
}

// probeStreams lists the streams of a media file with ffprobe.
func probeStreams(filename string) []probeStream {
	out, err := exec.Command("ffprobe", "-v", "error",
		"-show_entries", "stream=index,codec_type,codec_name,channels",
		"-of", "json", filename).Output()
	if err != nil {
		return nil
	}
	var res struct {
		Streams []probeStream `json:"streams"`
	}
	if json.Unmarshal(out, &res) != nil {
		return nil
	}
	return res.Streams
}

// transcodeArgs builds the ffmpeg command line used to stream a file that
// the Chromecast cannot read as is. Streams already supported by the Default
// Media Receiver (H.264 video, AAC audio with at most 2 channels) are copied
// instead of re-encoded: this avoids burning the CPU and works with ffmpeg
// builds that have no H.264 encoder (e.g. Sailfish OS). Subtitles are dropped.
func transcodeArgs(filename string) []string {
	streams := probeStreams(filename)

	videoCopy := false
	audioIdx := -1
	for _, s := range streams {
		if s.CodecType == "video" && s.CodecName == "h264" && !videoCopy {
			videoCopy = true
		}
		if s.CodecType == "audio" && s.CodecName == "aac" && s.Channels > 0 && s.Channels <= 2 && audioIdx < 0 {
			audioIdx = s.Index
		}
	}

	args := []string{
		"-re", // send at 1x playback speed, to not burn the CPU
		"-i", filename,
		"-map", "0:v:0",
	}
	if videoCopy {
		args = append(args, "-c:v", "copy")
	} else {
		args = append(args, "-c:v", "h264")
	}
	if audioIdx >= 0 {
		args = append(args, "-map", fmt.Sprintf("0:%d", audioIdx), "-c:a", "copy")
	} else {
		// chromecasts don't support more than two audio channels
		args = append(args, "-map", "0:a:0?", "-c:a", "aac", "-ac", "2")
	}
	return append(args,
		"-sn",
		"-f", "mp4",
		"-movflags", "frag_keyframe+empty_moov+default_base_moof",
		"-strict", "-experimental",
		"pipe:1",
	)
}
