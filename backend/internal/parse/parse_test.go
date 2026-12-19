// @file parse_test.go
// @description The golden table: real-world-style release names and what Parse must read from them. Each row lists
// only the facts it is about, as "key=value | key=value"; a key that is absent is not checked, except title,
// which every row states. Keys: title year s e full multi seasons date abs q src res codec hdr audio atmos ch lang
// mlt dub hc group proper repack rev edition svc sample extras.
package parse

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

var golden = []struct{ name, want string }{
	// Series, scene style.
	{"Slow.Horses.S04E03.1080p.ATVP.WEB-DL.DDP5.1.Atmos.H.264-NTb", "title=Slow Horses | year=0 | s=4 | e=3 | q=WEBDL-1080p | svc=ATVP | audio=eac3 | atmos=true | ch=5.1 | codec=h264 | group=NTb"},
	{"Slow.Horses.S04E03.720p.HDTV.x264-SYNCOPY", "title=Slow Horses | s=4 | e=3 | q=HDTV-720p | src=hdtv | group=SYNCOPY"},
	{"Slow.Horses.S04E03.HDTV.x264-LOL", "title=Slow Horses | q=SDTV | src=sdtv | res=0"},
	{"slow.horses.s04e03.1080p.web.h264-ggez", "title=slow horses | s=4 | e=3 | q=WEBDL-1080p | src=webdl | group=ggez"},
	{"Slow Horses S04E03 1080p WEB H264-SuccessfulCrab", "title=Slow Horses | s=4 | e=3 | q=WEBDL-1080p | group=SuccessfulCrab"},
	{"Slow_Horses_S04E03_1080p_WEBRip_x265-RARBG", "title=Slow Horses | q=WEBRip-1080p | codec=h265 | group=RARBG"},
	{"Slow.Horses.S04E03.2160p.ATVP.WEB-DL.DV.HDR10.DDP5.1.Atmos.H.265-FLUX", "title=Slow Horses | q=WEBDL-2160p | hdr=dv-hdr10 | codec=h265 | atmos=true | group=FLUX"},
	{"Slow.Horses.S04E03.1080p.WEB.H264-GRP[rartv]", "title=Slow Horses | group=GRP | q=WEBDL-1080p"},
	{"Slow.Horses.S04E03.1080p.WEB.H264-GRP-Obfuscated", "title=Slow Horses | group=GRP"},
	{"Slow.Horses.S04E03.1080p.WEB.H264-GRP-Scrambled.nzb", "title=Slow Horses | group=GRP | s=4 | e=3"},
	{"Slow.Horses.S04E03.1080p.WEB.H264-GRP.mkv", "title=Slow Horses | group=GRP"},
	{"Slow.Horses.S04E03.PROPER.1080p.WEB.H264-GRP", "title=Slow Horses | proper=true | rev=2"},
	{"Slow.Horses.S04E03.REPACK.1080p.WEB.H264-GRP", "title=Slow Horses | repack=true | rev=2"},
	{"Slow.Horses.S04E03.REAL.PROPER.1080p.WEB.H264-GRP", "title=Slow Horses | proper=true | rev=3"},
	{"Slow.Horses.S04E03.REPACK2.1080p.WEB.H264-GRP", "title=Slow Horses | repack=true | rev=3"},
	{"Slow.Horses.S04E03.1080p.WEB.H264-GRP", "title=Slow Horses | proper=false | repack=false | rev=1"},
	{"Slow.Horses.S04.1080p.WEB.H264-GRP", "title=Slow Horses | s=4 | e= | full=true | q=WEBDL-1080p"},
	{"Slow.Horses.S04.COMPLETE.1080p.WEB.H264-GRP", "title=Slow Horses | s=4 | full=true"},
	{"Slow Horses Season 4 1080p WEB-DL", "title=Slow Horses | s=4 | full=true | q=WEBDL-1080p"},
	{"Slow.Horses.Season.04.Complete.720p.AMZN.WEBRip", "title=Slow Horses | s=4 | full=true | q=WEBRip-720p | svc=AMZN"},
	{"Slow.Horses.S01-S03.1080p.WEB.H264-GRP", "title=Slow Horses | multi=true | seasons=1,2,3 | full=false | s=1"},
	{"Slow.Horses.S01-03.1080p.BluRay.x264-GRP", "title=Slow Horses | multi=true | seasons=1,2,3 | q=Bluray-1080p"},
	{"Slow Horses Seasons 1-4 1080p", "title=Slow Horses | multi=true | seasons=1,2,3,4"},
	{"The.Bear.S03E01E02.1080p.HULU.WEB-DL.DDP5.1.H.264-NTb", "title=The Bear | s=3 | e=1,2 | svc=HULU"},
	{"The.Bear.S03E01-E03.1080p.WEB.H264-GRP", "title=The Bear | s=3 | e=1,2,3"},
	{"The.Bear.S03E01-03.1080p.WEB.H264-GRP", "title=The Bear | s=3 | e=1,2,3"},
	{"The.Bear.3x01-3x02.720p.HDTV", "title=The Bear | s=3 | e=1,2 | q=HDTV-720p"},
	{"The Bear 3x05 720p HDTV x264", "title=The Bear | s=3 | e=5"},
	{"The.Bear.S03E01.E02.1080p.WEB.H264-GRP", "title=The Bear | s=3 | e=1,2"},
	{"Doctor.Who.S00E150.Joy.to.the.World.1080p.iP.WEB-DL.AAC2.0.H.264-RNG", "title=Doctor Who | s=0 | e=150 | svc=iP | audio=aac | ch=2.0"},
	{"Doctor.Who.2005.S13E01.1080p.WEB.H264-GRP", "title=Doctor Who | year=2005 | s=13 | e=1"},
	{"Shrinking.US.S02E05.1080p.ATVP.WEB-DL.DDP5.1.H.264-NTb", "title=Shrinking US | s=2 | e=5"},
	{"9-1-1.S08E05.1080p.WEB.h264-ETHEL", "title=9-1-1 | s=8 | e=5 | group=ETHEL"},
	{"9-1-1.Lone.Star.S05E01.720p.HDTV.x264-SYNCOPY", "title=9-1-1 Lone Star | s=5 | e=1"},
	{"The.100.S07E16.1080p.WEB.H264-GRP", "title=The 100 | s=7 | e=16 | year=0"},
	{"1923.S02E01.1080p.AMZN.WEB-DL.DDP5.1.H.264-FLUX", "title=1923 | year=0 | s=2 | e=1 | svc=AMZN"},
	{"Marvels.Agents.of.S.H.I.E.L.D.S07E01.720p.HDTV.x264-AVS", "title=Marvels Agents of S H I E L D | s=7 | e=1 | q=HDTV-720p"},
	{"S.W.A.T.2017.S08E03.1080p.WEB.h264-ETHEL", "title=S W A T | year=2017 | s=8 | e=3"},
	{"Mr. Robot S04E13 1080p BluRay x264", "title=Mr Robot | s=4 | e=13 | q=Bluray-1080p"},
	{"Shogun.2024.S01E10.2160p.DSNP.WEB-DL.DDP5.1.DV.HDR.H.265-FLUX", "title=Shogun | year=2024 | q=WEBDL-2160p | hdr=dv-hdr10 | svc=DSNP"},
	{"The.Last.of.Us.S02E07.2160p.MAX.WEB-DL.DDP5.1.Atmos.DoVi.HDR10.H.265-FLUX", "title=The Last of Us | svc=MAX | hdr=dv-hdr10 | atmos=true"},
	{"The.Last.of.Us.S02E07.1080p.HMAX.WEB-DL.DD5.1.H.264-NTb", "title=The Last of Us | svc=HMAX | audio=ac3 | ch=5.1"},
	{"House.of.the.Dragon.S02E08.2160p.WEB.H265-GRP", "title=House of the Dragon | q=WEBDL-2160p | codec=h265"},
	{"Severance.S02E10.2160p.ATVP.WEB-DL.DV.H.265-FLUX", "title=Severance | hdr=dv"},
	{"Severance.S02E10.2160p.ATVP.WEB-DL.HDR10+.DDP5.1.H.265-FLUX", "title=Severance | hdr=hdr10plus"},
	{"Severance.S02E10.2160p.WEB-DL.HLG.H.265", "title=Severance | hdr=hlg"},
	{"Severance S02E10 Cold Harbor 1080p ATVP WEB-DL DDP5 1 H 264-NTb", "title=Severance | s=2 | e=10 | ch=5.1 | codec=h264 | group=NTb"},
	{"Andor.S02E01.1080p.DSNP.WEB-DL.DD+5.1.H.264-NTb", "title=Andor | audio=eac3 | ch=5.1"},
	{"Andor.S02E01.1080p.DSNP.WEB-DL.EAC3.5.1.H.264-NTb", "title=Andor | audio=eac3 | ch=5.1"},
	{"Andor.S02E01.1080p.WEB.H264.E-AC-3", "title=Andor | audio=eac3"},
	{"Peacemaker.S02E01.1080p.PCOK.WEB-DL.DDP5.1.H.264-NTb", "title=Peacemaker | svc=PCOK"},
	{"Star.Trek.Strange.New.Worlds.S03E01.1080p.PMTP.WEB-DL.DDP5.1.H.264-NTb", "title=Star Trek Strange New Worlds | svc=PMTP"},
	{"Bluey.S03E01.1080p.STAN.WEB-DL.AAC2.0.H.264-GRP", "title=Bluey | svc=STAN"},
	{"Stranger.Things.S05E01.1080p.NF.WEB-DL.DDP5.1.Atmos.H.264-FLUX", "title=Stranger Things | svc=NF | atmos=true"},
	{"Flikken.Maastricht.S19E01.1080p.VDL.WEB-DL.AAC2.0.H.264-GRP", "title=Flikken Maastricht | svc=VDL"},
	{"Penoza.S01E01.DUTCH.1080p.VIDEOLAND.WEB-DL.H.264", "title=Penoza | svc=VIDEOLAND | lang=nl"},
	{"Show.S01E01.1080p.AMZN.H.264-GRP", "title=Show | q=WEBDL-1080p | svc=AMZN"},
	{"Dark.S01E01.GERMAN.DL.1080p.WEB.x264-WvF", "title=Dark | lang=de | mlt=true | q=WEBDL-1080p | group=WvF"},
	{"Dark.S01E01.German.1080p.NF.WEB-DL.x264", "title=Dark | lang=de | mlt=false"},
	{"Babylon.Berlin.S04E01.German.DL.720p.WEB.h264-WvF", "title=Babylon Berlin | lang=de | mlt=true | q=WEBDL-720p"},
	{"Lupin.S01E01.MULTi.1080p.NF.WEB-DL.DDP5.1.x264-GRP", "title=Lupin | mlt=true | lang="},
	{"Lupin.S01E01.FRENCH.1080p.WEB.H264-GRP", "title=Lupin | lang=fr"},
	{"Lupin.S01E01.VOSTFR.1080p.WEB.H264-GRP", "title=Lupin | lang="},
	{"La.Casa.de.Papel.S01E01.SPANISH.720p.WEBRip", "title=La Casa de Papel | lang=es | q=WEBRip-720p"},
	{"Gomorra.S05E01.ITA.1080p.WEB.H264", "title=Gomorra | lang=it"},
	{"Undercover.S01E01.FLEMISH.1080p.WEB.H264", "title=Undercover | lang=nl"},
	{"De.Luizenmoeder.S01E01.NL.1080p.WEB.H264", "title=De Luizenmoeder | lang=nl"},
	{"Show.S01E01.1080p.WEB.H264.NLsubs-GRP", "title=Show | lang="},
	{"Show.S01E01.ENG.1080p.WEB.H264.DUAL.AUDIO", "title=Show | lang=en | mlt=true"},
	{"Show.S01E01.1080p.WEB-DL.H264-GRP", "title=Show | mlt=false"},
	{"Show.S01E01.1080p.WEB.DL.H264-GRP", "title=Show | mlt=false | q=WEBDL-1080p"},
	{"Show.S01E01.KORSUB.720p.HDRip.x264", "title=Show | hc=true | q=WEBRip-720p"},
	{"Show.S01E01.HC.1080p.WEBRip", "title=Show | hc=true"},
	{"Show.S01E01.DUBBED.1080p.WEB.H264", "title=Show | dub=true"},
	{"Show.S01E01.1080p.WEB.H264.sample.mkv", "title=Show | sample=true"},
	{"Show.S01E01.1080p.WEB.H264-GRP-sample.mkv", "title=Show | sample=true | group=GRP"},
	{"Show.S01E01.v2.1080p.WEB.H264-GRP", "title=Show | rev=2"},
	{"Show.S01E01v2.1080p.WEB.H264-GRP", "title=Show | e=1 | rev=2"},
	// Daily shows.
	{"The.Daily.Show.2024.11.12.Jon.Stewart.720p.WEB.h264-EDITH", "title=The Daily Show | date=2024-11-12 | s=-1 | year=0 | q=WEBDL-720p"},
	{"Late.Night.with.Seth.Meyers.2024.11.12.Guest.Name.1080p.WEB.h264-GRP", "title=Late Night with Seth Meyers | date=2024-11-12"},
	{"Jimmy Kimmel Live 2024-11-12 720p HDTV", "title=Jimmy Kimmel Live | date=2024-11-12 | q=HDTV-720p"},
	{"Show.2024.13.45.1080p.WEB", "title=Show | date= | year=2024"},
	// Anime.
	{"[SubsPlease] One Piece - 1071 (1080p) [ABCD1234].mkv", "title=One Piece | abs=1071 | s=-1 | group=SubsPlease | res=1080 | q=WEBDL-1080p"},
	{"[Erai-raws] Jujutsu Kaisen - 24 [1080p][Multiple Subtitle].mkv", "title=Jujutsu Kaisen | abs=24 | group=Erai-raws | mlt=false"},
	{"[HorribleSubs] Mob Psycho 100 - 05 [720p].mkv", "title=Mob Psycho 100 | abs=5 | res=720"},
	{"[Group] Show - 01v2 [1080p].mkv", "title=Show | abs=1 | rev=2"},
	{"[Group] Show S2 - 05 [1080p]", "title=Show | s=2 | e=5 | abs= | full=false"},
	{"[Group] Show - 01-12 [BD 1080p]", "title=Show | abs=1,2,3,4,5,6,7,8,9,10,11,12 | q=Bluray-1080p"},
	{"[Judas] Frieren - S01E05 [1080p][HEVC x265 10bit]", "title=Frieren | s=1 | e=5 | codec=h265 | group=Judas"},
	{"One.Piece.S01E1071.1080p.CR.WEB-DL.AAC2.0.H.264-VARYG", "title=One Piece | s=1 | e=1071 | svc=CR"},
	// Films.
	{"Blade.Runner.2049.2017.1080p.BluRay.x264-SPARKS", "title=Blade Runner 2049 | year=2017 | s=-1 | q=Bluray-1080p | group=SPARKS"},
	{"Blade Runner 2049 (2017) 2160p UHD BluRay REMUX HDR HEVC Atmos-FGT", "title=Blade Runner 2049 | year=2017 | q=Remux-2160p | src=remux | hdr=hdr10 | atmos=true"},
	{"2001.A.Space.Odyssey.1968.1080p.BluRay.x264-GRP", "title=2001 A Space Odyssey | year=1968"},
	{"1917.2019.2160p.UHD.BluRay.x265-TERMINAL", "title=1917 | year=2019 | q=Bluray-2160p"},
	{"Wonder.Woman.1984.2020.1080p.HMAX.WEB-DL.DDP5.1.Atmos.H.264-FLUX", "title=Wonder Woman 1984 | year=2020"},
	{"2012.2009.720p.BluRay.x264", "title=2012 | year=2009 | q=Bluray-720p"},
	{"The.Matrix.1999.1080p.BluRay.REMUX.AVC.TrueHD.7.1.Atmos-FGT", "title=The Matrix | year=1999 | q=Remux-1080p | audio=truehd | ch=7.1 | atmos=true | codec=h264"},
	{"Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.DV.HDR10.HEVC.TrueHD.7.1.Atmos-FGT", "title=Dune Part Two | year=2024 | q=Remux-2160p | hdr=dv-hdr10 | audio=truehd"},
	{"Heat.1995.1080p.BluRay.DTS-HD.MA.5.1.x264-GRP", "title=Heat | audio=dts-hd | ch=5.1"},
	{"Heat.1995.1080p.BluRay.DTS-X.7.1.x264-GRP", "title=Heat | audio=dts-x | ch=7.1"},
	{"Heat.1995.1080p.BluRay.DTS.5.1.x264-GRP", "title=Heat | audio=dts"},
	{"Heat.1995.Directors.Cut.1080p.BluRay.x264-GRP", "title=Heat | edition=Director's Cut"},
	{"Blade.Runner.1982.The.Final.Cut.1080p.BluRay.x264", "title=Blade Runner | year=1982"},
	{"Aliens.1986.Extended.1080p.BluRay.x264-GRP", "title=Aliens | edition=Extended"},
	{"Kingdom.of.Heaven.2005.Directors.Cut.REMASTERED.1080p.BluRay.x264", "title=Kingdom of Heaven | edition=Director's Cut"},
	{"Oppenheimer.2023.IMAX.2160p.WEB-DL.DDP5.1.Atmos.HDR10.H.265", "title=Oppenheimer | edition=IMAX | q=WEBDL-2160p | hdr=hdr10"},
	{"Seven.Samurai.1954.Criterion.1080p.BluRay.FLAC.1.0.x264", "title=Seven Samurai | edition=Criterion | audio=flac | ch=1.0"},
	{"Movie.2010.UNRATED.720p.BRRip.XviD.AC3-GRP", "title=Movie | edition=Unrated | q=Bluray-720p | codec=xvid | audio=ac3"},
	{"Movie.2010.Theatrical.1080p.BDRip.x264", "title=Movie | edition=Theatrical | q=Bluray-1080p | src=bluray"},
	{"Movie.2010.Remastered.1080p.BluRay.x264", "title=Movie | edition=Remastered"},
	{"Das.Boot.1981.German.DL.1080p.BluRay.x264-GRP", "title=Das Boot | year=1981 | lang=de | mlt=true"},
	{"Der.Untergang.2004.GERMAN.1080p.BluRay.x264", "title=Der Untergang | lang=de"},
	{"The.French.Dispatch.2021.1080p.BluRay.x264", "title=The French Dispatch | lang="},
	{"The.French.Connection.1971.FRENCH.1080p.BluRay.x264", "title=The French Connection | lang=fr"},
	{"Film.German.DL.1080p.WEB.x264-GRP", "title=Film | lang=de | mlt=true"},
	{"Amelie.2001.MULTi.1080p.BluRay.x264-GRP", "title=Amelie | mlt=true"},
	{"Movie.2024.HDCAM.x264-GRP", "title=Movie | q=CAM | src=cam"},
	{"Movie.2024.CAM.x264-GRP", "title=Movie | q=CAM"},
	{"Movie.2024.TS.x264-GRP", "title=Movie | q=TELESYNC"},
	{"Movie.2024.HDTS.x264-GRP", "title=Movie | q=TELESYNC"},
	{"Movie.2024.TELESYNC.x264-GRP", "title=Movie | q=TELESYNC"},
	{"Movie.2024.TC.x264-GRP", "title=Movie | q=TELECINE"},
	{"Movie.2024.WORKPRINT.XviD-GRP", "title=Movie | q=WORKPRINT"},
	{"Movie.2004.DVDRip.XviD-GRP", "title=Movie | q=DVD | src=dvd"},
	{"Movie.2004.DVD9.MPEG2-GRP", "title=Movie | q=DVD | codec=mpeg2"},
	{"Movie.2004.R5.XviD-GRP", "title=Movie | q=DVD"},
	{"Movie.2004.576p.BluRay.x264", "title=Movie | q=Bluray-480p | res=576"},
	{"Movie.2004.480p.WEB-DL.x264", "title=Movie | q=WEBDL-480p"},
	{"Movie.2004.576p.WEB-DL.x264", "title=Movie | q=WEBDL-480p"},
	{"Movie.2004.WEB-DL.x265", "title=Movie | q=Unknown | src=webdl | res=0"},
	{"Movie.2004.BluRay.x264", "title=Movie | q=Unknown | src=bluray"},
	{"Movie.2004.1080p.x265-GRP", "title=Movie | q=Unknown | res=1080 | src="},
	{"Movie.2004.1080p.HDTV.x264", "title=Movie | q=HDTV-1080p"},
	{"Movie.2004.4K.WEB-DL.x265", "title=Movie | res=2160 | q=WEBDL-2160p"},
	{"Movie.2004.UHD.WEBRip.x265", "title=Movie | q=WEBRip-2160p"},
	{"Movie.2004.WEBCap.720p", "title=Movie | q=WEBRip-720p"},
	{"Movie.2004.1080i.HDTV.MPEG2", "title=Movie | res=1080 | q=HDTV-1080p"},
	{"Movie.2004.PDTV.XviD", "title=Movie | q=SDTV"},
	{"Movie.2004.DSR.XviD", "title=Movie | q=SDTV"},
	{"Movie.2004.720p.BluRay.x264.Opus", "title=Movie | audio=opus"},
	{"Movie.2004.720p.WEB.x264.MP3", "title=Movie | audio=mp3"},
	{"Movie.2004.1080p.AV1.WEB-DL.Opus.5.1", "title=Movie | codec=av1 | audio=opus | ch=5.1"},
	{"Movie.2024.1080p.WEB-DL.Trailer", "title=Movie | extras=true"},
	{"Movie.2024.Featurette.Behind.the.Scenes.1080p", "title=Movie | extras=true"},
	{"Movie (2024) {edition-Director's Cut} [tmdbid-123].mkv", "title=Movie | year=2024 | edition=Director's Cut"},
	{"Movie (2024) [imdbid-tt1234567] - 1080p.mkv", "title=Movie | year=2024 | res=1080"},
	{"Movie (2024)-trailer.mkv", "title=Movie | year=2024 | extras=true | group="},
	{"Spider-Man.No.Way.Home.2021.1080p.WEB-DL.DDP5.1.Atmos.H.264-CMRG", "title=Spider-Man No Way Home | year=2021 | group=CMRG"},
	{"Spider-Man", "title=Spider-Man | group="},
	{"Amélie (2001)", "title=Amélie | year=2001"},
	{"Pokémon.The.Movie.1998.720p.BluRay", "title=Pokémon The Movie | year=1998"},
	{"Interstellar", "title=Interstellar | year=0 | q=Unknown"},
	{"Charlotte's.Web.2006.1080p.BluRay.x264", "title=Charlotte's Web | year=2006"},
	{"Charlotte's Web 1080p WEB", "title=Charlotte's Web | q=WEBDL-1080p"},
	{"Cam.2018.1080p.NF.WEB-DL.DD5.1.x264", "title=Cam | year=2018 | q=WEBDL-1080p"},
	{"Movie.2019.1080p.BluRay.DD5.1.x264", "title=Movie | audio=ac3 | ch=5.1"},
	{"Movie.2019.1080p.BluRay.6CH.x264", "title=Movie | ch=5.1"},
	{"Movie.2019.1080p.BluRay.AAC.x264.Dual-Audio", "title=Movie | mlt=true"},
	// Obfuscated and junk.
	{"a7f3c9e1b2d44f0e9a8b7c6d5e4f3a2b", "title= | s=-1 | q=Unknown"},
	{"Xk3jF9aLm2Qp7Rt.nzb", "title= | q=Unknown"},
	{"3f2a9c1e-77b4-4d1a-9e2f-0c8b5a6d7e9f", "title="},
	{"", "title= | s=-1 | rev=1"},
	{"   ", "title="},
	{"-", "title="},
	{"[Group]", "title=Group"},
	{"S04E03.mkv", "title= | s=4 | e=3"},
	{"Show.S01E01-E", "title=Show | s=1 | e=1"},
	{"Show.S99E999999", "title=Show"},
}

