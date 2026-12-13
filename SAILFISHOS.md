# go-chromecast for Sailfish OS

This branch (`sailfishos`) packages [vishen/go-chromecast](https://github.com/vishen/go-chromecast) v0.3.4 as an RPM for Sailfish OS (aarch64), with a few patches for playing local videos from a phone. The upstream README is unchanged: see [README.md](README.md) for the general usage.

Tested only on the Jolla Phone (2026), Sailfish OS 5.2.0.22, casting to a Sony Android TV with Chromecast built-in.

## Changes from upstream v0.3.4

| Commit subject | What it does |
|---|---|
| go.mod: go 1.23.0 directive | builds with Go 1.23.x without downloading a newer toolchain |
| transcode: copy H.264 video / stereo AAC audio | the Sailfish ffmpeg has no H.264 encoder: streams the receiver can play are copied, not re-encoded |
| transcode: no -re when copying video, 1 s MP4 fragments | fixes regular stalls of live streams |
| Side-loaded text subtitles (WebVTT tracks) | `load --subtitle-track <id\|lang\|off>`, `--subtitles file.srt`, `--list-subtitles`, new command `subtitles [id\|off]` to switch during playback |
| Subtitles: film-like style | white text with a black outline instead of the receiver's black box (`--subtitle-box` to get the box back, `--subtitle-scale`) |
| Subtitles: placed at the bottom of the picture | the receiver's default position hides captions burnt into the video (`--subtitle-line`, 0 = receiver default) |
| Seekable playback: copy to a temporary MP4 | files needing transcoding whose video is H.264 are first copied (no re-encoding, seconds) to `~/.cache/go-chromecast/remux-*.mp4`, served with HTTP ranges: seeking from the TV remote, `--start-time` and the duration work. Removed at the end of playback or on Ctrl+C; `--live-transcode` keeps the old live pipe |

Audio: AAC up to 2 channels, AC-3, E-AC-3 and MP3 are copied, anything else is encoded to stereo AAC (slow, the whole track is encoded). AC-3 5.1 plays on Android TVs; older Chromecast dongles may not decode it: use `--live-transcode` there. Bitmap subtitles (PGS, VobSub) are not supported, they would require re-encoding the video.

## Install on the phone

Download the RPM from the [Releases](../../releases) page, then in a terminal on the phone:

```
devel-su pkcon install ffmpeg-tools
devel-su pkcon install-local ./go-chromecast-*.aarch64.rpm
```

`ffmpeg-tools` (ffmpeg and ffprobe, Jolla repository) is needed for MKV files and subtitles.

The TV reads the file from a small HTTP server on the phone (random TCP port): the firewall must let the TV connect to the phone.

## Usage

```
go-chromecast ls
go-chromecast -n "Living room TV" load ~/Videos/film.mkv --list-subtitles
go-chromecast -n "Living room TV" load ~/Videos/film.mkv --subtitle-track en
go-chromecast -n "Living room TV" load ~/Videos/film.mkv --subtitles ~/Videos/film.srt --start-time 1800
go-chromecast -n "Living room TV" subtitles          # list, * = active
go-chromecast -n "Living room TV" subtitles off
```

`-a <host name or address>` can be used instead of `-n <device name>`.

## Build the RPM (on a Linux PC, Go >= 1.23, rpmbuild)

```
git clone -b sailfishos https://github.com/bigbob-fun/go-chromecast && cd go-chromecast
go mod vendor
mkdir -p rpm/SOURCES
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -mod=vendor -trimpath -ldflags "-s -w" -o rpm/SOURCES/go-chromecast .
cp LICENSE README.md rpm/SOURCES/
cp vendor/google.golang.org/grpc/NOTICE.txt rpm/SOURCES/NOTICE.grpc.txt
cp vendor/gopkg.in/yaml.v3/NOTICE rpm/SOURCES/NOTICE.yaml.v3
rpmbuild --define "_topdir ${PWD}/rpm" --target aarch64 -bb rpm/SPECS/go-chromecast.spec
```

The RPM is in `rpm/RPMS/aarch64/`.

Licence: Apache 2.0 (upstream), with BSD, MIT and MPL 2.0 vendored modules.

*(Written with help from Claude Code; tested and checked by me.)*
