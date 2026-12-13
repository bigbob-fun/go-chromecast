// Copyright © 2018 Jonathan Pentecost <pentecostjonathan@gmail.com>
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cmd

import (
	"github.com/vishen/go-chromecast/ui"

	"github.com/spf13/cobra"
)

// loadCmd represents the load command
var loadCmd = &cobra.Command{
	Use:   "load <filename_or_url>",
	Short: "Load and play media on the chromecast",
	Long: `Load and play media files on the chromecast, this will
start a HTTP server locally and will stream the media file to the
chromecast if it is a local file, otherwise it will load the url.

If the media file is an unplayable media type by the chromecast, this
will attempt to transcode the media file to mp4 using ffmpeg. This requires
that ffmpeg is installed.`,
	Run: func(cmd *cobra.Command, args []string) {
		if len(args) != 1 {
			exit("requires exactly one argument, should be the media file to load")
		}
		if list, _ := cmd.Flags().GetBool("list-subtitles"); list {
			listSubtitles(args[0])
			return
		}
		app, err := castApplication(cmd, args)
		if err != nil {
			exit("unable to get cast application: %v", err)
		}

		contentType, _ := cmd.Flags().GetString("content-type")
		transcode, _ := cmd.Flags().GetBool("transcode")
		detach, _ := cmd.Flags().GetBool("detach")
		startTime, _ := cmd.Flags().GetInt("start-time")
		subFiles, _ := cmd.Flags().GetStringSlice("subtitles")
		subTrack, _ := cmd.Flags().GetString("subtitle-track")
		app.SetSubtitles(subTrack, subFiles)
		subBox, _ := cmd.Flags().GetBool("subtitle-box")
		subScale, _ := cmd.Flags().GetFloat32("subtitle-scale")
		app.SetSubtitleStyle(subBox, subScale)
		subLine, _ := cmd.Flags().GetInt("subtitle-line")
		app.SetSubtitleLine(subLine)
		liveTranscode, _ := cmd.Flags().GetBool("live-transcode")
		app.SetLiveTranscode(liveTranscode)

		// Optionally run a UI when playing this media:
		runWithUI, _ := cmd.Flags().GetBool("with-ui")
		if runWithUI {
			go func() {
				if err := app.Load(args[0], startTime, contentType, transcode, detach, false); err != nil {
					exit("unable to load media: %v", err)
				}
			}()

			ccui, err := ui.NewUserInterface(app)
			if err != nil {
				exit("unable to prepare a new user-interface: %v", err)
			}
			if err := ccui.Run(); err != nil {
				exit("unable to run ui: %v", err)
			}
			return
		}

		// Otherwise just run in CLI mode:
		if err := app.Load(args[0], startTime, contentType, transcode, detach, false); err != nil {
			exit("unable to load media: %v", err)
		}
	},
}

func init() {
	rootCmd.AddCommand(loadCmd)
	loadCmd.Flags().Bool("transcode", true, "transcode the media to mp4 if media type is unrecognised")
	loadCmd.Flags().Bool("detach", false, "detach from waiting until media finished. Only works with url loaded external media")
	loadCmd.Flags().StringP("content-type", "c", "", "content-type to serve the media file as")
	loadCmd.Flags().Int("start-time", 0, "start time to play media, in seconds")
	loadCmd.Flags().StringSlice("subtitles", nil, "external subtitle file(s) to side-load (.srt, .ass, .vtt...); the first one is shown unless --subtitle-track says otherwise")
	loadCmd.Flags().String("subtitle-track", "", "text subtitle to show: track id (see --list-subtitles), language (fr, en...) or \"off\"; all text tracks of the file are loaded so you can switch with `go-chromecast subtitles`")
	loadCmd.Flags().Bool("subtitle-box", false, "draw subtitles on a black box (receiver default) instead of white text with a black outline")
	loadCmd.Flags().Float32("subtitle-scale", 1.0, "subtitle font size factor (1.0 = receiver default; 1.35 ≈ mpv/libass size)")
	loadCmd.Flags().Int("subtitle-line", 100, "vertical position of the subtitles in % of the picture height (100 = at the bottom, clear of on-screen captions; 0 = receiver default, which sits higher)")
	loadCmd.Flags().Bool("list-subtitles", false, "list the subtitle tracks of the media file and exit")
	loadCmd.Flags().Bool("live-transcode", false, "stream files the device cannot play through a live ffmpeg pipe (starts at once, but no seeking) instead of first copying them to a temporary MP4 file (a few seconds when the video is H.264)")
}