func render(r Release) map[string]string {
	ints := func(xs []int) string {
		s := make([]string, len(xs))
		for i, x := range xs {
			s[i] = strconv.Itoa(x)
		}
		return strings.Join(s, ",")
	}
	b := strconv.FormatBool
	return map[string]string{
		"title": r.Title, "year": strconv.Itoa(r.Year), "s": strconv.Itoa(r.Season), "e": ints(r.Episodes),
		"full": b(r.FullSeason), "multi": b(r.MultiSeason), "seasons": ints(r.Seasons), "date": r.AirDate,
		"abs": ints(r.Absolute), "q": r.Quality.Name, "src": string(r.Source), "res": strconv.Itoa(r.Resolution),
		"codec": r.Codec, "hdr": r.HDR, "audio": r.Audio, "atmos": b(r.Atmos), "ch": r.Channels,
		"lang": strings.Join(r.Languages, ","), "mlt": b(r.Multi), "dub": b(r.Dubbed), "hc": b(r.HardcodedSubs),
		"group": r.Group, "proper": b(r.Proper), "repack": b(r.Repack), "rev": strconv.Itoa(r.Revision),
		"edition": r.Edition, "svc": r.Service, "sample": b(r.Sample), "extras": b(r.Extras),
	}
}

func checkSpec(t *testing.T, label string, r Release, spec string) {
	t.Helper()
	got := render(r)
	for _, kv := range strings.Split(spec, "|") {
		k, v, ok := strings.Cut(strings.TrimSpace(kv), "=")
		if !ok {
			t.Fatalf("%s: bad spec %q", label, kv)
		}
		g, known := got[k]
		if !known {
			t.Fatalf("%s: unknown key %q", label, k)
		}
		if g != v {
			t.Errorf("%s: %s = %q, want %q", label, k, g, v)
		}
	}
}

