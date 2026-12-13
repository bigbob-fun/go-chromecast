Name:       go-chromecast
Version:    0.3.4+bigbob.fun.sailfish
Release:    8
Summary:    Command line Chromecast / Google Cast client
Recommends: ffmpeg-tools
License:    ASL 2.0 and BSD and MIT and MPLv2.0
URL:        https://github.com/vishen/go-chromecast
Source0:    go-chromecast
Source1:    LICENSE
Source2:    README.md
Source3:    NOTICE.grpc.txt
Source4:    NOTICE.yaml.v3
%global debug_package %{nil}
%global __strip /bin/true

%description
go-chromecast discovers Google Cast devices (Chromecast, Android/Google TV
with Chromecast built-in) on the local network and controls them: load and
play local files (served over HTTP) or URLs, pause, seek, volume, playlists,
status, and a terminal UI (go-chromecast ui). Static Go build (vendored
modules, upstream v0.3.4) for Sailfish OS, patched: files with H.264 video
are copied (no re-encoding) to a temporary MP4 so that seeking works;
side-loaded text subtitles (MKV text tracks, external .srt) with live
switch, drawn with an outline at the bottom of the picture.

%install
install -Dm0755 %{SOURCE0} %{buildroot}%{_bindir}/go-chromecast
install -Dm0644 %{SOURCE2} %{buildroot}%{_docdir}/%{name}/README.md
install -Dm0644 %{SOURCE3} %{buildroot}%{_docdir}/%{name}/NOTICE.grpc.txt
install -Dm0644 %{SOURCE4} %{buildroot}%{_docdir}/%{name}/NOTICE.yaml.v3
install -Dm0644 %{SOURCE1} %{buildroot}%{_datadir}/licenses/%{name}/LICENSE

%files
%{_bindir}/go-chromecast
%{_docdir}/%{name}
%{_datadir}/licenses/%{name}
