package application

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pkg/errors"
	"github.com/vishen/go-chromecast/cast"
)

// External subtitle files get track ids from this offset, embedded tracks
// keep their ffprobe stream index as track id, so the same number is shown
// by --list-subtitles, `go-chromecast subtitles` and accepted everywhere.
const externalSubtitleTrackBase = 100

// SubtitleTrack is a subtitle stream found in a media file.
type SubtitleTrack struct {
	Index    int
	Codec    string
	Language string
	Title    string
	Forced   bool
	Default  bool
}

// Text reports whether the Default Media Receiver can show the track once
// converted to WebVTT. Bitmap subtitles (PGS, VobSub, DVB) cannot be
// converted without OCR; they could only be burnt into the video.
func (s SubtitleTrack) Text() bool {
	switch s.Codec {
	case "subrip", "srt", "ass", "ssa", "webvtt", "mov_text", "text", "microdvd", "subviewer", "jacosub", "sami", "realtext", "stl", "mpl2", "vplayer", "pjs":
		return true
	}
	return false
}

// ListSubtitleTracks returns the subtitle streams of a media file (ffprobe).
func ListSubtitleTracks(filename string) ([]SubtitleTrack, error) {
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "s",
		"-show_entries", "stream=index,codec_name:stream_tags=language,title:stream_disposition=forced,default",
		"-of", "json", filename).Output()
	if err != nil {
		return nil, errors.Wrap(err, "ffprobe failed (is ffmpeg installed?)")
	}
	var res struct {
		Streams []struct {
			Index       int            `json:"index"`
			CodecName   string         `json:"codec_name"`
			Tags        map[string]any `json:"tags"`
			Disposition map[string]int `json:"disposition"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, err
	}
	tracks := make([]SubtitleTrack, 0, len(res.Streams))
	for _, s := range res.Streams {
		t := SubtitleTrack{Index: s.Index, Codec: s.CodecName}
		if v, ok := s.Tags["language"].(string); ok {
			t.Language = v
		}
		if v, ok := s.Tags["title"].(string); ok {
			t.Title = v
		}
		t.Forced = s.Disposition["forced"] == 1
		t.Default = s.Disposition["default"] == 1
		tracks = append(tracks, t)
	}
	return tracks, nil
}

// ISO 639-2 (as found in Matroska) → BCP-47 for the receiver, and aliases
// accepted on the command line.
var langAliases = map[string][]string{
	"fr": {"fre", "fra", "fr"}, "en": {"eng", "en"}, "de": {"ger", "deu", "de"},
	"es": {"spa", "es"}, "it": {"ita", "it"}, "pt": {"por", "pt"}, "nl": {"dut", "nld", "nl"},
	"ja": {"jpn", "ja"}, "zh": {"chi", "zho", "zh"}, "ru": {"rus", "ru"}, "ar": {"ara", "ar"},
	"pl": {"pol", "pl"}, "sv": {"swe", "sv"}, "da": {"dan", "da"}, "no": {"nor", "nob", "no"},
	"fi": {"fin", "fi"}, "el": {"gre", "ell", "el"}, "tr": {"tur", "tr"}, "ko": {"kor", "ko"},
}

func bcp47(lang string) string {
	l := strings.ToLower(lang)
	for k, v := range langAliases {
		for _, a := range v {
			if a == l {
				return k
			}
		}
	}
	return l
}

func sameLanguage(a, b string) bool {
	return a != "" && b != "" && bcp47(a) == bcp47(b)
}

type subtitleData struct {
	track cast.MediaTrack
	vtt   []byte
	info  SubtitleTrack
}

// SetSubtitles asks the next Load to side-load text subtitles.
// selection: "" (default: first external file, else none active),
// "off", a track id, or a language ("fr", "fre", "en"...).
// files: external subtitle files (.srt, .ass, .vtt...).
func (a *Application) SetSubtitles(selection string, files []string) {
	a.subtitleSelection = selection
	a.subtitleFiles = files
	a.subtitlesWanted = selection != "" || len(files) > 0
}

// prepareSubtitles converts the requested subtitles to WebVTT, keeps them in
// memory to be served by the streaming server, and returns the tracks to put
// in the LOAD request and the active track ids.
func (a *Application) prepareSubtitles(mediaFile string, localMedia bool) ([]cast.MediaTrack, []int, error) {
	if !a.subtitlesWanted {
		return nil, nil, nil
	}
	if err := a.startStreamingServer(); err != nil {
		return nil, nil, err
	}
	localIP, err := a.getLocalIP()
	if err != nil {
		return nil, nil, err
	}

	var subs []subtitleData

	// Embedded text tracks: one ffmpeg pass extracts all of them.
	// (only when a track or language was asked: with just --subtitles <file>
	// there is no need to read the whole media file)
	if localMedia && a.subtitleSelection != "" {
		all, err := ListSubtitleTracks(mediaFile)
		if err != nil {
			return nil, nil, err
		}
		var text []SubtitleTrack
		for _, t := range all {
			if t.Text() {
				text = append(text, t)
			} else {
				a.log("skipping bitmap subtitle track %d (%s): cannot be shown without re-encoding the video", t.Index, t.Codec)
			}
		}
		if len(text) > 0 {
			fmt.Fprintf(os.Stderr, "Extracting %d text subtitle track(s), this reads the whole file...\n", len(text))
			dir, err := os.MkdirTemp("", "go-chromecast-subs-")
			if err != nil {
				return nil, nil, err
			}
			defer os.RemoveAll(dir)
			args := []string{"-v", "error", "-nostdin", "-i", mediaFile}
			for _, t := range text {
				args = append(args, "-map", fmt.Sprintf("0:%d", t.Index), "-f", "webvtt", filepath.Join(dir, strconv.Itoa(t.Index)+".vtt"))
			}
			if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
				return nil, nil, errors.Wrapf(err, "ffmpeg subtitle extraction failed: %s", strings.TrimSpace(string(out)))
			}
			for _, t := range text {
				vtt, err := os.ReadFile(filepath.Join(dir, strconv.Itoa(t.Index)+".vtt"))
				if err != nil {
					return nil, nil, err
				}
				name := t.Title
				if name == "" {
					name = t.Language
				}
				if name == "" {
					name = fmt.Sprintf("Track %d", t.Index)
				}
				subs = append(subs, subtitleData{
					vtt:  vtt,
					info: t,
					track: cast.MediaTrack{
						TrackId: t.Index, Type: "TEXT", TrackContentType: "text/vtt",
						Subtype: "SUBTITLES", Name: name, Language: bcp47(t.Language),
					},
				})
			}
		}
	}

	// External files.
	for i, f := range a.subtitleFiles {
		vtt, err := convertSubtitleFile(f)
		if err != nil {
			return nil, nil, errors.Wrapf(err, "unable to convert subtitle file %s", f)
		}
		id := externalSubtitleTrackBase + i
		subs = append(subs, subtitleData{
			vtt:  vtt,
			info: SubtitleTrack{Index: id, Codec: "file", Title: filepath.Base(f)},
			track: cast.MediaTrack{
				TrackId: id, Type: "TEXT", TrackContentType: "text/vtt",
				Subtype: "SUBTITLES", Name: filepath.Base(f),
			},
		})
	}

	a.subtitleVTT = map[int][]byte{}
	tracks := make([]cast.MediaTrack, 0, len(subs))
	for _, s := range subs {
		s.track.TrackContentId = fmt.Sprintf("http://%s:%d/subtitles/%d.vtt", localIP, a.serverPort, s.track.TrackId)
		a.subtitleVTT[s.track.TrackId] = positionCues(s.vtt, a.subtitleLine)
		tracks = append(tracks, s.track)
	}

	active, err := selectSubtitle(a.subtitleSelection, subs, len(a.subtitleFiles) > 0)
	if err != nil {
		return nil, nil, err
	}
	return tracks, active, nil
}

func selectSubtitle(sel string, subs []subtitleData, haveFiles bool) ([]int, error) {
	if sel == "off" || len(subs) == 0 {
		return nil, nil
	}
	if sel == "" {
		if haveFiles {
			return []int{externalSubtitleTrackBase}, nil
		}
		return nil, nil
	}
	if id, err := strconv.Atoi(sel); err == nil {
		for _, s := range subs {
			if s.track.TrackId == id {
				return []int{id}, nil
			}
		}
		return nil, fmt.Errorf("no text subtitle track %d (bitmap tracks such as PGS cannot be used, see --list-subtitles)", id)
	}
	// Language: prefer a non-forced, non-SDH track ("Complet"), else the first.
	var cands []subtitleData
	for _, s := range subs {
		if sameLanguage(s.info.Language, sel) {
			cands = append(cands, s)
		}
	}
	if len(cands) == 0 {
		return nil, fmt.Errorf("no text subtitle track in language %q", sel)
	}
	sort.SliceStable(cands, func(i, j int) bool { return subtitleRank(cands[i].info) < subtitleRank(cands[j].info) })
	return []int{cands[0].track.TrackId}, nil
}

func subtitleRank(t SubtitleTrack) int {
	r := 0
	title := strings.ToLower(t.Title)
	if strings.Contains(title, "sdh") || strings.Contains(title, "malentendant") || strings.Contains(title, "hearing") {
		r += 2
	}
	if strings.Contains(title, "forc") {
		r++
	}
	return r
}

// convertSubtitleFile converts any subtitle file ffmpeg can read to WebVTT,
// guessing CP1252 for files that are not valid UTF-8 (common for .srt).
func convertSubtitleFile(f string) ([]byte, error) {
	raw, err := os.ReadFile(f)
	if err != nil {
		return nil, err
	}
	args := []string{"-v", "error", "-nostdin"}
	if !utf8.Valid(raw) {
		args = append(args, "-sub_charenc", "CP1252")
	}
	args = append(args, "-i", f, "-f", "webvtt", "pipe:1")
	out, err := exec.Command("ffmpeg", args...).Output()
	if err != nil {
		return nil, errors.Wrap(err, "ffmpeg conversion to WebVTT failed")
	}
	return out, nil
}

// serveSubtitles serves the converted WebVTT tracks. The receiver fetches
// text tracks with CORS, hence the headers.
func (a *Application) serveSubtitles(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "*")
	if r.Method == http.MethodOptions {
		return
	}
	idStr := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/subtitles/"), ".vtt")
	id, err := strconv.Atoi(idStr)
	vtt, ok := a.subtitleVTT[id]
	if err != nil || !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Write(vtt)
}

// SetSubtitleTrack changes the active subtitle of the current media
// (trackId < 0 disables subtitles).
func (a *Application) SetSubtitleTrack(trackId int) error {
	if a.media == nil {
		return fmt.Errorf("no media is playing")
	}
	ids := []int{}
	if trackId >= 0 {
		found := false
		for _, t := range a.media.Media.Tracks {
			if t.TrackId == trackId && t.Type == "TEXT" {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("the current media has no text track %d", trackId)
		}
		ids = []int{trackId}
	}
	return a.sendMediaRecv(&cast.EditTracksInfo{
		PayloadHeader:  cast.EditTracksHeader,
		MediaSessionId: a.media.MediaSessionId,
		ActiveTrackIds: ids,
	})
}

// SetSubtitleStyle sets how the receiver draws subtitles. Without it the
// Default Media Receiver uses its accessibility default: white text on a
// semi-opaque black box. box=false gives the usual "film" look (white text,
// black outline, no background) like mpv/libass renders most files.
func (a *Application) SetSubtitleStyle(box bool, scale float32) {
	s := &cast.TextTrackStyle{
		ForegroundColor:   "#FFFFFFFF",
		FontGenericFamily: "SANS_SERIF",
		FontScale:         scale,
		WindowType:        "NONE",
		WindowColor:       "#00000000",
	}
	if box {
		s.BackgroundColor = "#000000BF"
		s.EdgeType = "NONE"
	} else {
		s.BackgroundColor = "#00000000"
		s.EdgeType = "OUTLINE"
		s.EdgeColor = "#000000FF"
	}
	a.subtitleStyle = s
}

func (a *Application) textTrackStyle(tracks []cast.MediaTrack) *cast.TextTrackStyle {
	if len(tracks) == 0 {
		return nil
	}
	if a.subtitleStyle == nil {
		a.SetSubtitleStyle(false, 1.0)
	}
	return a.subtitleStyle
}

// SetSubtitleLine places every cue at percent% of the video height
// (0 = receiver default; 100 = at the bottom). By default the receiver keeps
// a margin that lifts subtitles well above the bottom edge, where they hide
// on-screen captions (names, titles) burnt into the picture.
func (a *Application) SetSubtitleLine(percent int) {
	a.subtitleLine = percent
}

// positionCues adds/replaces the WebVTT "line" cue setting on each timing line.
func positionCues(vtt []byte, percent int) []byte {
	if percent <= 0 || percent > 100 {
		return vtt
	}
	// Plain "line:N%" (start alignment): the TV's Chromium rejects the
	// ",end" line alignment, and it pushes a box overflowing the picture back
	// inside, so 100 puts the bottom of the subtitles at the bottom of the
	// picture whatever the number of lines.
	setting := fmt.Sprintf("line:%d%%", percent)
	lines := strings.Split(string(vtt), "\n")
	for i, l := range lines {
		if !strings.Contains(l, "-->") {
			continue
		}
		fields := strings.Fields(l)
		if len(fields) < 3 {
			continue
		}
		out := fields[:3]
		for _, f := range fields[3:] {
			if !strings.HasPrefix(f, "line:") {
				out = append(out, f)
			}
		}
		lines[i] = strings.Join(append(out, setting), " ")
	}
	return []byte(strings.Join(lines, "\n"))
}
