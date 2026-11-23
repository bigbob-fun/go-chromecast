package cmd

import (
	"fmt"
	"os"
	"strconv"

	"github.com/spf13/cobra"
	"github.com/vishen/go-chromecast/application"
)

// listSubtitles prints the subtitle tracks of a local media file.
func listSubtitles(filename string) {
	tracks, err := application.ListSubtitleTracks(filename)
	if err != nil {
		exit("unable to list subtitles: %v", err)
	}
	if len(tracks) == 0 {
		fmt.Println("no subtitle track")
		return
	}
	for _, t := range tracks {
		usable := "text  "
		if !t.Text() {
			usable = "bitmap (not usable: needs re-encoding)"
		}
		flags := ""
		if t.Forced {
			flags += " forced"
		}
		if t.Default {
			flags += " default"
		}
		fmt.Printf("%3d  %-4s %-20s %-8s %s%s\n", t.Index, t.Language, t.Codec, usable, t.Title, flags)
	}
}

var subtitlesCmd = &cobra.Command{
	Use:   "subtitles [track_id|off]",
	Short: "List or switch the subtitles of the media playing on the chromecast",
	Long: `Without argument, list the text subtitle tracks loaded with the media
playing (load --subtitle-track / --subtitles), the active one is marked
with '*'. With a track id, show that track; with "off", hide subtitles.`,
	Run: func(cmd *cobra.Command, args []string) {
		app, err := castApplication(cmd, args)
		if err != nil {
			exit("unable to get cast application: %v", err)
		}
		if len(args) == 0 {
			_, media, _ := app.Status()
			if media == nil {
				exit("no media is playing")
			}
			active := map[int]bool{}
			for _, id := range media.ActiveTrackIds {
				active[id] = true
			}
			n := 0
			for _, t := range media.Media.Tracks {
				if t.Type != "TEXT" {
					continue
				}
				mark := " "
				if active[t.TrackId] {
					mark = "*"
				}
				fmt.Printf("%s %3d  %-3s %s\n", mark, t.TrackId, t.Language, t.Name)
				n++
			}
			if n == 0 {
				fmt.Fprintln(os.Stderr, "no subtitle track loaded with this media (use load --subtitle-track or --subtitles)")
			}
			return
		}
		id := -1
		if args[0] != "off" {
			if id, err = strconv.Atoi(args[0]); err != nil {
				exit("argument must be a track id or \"off\"")
			}
		}
		if err := app.SetSubtitleTrack(id); err != nil {
			exit("unable to change subtitles: %v", err)
		}
	},
}

func init() {
	rootCmd.AddCommand(subtitlesCmd)
}