func TestParseGolden(t *testing.T) {
	if len(golden) < 120 {
		t.Fatalf("the golden table must hold at least 120 names, has %d", len(golden))
	}
	for _, c := range golden {
		if !strings.HasPrefix(c.want, "title=") {
			t.Fatalf("%q: every row states the title first", c.name)
		}
		r := Parse(c.name)
		if r.Raw != c.name {
			t.Errorf("%q: Raw = %q", c.name, r.Raw)
		}
		checkSpec(t, fmt.Sprintf("%q", c.name), r, c.want)
	}
}

func TestQualityLadder(t *testing.T) {
	names := []string{"Unknown", "CAM", "TELESYNC", "TELECINE", "WORKPRINT", "SDTV", "DVD", "WEBRip-480p", "WEBDL-480p",
		"Bluray-480p", "HDTV-720p", "WEBRip-720p", "WEBDL-720p", "Bluray-720p", "HDTV-1080p", "WEBRip-1080p",
		"WEBDL-1080p", "Bluray-1080p", "Remux-1080p", "HDTV-2160p", "WEBRip-2160p", "WEBDL-2160p", "Bluray-2160p",
		"Remux-2160p"}
	if len(Qualities) != len(names) {
		t.Fatalf("ladder has %d rungs, want %d", len(Qualities), len(names))
	}
	for i, n := range names {
		if Qualities[i].Name != n || Qualities[i].Rank != i {
			t.Errorf("rung %d = %+v, want %s", i, Qualities[i], n)
		}
		q, ok := QualityByName(n)
		if !ok || q.Rank != i {
			t.Errorf("QualityByName(%q) = %+v, %v", n, q, ok)
		}
	}
	if q, ok := QualityByName("webdl-1080p"); !ok || q.Name != "WEBDL-1080p" {
		t.Errorf("QualityByName ignores case: %+v", q)
	}
	if _, ok := QualityByName("HD-1080p"); ok {
		t.Error("an unknown name must not resolve")
	}
	for _, c := range []struct {
		src  Source
		res  int
		want string
	}{
		{SourceBluray, 576, "Bluray-480p"}, {SourceHDTV, 1080, "HDTV-1080p"}, {SourceWEBDL, 576, "WEBDL-480p"},
		{SourceWEBDL, 0, "Unknown"}, {SourceRemux, 720, "Bluray-720p"}, {SourceRemux, 0, "Unknown"},
		{SourceDVD, 0, "DVD"}, {SourceHDTV, 0, "SDTV"}, {SourceUnknown, 1080, "Unknown"},
	} {
		if got := qualityFor(c.src, c.res).Name; got != c.want {
			t.Errorf("qualityFor(%s, %d) = %s, want %s", c.src, c.res, got, c.want)
		}
	}
}
