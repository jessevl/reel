/**
 * @file controller.ts
 * @description One playback: asks the server for a plan, puts the stream in the <video> (engine.ts), keeps a remux
 * session alive, saves progress, and hands playback to a Chromecast and back. The React components only render the
 * store (store.ts) and call the methods here.
 *
 * Rules:
 * - Times the store and the server see are media time. A remux stream starts at plan.start_at, so media time =
 *   video.currentTime + start_at; a seek outside what the session holds asks for a new plan starting there.
 * - Progress (PUT /v1/progress, with the session id so it also keeps the session alive) every 10 s while playing, on
 *   pause, after a seek, on ended, when the page hides and when the player closes; nothing before playback started.
 * - A remux session is pinged every 60 s while paused (the server ends one after 3 idle minutes); a session that
 *   ended anyway is re-planned at the same spot on the next play.
 * - A TV paired with Reel (an Apple TV) is played on by the server, not by this page: Play on TV asks the server to
 *   start there, and from then on the page only sends remote-control actions and mirrors GET now once a second. The
 *   server saves progress and starts the next episode, so nothing is saved from here in that mode; leaving the page
 *   leaves the TV playing (the TV bar on every page drives it), and opening the same file again joins it before
 *   anything plays here.
 * - Casting re-plans with Chromecast caps (the receiver often plays what the browser can't), loads the absolute signed
 *   URL, pauses and empties the local video and releases its session. When casting stops, a local plan is made at
 *   the receiver's position and the player waits paused there. Closing the player while casting leaves the TV playing.
 * - start/destroy can run more than once on one instance (React's development double mount); start resets everything.
 * - Subtitle timing (the player's popover) moves the cues of the subtitle on screen in the browser: every cue keeps
 *   its original times and is set to (original media time × from/to fps) + offset. "Save for everyone" asks the
 *   server for a fixed copy beside the file, then reloads the tracks and drops the change here. A preview track
 *   (?sub_site&sub_id&sub_lang, from the subtitle chooser) is added to every plan of this playback and shown.
 * Used by: PlayerScreen.tsx (created per file and episode), the player components through PlaybackContext.
 */
import { reel, reelSubtitles } from '@/api/reel';
import { ApiError, imageUrl, messageOf } from '@/api/client';
import type { ClientCaps, PlayPlan, SubtitleTrack, TvDevice, TvNow } from '@/api/types';
import { toast } from '@/stores/toast';
import { CastLink, type CastAvailability, type RemoteState } from './cast';
import { CAST_CAPS, detectCaps } from './caps';
import { attachStream, type Attachment } from './engine';
import {
  absolute,
  castStreamDuration,
  castUnreachable,
  chooseEngine,
  clamp,
  defaultSubtitle,
  mediaRanges,
  offerResume,
  inStreamSubtitle,
  planSeek,
  streamUrl,
  subtitleSrc,
  toggledSubtitle,
  withQuery,
  UP_NEXT_WINDOW,
} from './model';
import { closeNow, hold, release } from './sessions';
import { NO_TIMING, rememberVolume, usePlayer, type CastPhase, type PlayerState, type SubtitleTiming } from './store';
import {
  asWebKit,
  enterFullscreen,
  exitFullscreen,
  fullscreenElement,
  hasAirPlay,
  isAppleBrowser,
  togglePictureInPicture,
  type PlaybackTargetAvailabilityEvent,
} from './webkit';

export interface PlaybackOptions {
  fileId: string;
  episodeId?: string;
  /** ?t=: start here and don't ask about resuming. */
  start?: number;
  /** "Chrome on Mac": saved with progress. */
  device: string;
  /** A subtitle from the chooser to play with (a preview before choosing it). */
  preview?: { site: string; id: string; lang: string };
  /** ?timing=1: open Subtitle timing once playing. */
  timing?: boolean;
}

const SAVE_EVERY = 10_000;
const PING_EVERY = 60_000;

export class Playback {
  private readonly opts: PlaybackOptions;
  private video: HTMLVideoElement | null = null;
  private caps: ClientCaps | null = null;
  private plan: PlayPlan | null = null;
  private planHeld = false;
  private attachment: Attachment | null = null;
  private seq = 0;
  private live = false;
  private pendingSeek: number | null = null;
  private autoplay = false;
  private retries = 0;
  private lastSave = 0;
  private lastContact = 0;
  private timer = 0;
  private sessionLost = false;
  private lastSubtitle: string | null = null;
  private removers: (() => void)[] = [];
  private cast: CastLink | null = null;
  private castPlan: PlayPlan | null = null;
  private casting = false;
  private castBusy = false;
  private castPending = false;
  private remoteTime = 0;
  private remoteSeenLoaded = false;
  private handingOff = false;
  /** The TV the server plays on for this player (the casting flags above are on too, so the controls drive it). */
  private tv: { id: string; name: string } | null = null;
  private tvBusy = false;
  private tvPolling = false;
  private tvKey = '';
  /** The paired TVs, asked for while the device's caps are found, so the first plan can join a TV at once. */
  private tvsLoad: Promise<TvDevice[] | null> = Promise.resolve(null);
  private phaseBeforeTv: CastPhase = 'unavailable';
  /** Tracks this playback adds to every plan (a preview). */
  private extraTracks: SubtitleTrack[] = [];
  /** Each cue's original start and end, before the timing change. */
  private cueTimes = new WeakMap<TextTrackCue, [number, number]>();
  /** Set after a timing fix was saved, so the browser fetches the fixed subtitle and not its cached copy. */
  private subtitleVersion = 0;

  constructor(opts: PlaybackOptions) {
    this.opts = opts;
  }

  private get state(): PlayerState {
    return usePlayer.getState();
  }

  private set(partial: Partial<PlayerState>): void {
    usePlayer.setState(partial);
  }

  // ---- Lifecycle ------------------------------------------------------------------------------------------------

  start(video: HTMLVideoElement): void {
    if (this.live) return;
    this.live = true;
    this.video = video;
    this.plan = null;
    this.planHeld = false;
    this.attachment = null;
    this.castPlan = null;
    this.casting = false;
    this.tv = null;
    this.tvBusy = false;
    this.castBusy = false;
    this.castPending = false;
    this.sessionLost = false;
    this.retries = 0;
    this.extraTracks = [];
    this.lastSave = 0;
    this.lastContact = Date.now();
    usePlayer.getState().reset();
    video.volume = this.state.volume;
    video.muted = this.state.muted;
    this.listen(video);
    this.timer = window.setInterval(() => this.onTick(), 1000);
    this.cast = new CastLink({
      availability: (s, device) => this.onCastAvailability(s, device),
      sessionStarted: () => this.onCastSessionStarted(),
      sessionEnded: () => void this.backFromCast(),
      remote: (r) => this.onRemote(r),
    });
    void this.cast.init();
    void this.boot();
  }

  destroy(): void {
    if (!this.live) return;
    this.save();
    this.live = false;
    this.seq++;
    window.clearInterval(this.timer);
    for (const remove of this.removers) remove();
    this.removers = [];
    this.attachment?.detach();
    this.attachment = null;
    this.video?.querySelectorAll('track').forEach((t) => t.remove());
    if (this.planHeld) release(this.plan?.session_id);
    this.planHeld = false;
    // While casting, the receiver keeps its session alive and the TV keeps playing.
    if (this.castPlan && !this.casting) release(this.castPlan.session_id);
    this.cast?.dispose();
    this.cast = null;
    this.clearMediaSession();
  }

  private async boot(): Promise<void> {
    const seq = ++this.seq;
    this.tvsLoad = Promise.resolve()
      .then(() => reel.tvs())
      .then((r) => r.devices)
      .catch(() => null);
    try {
      this.caps = await detectCaps();
    } catch {
      this.caps = { Containers: ['mp4'], Video: ['h264'], Audio: ['aac'], HDR: false, NativeHLS: false, MSE: false, Cast: false };
    }
    if (seq !== this.seq || !this.live) return;
    await this.open({ start: this.opts.start, autoplay: true, initial: true });
  }

  // ---- Plans ----------------------------------------------------------------------------------------------------

  private async open(o: { start?: number; autoplay: boolean; initial?: boolean }): Promise<void> {
    const caps = this.caps;
    if (!caps || !this.live) return;
    const seq = ++this.seq;
    if (!o.initial) this.set({ waiting: true, fault: null });
    let plan: PlayPlan;
    try {
      plan = await reel.play(this.opts.fileId, {
        caps,
        start: o.start && o.start > 0 ? o.start : undefined,
        audio_stream: this.state.audioStream ?? undefined,
        episode_id: this.opts.episodeId,
      });
    } catch (err) {
      if (seq !== this.seq || !this.live) return;
      if (o.initial || !this.plan) this.set({ status: 'error', error: messageOf(err) });
      else this.set({ waiting: false, fault: { message: messageOf(err), decode: false } });
      return;
    }
    if (seq !== this.seq || !this.live) {
      // A newer request won (or the player closed): this plan's session is not ours to keep.
      hold(plan.session_id);
      release(plan.session_id);
      return;
    }
    const start = o.start ?? 0;
    let autoplay = o.autoplay;
    if (o.initial) {
      const subtitle = defaultSubtitle(plan.subtitles);
      this.lastSubtitle = subtitle;
      const resumeAt = plan.method !== 'unplayable' && offerResume(plan.resume, plan.duration, this.opts.start) ? plan.resume : null;
      if (resumeAt !== null) autoplay = false;
      this.set({ subtitle, resumeAt, status: 'ready', duration: plan.duration });
      this.setMediaSession(plan);
      if (this.opts.preview) void this.addPreview(this.opts.preview);
      if (this.opts.timing) this.set({ panel: 'timing', controls: true });
      if (this.castPending || this.cast?.connected()) {
        // A Chromecast is connected to this page: play there straight away.
        this.castPending = false;
        this.load(plan, start, false);
        void this.toCast(this.castStart());
        return;
      }
    }
    if (o.initial) {
      // A TV already playing this file is joined before anything plays here (the TV bar opens the player for that).
      const devices = await this.tvsLoad;
      if (seq !== this.seq || !this.live) {
        hold(plan.session_id);
        release(plan.session_id);
        return;
      }
      const here = devices ? this.noteTvs(devices) : undefined;
      if (here?.now) {
        this.load(plan, start, false);
        this.enterTv(here, here.now);
        return;
      }
    }
    this.load(plan, start, autoplay);
  }

  private load(given: PlayPlan, mediaStart: number, autoplay: boolean): void {
    const video = this.video;
    const caps = this.caps;
    if (!video || !caps) return;
    const plan = this.withExtra(given);
    const old = this.plan;
    const oldHeld = this.planHeld;
    this.attachment?.detach();
    this.attachment = null;
    hold(plan.session_id);
    if (old && oldHeld) release(old.session_id);
    this.plan = plan;
    this.planHeld = true;
    this.sessionLost = false;
    const engine = chooseEngine(plan, caps, isAppleBrowser(navigator.userAgent, navigator.vendor ?? ''));
    const selectedAudio = plan.audio.find((a) => a.selected)?.stream ?? this.state.audioStream;
    this.set({
      status: 'ready',
      error: null,
      plan,
      engine,
      duration: plan.duration || this.state.duration,
      fault: null,
      ended: false,
      buffered: [],
      time: mediaStart,
      audioStream: selectedAudio ?? null,
    });
    if (engine === 'none') {
      this.set({ waiting: false });
      return;
    }
    this.renderTracks(plan);
    const startStream = Math.max(0, mediaStart - plan.start_at);
    this.pendingSeek = startStream;
    this.autoplay = autoplay;
    this.set({ waiting: autoplay });
    const seq = this.seq;
    const wanted = () => seq === this.seq && this.live && this.plan === plan && !this.casting;
    attachStream(video, absolute(streamUrl(plan, engine), window.location.origin), engine, startStream, (message, network) => this.onFatal(message, network), wanted)
      .then((attachment) => {
        if (!wanted()) attachment.detach();
        else this.attachment = attachment;
      })
      .catch(() => this.onFatal('The player could not start.', false));
  }

  /** The person's place in the media: the receiver's while casting, else the video's (or where it is about to seek). */
  mediaTime(): number {
    if (this.casting) return this.remoteTime;
    const plan = this.plan;
    const video = this.video;
    if (!plan || !video) return 0;
    const stream = this.pendingSeek ?? video.currentTime;
    return stream + plan.start_at;
  }

  private available(): number {
    const r = this.video?.seekable;
    return r && r.length ? r.end(r.length - 1) : 0;
  }

  // ---- Controls -------------------------------------------------------------------------------------------------

  togglePlay(): void {
    if (this.tv) {
      if (this.state.ended) this.seek(0);
      else this.tvDo({ action: this.state.paused ? 'resume' : 'pause' });
      return;
    }
    if (this.casting) {
      this.cast?.playOrPause();
      return;
    }
    const video = this.video;
    if (!video || this.state.engine === 'none') return;
    if (this.state.resumeAt !== null) {
      this.resume();
      return;
    }
    if (this.sessionLost) {
      void this.open({ start: this.mediaTime(), autoplay: true });
      return;
    }
    if (this.state.ended) {
      this.seek(0, true);
      return;
    }
    if (video.paused) void this.playVideo();
    else video.pause();
  }

  pause(): void {
    if (this.tv) {
      if (!this.state.paused) this.tvDo({ action: 'pause' });
    } else if (this.casting) {
      if (!this.state.paused) this.cast?.playOrPause();
    } else this.video?.pause();
  }

  play(): void {
    if (this.tv) {
      if (this.state.paused) this.tvDo({ action: 'resume' });
    } else if (this.casting) {
      if (this.state.paused) this.cast?.playOrPause();
    } else if (this.video?.paused) this.togglePlay();
  }

  private async playVideo(): Promise<void> {
    const video = this.video;
    if (!video) return;
    try {
      await video.play();
    } catch (err) {
      // Autoplay refused (no gesture yet) or a newer load interrupted it: wait for the play button.
      if (err instanceof DOMException && err.name === 'NotAllowedError') this.set({ paused: true, waiting: false, controls: true });
    }
  }

  /** Seeks to media time t; outside a remux session's range this asks for a new plan starting there. */
  seek(t: number, andPlay = false): void {
    const plan = this.casting ? this.castPlan : this.plan;
    if (!plan) return;
    const duration = plan.duration || this.state.duration;
    const target = duration > 1 ? clamp(t, 0, duration - 0.5) : Math.max(0, t);
    this.set({ time: target, ended: false, resumeAt: null });
    if (this.tv) {
      // The TV has no seek: the server starts the stream again at the new place.
      this.remoteTime = target;
      this.set({ waiting: true });
      this.tvDo({ action: 'seek', position: target });
      return;
    }
    if (this.casting) {
      const s = target - plan.start_at;
      if (plan.method === 'remux' && (s < 0 || target > this.remoteTime + 120)) {
        void this.toCast(target);
        return;
      }
      this.remoteTime = target;
      this.cast?.seek(s);
      return;
    }
    const video = this.video;
    if (!video || this.state.engine === 'none') return;
    const playAfter = andPlay || !video.paused || this.autoplay;
    if (this.sessionLost) {
      void this.open({ start: target, autoplay: playAfter });
      return;
    }
    if (video.readyState < 1 || this.pendingSeek !== null) {
      if (plan.method === 'remux') void this.open({ start: target, autoplay: playAfter });
      else {
        this.pendingSeek = target;
        this.autoplay = playAfter;
      }
      return;
    }
    const sp = planSeek(target, plan, this.available());
    if (sp.kind === 'replan') {
      void this.open({ start: sp.start, autoplay: playAfter });
      return;
    }
    video.currentTime = sp.streamTime;
    if (andPlay && video.paused) void this.playVideo();
  }

  skip(delta: number): void {
    this.seek(this.mediaTime() + delta);
  }

  resume(): void {
    const at = this.state.resumeAt;
    this.set({ resumeAt: null });
    if (at === null) return;
    this.seek(at, true);
  }

  startOver(): void {
    this.set({ resumeAt: null });
    if (this.casting) this.seek(0);
    else void this.playVideo();
  }

  setSubtitle(id: string | null): void {
    if (id) this.lastSubtitle = id;
    // A timing change belongs to one subtitle: another one starts as it is.
    if (id !== this.state.subtitle) this.set({ timing: NO_TIMING });
    this.set({ subtitle: id });
    this.applySubtitle();
    if (this.tv) {
      this.set({ waiting: true });
      this.tvDo({ action: 'subtitle', subtitle: id ?? '' });
      return;
    }
    if (this.casting && this.castPlan) {
      const i = id ? this.castPlan.subtitles.findIndex((s) => s.id === id) : -1;
      this.cast?.setSubtitle(i >= 0 ? i + 1 : null);
    }
  }

  toggleSubtitles(): void {
    const plan = this.casting ? this.castPlan : this.plan;
    if (!plan) return;
    this.setSubtitle(toggledSubtitle(this.state.subtitle, this.lastSubtitle, plan.subtitles));
  }

  /** Another audio track: a new plan (usually a remux) at the same place. */
  setAudio(stream: number): void {
    if (stream === this.state.audioStream) return;
    this.set({ audioStream: stream });
    if (this.tv) {
      this.set({ waiting: true });
      this.tvDo({ action: 'audio', audio_stream: stream });
      return;
    }
    if (this.casting) {
      void this.toCast(this.remoteTime);
      return;
    }
    const playing = Boolean(this.video && !this.video.paused);
    void this.open({ start: this.mediaTime(), autoplay: playing || this.state.resumeAt === null });
  }

  setRate(rate: number): void {
    if (this.video) this.video.playbackRate = rate;
    this.set({ rate });
  }

  setVolume(level: number): void {
    const v = clamp(level, 0, 1);
    if (this.tv) return; // the TV's own remote sets its volume
    if (this.casting) {
      this.cast?.setVolume(v);
      return;
    }
    if (!this.video) return;
    this.video.volume = v;
    this.video.muted = v === 0;
    rememberVolume(v);
  }

  toggleMute(): void {
    if (this.tv) return;
    if (this.casting) this.cast?.toggleMute();
    else if (this.video) {
      this.video.muted = !this.video.muted;
      if (!this.video.muted && this.video.volume === 0) this.video.volume = 0.5;
    }
  }

  togglePictureInPicture(): void {
    if (this.video && !this.casting) void togglePictureInPicture(this.video);
  }

  async toggleFullscreen(root: HTMLElement): Promise<void> {
    if (fullscreenElement() || this.state.fullscreen) await exitFullscreen();
    else await enterFullscreen(root, this.video);
  }

  showAirPlayPicker(): void {
    if (this.video) asWebKit(this.video).webkitShowPlaybackTargetPicker?.();
  }

  retry(): void {
    this.retries = 0;
    if (!this.plan) {
      this.set({ status: 'loading', error: null });
      void this.open({ start: this.opts.start, autoplay: true, initial: true });
      return;
    }
    this.set({ fault: null });
    void this.open({ start: this.mediaTime(), autoplay: true });
  }

  // ---- Subtitles ------------------------------------------------------------------------------------------------

  private withExtra(plan: PlayPlan): PlayPlan {
    const extra = this.extraTracks.filter((t) => !plan.subtitles.some((s) => s.id === t.id));
    return extra.length ? { ...plan, subtitles: [...plan.subtitles, ...extra] } : plan;
  }

  /** Fetches a candidate from the chooser as a track, adds it to the plan and shows it. */
  private async addPreview(c: { site: string; id: string; lang: string }): Promise<void> {
    let track: SubtitleTrack;
    try {
      track = await reelSubtitles.preview(this.opts.fileId, c);
    } catch (err) {
      toast.error(messageOf(err));
      return;
    }
    if (!this.live) return;
    this.extraTracks = [...this.extraTracks.filter((t) => t.id !== track.id), track];
    const plan = this.plan;
    if (!plan) return;
    this.plan = this.withExtra(plan);
    this.set({ plan: this.plan });
    this.renderTracks(this.plan);
    this.setSubtitle(track.id);
  }

  /** Changes the timing of the subtitle on screen, in this player only. */
  setTiming(timing: SubtitleTiming): void {
    this.set({ timing });
    this.applyTiming();
  }

  private showingTrack(): TextTrack | null {
    const video = this.video;
    const id = this.state.subtitle;
    if (!video || !id) return null;
    let found: TextTrack | null = null;
    video.querySelectorAll('track').forEach((el) => {
      if (el.dataset.id === id) found = el.track;
    });
    return found;
  }

  private applyTiming(): void {
    const track = this.showingTrack();
    const plan = this.plan;
    if (!track || !track.cues || !plan) return;
    const { offset, fpsFrom, fpsTo } = this.state.timing;
    const ratio = fpsFrom > 0 && fpsTo > 0 ? fpsFrom / fpsTo : 1;
    const at = plan.start_at;
    // Cue times are stream time; the change is made in media time (stream time + start_at).
    const move = (t: number) => Math.max(0, (t + at) * ratio + offset - at);
    for (const cue of Array.from(track.cues)) {
      let orig = this.cueTimes.get(cue);
      if (!orig) {
        orig = [cue.startTime, cue.endTime];
        this.cueTimes.set(cue, orig);
      }
      const start = move(orig[0]);
      const end = Math.max(start, move(orig[1]));
      // endTime first when moving later, so a cue never has its start after its end.
      if (start > cue.startTime) {
        cue.endTime = end;
        cue.startTime = start;
      } else {
        cue.startTime = start;
        cue.endTime = end;
      }
    }
  }

  /** The next line of the subtitle on screen (as it is timed now), for "Press when you hear the next line". */
  nextLine(): { text: string; at: number } | null {
    const track = this.showingTrack();
    const video = this.video;
    if (!track?.cues || !video) return null;
    const now = video.currentTime;
    let best: TextTrackCue | null = null;
    for (const cue of Array.from(track.cues)) {
      if (cue.startTime > now + 0.2 && (!best || cue.startTime < best.startTime)) best = cue;
    }
    if (!best) return null;
    const text = 'text' in best && typeof best.text === 'string' ? best.text.replace(/<[^>]+>/g, '').replace(/\n/g, ' ') : '';
    return { text, at: best.startTime };
  }

  /** The line that started (in the subtitle) at stream time `at` was heard now: move the subtitles to match. */
  heardLine(at: number): void {
    const video = this.video;
    if (!video) return;
    const t = this.state.timing;
    this.setTiming({ ...t, offset: Math.round((t.offset + video.currentTime - at) * 10) / 10 });
  }

  /** Save for everyone: a fixed copy beside the file. Then the tracks reload and the change here is dropped. */
  async saveTiming(): Promise<void> {
    const plan = this.plan;
    const id = this.state.subtitle;
    if (!plan || !id) throw new Error('No subtitle is on.');
    const { offset, fpsFrom, fpsTo } = this.state.timing;
    await reelSubtitles.saveTiming(plan.item.file_id || this.opts.fileId, id, {
      offset_ms: Math.round(offset * 1000),
      ...(fpsFrom > 0 && fpsTo > 0 ? { fps_from: fpsFrom, fps_to: fpsTo } : {}),
    });
    this.subtitleVersion = Date.now();
    this.cueTimes = new WeakMap();
    this.set({ timing: NO_TIMING });
    if (this.plan) this.renderTracks(this.plan);
  }

  private renderTracks(plan: PlayPlan): void {
    const video = this.video;
    if (!video) return;
    video.querySelectorAll('track').forEach((t) => t.remove());
    for (const s of plan.subtitles) {
      const el = document.createElement('track');
      el.kind = 'subtitles';
      el.label = s.label;
      el.srclang = s.language || 'und';
      const src = subtitleSrc(s, plan.start_at);
      el.src = this.subtitleVersion ? withQuery(src, 'v', String(this.subtitleVersion)) : src;
      el.dataset.id = s.id;
      // Cues arrive when the track loads: a timing change made before then applies to them too.
      el.addEventListener('load', () => this.applyTiming());
      video.appendChild(el);
    }
    this.applySubtitle();
  }

  private applySubtitle(): void {
    const video = this.video;
    if (!video) return;
    const id = this.state.subtitle;
    const ours = new Set<TextTrack>();
    video.querySelectorAll('track').forEach((el) => ours.add(el.track));
    const inStream = Array.from(video.textTracks).filter((t) => !ours.has(t));
    // Over AirPlay the TV draws the picture and only knows the subtitles inside the stream, so the chosen one is
    // switched on there, by name. Here the page draws its own (they can be re-timed) and the stream's stay off.
    const name = this.state.airplay.active ? inStreamSubtitle(this.plan?.subtitles ?? [], id) : null;
    const onTV = name !== null && inStream.some((t) => t.label === name);
    video.querySelectorAll('track').forEach((el) => {
      el.track.mode = !onTV && el.dataset.id === id ? 'showing' : 'disabled';
    });
    for (const t of inStream) t.mode = onTV && t.label === name ? 'showing' : 'disabled';
    this.applyTiming();
  }

  // ---- Video events ---------------------------------------------------------------------------------------------

  private listen(video: HTMLVideoElement): void {
    const on = (type: string, fn: (e: Event) => void) => {
      video.addEventListener(type, fn);
      this.removers.push(() => video.removeEventListener(type, fn));
    };
    const onDoc = (type: string, fn: () => void) => {
      document.addEventListener(type, fn);
      this.removers.push(() => document.removeEventListener(type, fn));
    };
    on('loadedmetadata', () => this.onMetadata());
    on('timeupdate', () => {
      if (!this.casting && this.pendingSeek === null) this.set({ time: this.mediaTime() });
    });
    on('play', () => {
      if (!this.casting) this.set({ paused: false, ended: false });
    });
    on('pause', () => {
      if (this.casting) return;
      this.set({ paused: true });
      if (!this.handingOff) this.save();
    });
    on('playing', () => {
      if (this.casting) return;
      this.retries = 0;
      this.set({ waiting: false, started: true, resumeAt: null, fault: null });
    });
    on('waiting', () => {
      if (!this.casting) this.set({ waiting: true });
    });
    on('canplay', () => {
      if (!this.casting && !this.autoplay) this.set({ waiting: false });
    });
    on('seeked', () => {
      if (this.casting) return;
      this.set({ waiting: video.readyState < 3 && !video.paused, time: this.mediaTime() });
      this.save();
    });
    on('ended', () => {
      if (this.casting) return;
      this.set({ ended: true, paused: true, waiting: false });
      this.save();
    });
    on('progress', () => this.updateBuffered());
    on('ratechange', () => this.set({ rate: video.playbackRate }));
    on('volumechange', () => {
      if (!this.casting) this.set({ volume: video.volume, muted: video.muted });
    });
    on('error', () => this.onVideoError());
    on('enterpictureinpicture', () => this.set({ pip: true }));
    on('leavepictureinpicture', () => this.set({ pip: false }));
    on('webkitpresentationmodechanged', () => this.set({ pip: asWebKit(video).webkitPresentationMode === 'picture-in-picture' }));
    on('webkitbeginfullscreen', () => this.set({ fullscreen: true }));
    on('webkitendfullscreen', () => this.set({ fullscreen: false }));
    if (hasAirPlay()) {
      video.setAttribute('x-webkit-airplay', 'allow');
      on('webkitplaybacktargetavailabilitychanged', (e) =>
        this.set({ airplay: { ...this.state.airplay, available: (e as PlaybackTargetAvailabilityEvent).availability === 'available' } }),
      );
      on('webkitcurrentplaybacktargetiswirelesschanged', () => {
        this.set({ airplay: { ...this.state.airplay, active: Boolean(asWebKit(video).webkitCurrentPlaybackTargetIsWireless) } });
        this.applySubtitle();
      });
      // Safari adds the stream's own subtitle tracks after loading and may switch one on by the system's preference.
      const onTrack = () => this.applySubtitle();
      video.textTracks.addEventListener('addtrack', onTrack);
      this.removers.push(() => video.textTracks.removeEventListener('addtrack', onTrack));
    }
    const onFullscreen = () => this.set({ fullscreen: Boolean(fullscreenElement()) });
    onDoc('fullscreenchange', onFullscreen);
    onDoc('webkitfullscreenchange', onFullscreen);
    const onHidden = () => {
      if (document.visibilityState === 'hidden') this.save();
    };
    onDoc('visibilitychange', onHidden);
    const onPageHide = () => {
      this.save();
      // A timer would not fire any more: close the local session now; if the page comes back, play re-plans.
      if (this.planHeld && this.plan?.session_id) {
        closeNow(this.plan.session_id);
        this.planHeld = false;
        this.sessionLost = true;
      }
    };
    window.addEventListener('pagehide', onPageHide);
    this.removers.push(() => window.removeEventListener('pagehide', onPageHide));
  }

  private onMetadata(): void {
    const video = this.video;
    if (!video || this.casting) return;
    if (this.pendingSeek !== null) {
      const t = this.pendingSeek;
      this.pendingSeek = null;
      if (Math.abs(video.currentTime - t) > 0.5) {
        try {
          video.currentTime = t;
        } catch {
          /* not seekable yet; plays from where it is */
        }
      }
    }
    video.playbackRate = this.state.rate;
    this.applySubtitle();
    this.updateBuffered();
    if (this.autoplay) {
      this.autoplay = false;
      void this.playVideo();
    } else this.set({ waiting: false, time: this.mediaTime() });
  }

  private updateBuffered(): void {
    const video = this.video;
    if (!video || !this.plan || this.casting) return;
    const next = mediaRanges(video.buffered, this.plan.start_at);
    const cur = this.state.buffered;
    const same = cur.length === next.length && cur.every((r, i) => Math.abs(r[0] - next[i][0]) < 0.5 && Math.abs(r[1] - next[i][1]) < 0.5);
    if (!same) this.set({ buffered: next });
  }

  private onVideoError(): void {
    const video = this.video;
    if (!video || this.casting || !this.live) return;
    if (this.state.engine === 'hlsjs' || !video.currentSrc) return; // hls.js reports its own errors
    const code = video.error?.code ?? 0;
    if (code === MediaError.MEDIA_ERR_NETWORK) {
      this.onFatal('The stream stopped answering.', true);
      return;
    }
    if (code === MediaError.MEDIA_ERR_ABORTED) return;
    this.set({
      waiting: false,
      fault: {
        message:
          this.state.engine === 'file'
            ? 'This browser could not play the file after all. Open it in VLC or Infuse, or cast it.'
            : 'This browser could not play the stream. Open the file in VLC or Infuse, or cast it.',
        decode: true,
      },
    });
  }

  private onFatal(message: string, network: boolean): void {
    if (!this.live || this.casting) return;
    const video = this.video;
    if (network && this.retries < 2) {
      // Usually the session ended (idle, or the server restarted): a new plan at the same spot.
      this.retries++;
      void this.open({ start: this.mediaTime(), autoplay: Boolean(video && !video.paused) || this.autoplay });
      return;
    }
    this.set({
      waiting: false,
      fault: { message: network ? `${message} Try again in a moment.` : `${message} Open the file in VLC or Infuse, or cast it.`, decode: !network },
    });
  }

  // ---- Progress and keep-alive ----------------------------------------------------------------------------------

  private onTick(): void {
    if (!this.live) return;
    const now = Date.now();
    if (this.tv) {
      // The server saves progress and keeps the stream alive; the page only mirrors what the TV does.
      this.pollTv();
      return;
    }
    if (this.casting) {
      const plan = this.castPlan;
      if (!plan) return;
      if (!this.state.paused && now - this.lastSave >= SAVE_EVERY) this.save();
      else if (this.state.paused && plan.session_id && now - this.lastContact >= PING_EVERY) this.ping(plan.session_id, false);
      return;
    }
    const video = this.video;
    if (!video || !this.plan) return;
    if (!video.paused && !video.ended && now - this.lastSave >= SAVE_EVERY) this.save();
    if (video.paused && this.planHeld && this.plan.session_id && now - this.lastContact >= PING_EVERY) this.ping(this.plan.session_id, true);
    this.updateBuffered();
  }

  private ping(sessionId: string, local: boolean): void {
    this.lastContact = Date.now();
    reel.ping(sessionId).catch((err: unknown) => {
      if (local && err instanceof ApiError && err.status === 404 && this.plan?.session_id === sessionId) this.sessionLost = true;
    });
  }

  /** Saves where the person is (media time). Quiet: a missed save is caught by the next one. */
  private save(): void {
    if (this.tv) return;
    const plan = this.casting ? this.castPlan : this.plan;
    if (!plan || !this.state.started || plan.method === 'unplayable') return;
    const position = this.casting ? this.remoteTime : this.mediaTime();
    if (!(position > 0)) return;
    this.lastSave = this.lastContact = Date.now();
    reel
      .progress({
        title_id: plan.item.title_id,
        episode_id: plan.item.episode_id || undefined,
        position: Math.round(position * 10) / 10,
        duration: plan.duration,
        device: this.opts.device,
        session_id: plan.session_id || undefined,
      })
      .catch(() => undefined);
  }

  // ---- Chromecast -----------------------------------------------------------------------------------------------

  /** The cast button: stop when casting, else connect (Chrome's picker) and play there. */
  async castButton(): Promise<void> {
    const link = this.cast;
    if (!link || this.tv) return;
    if (this.casting) {
      this.stopCasting();
      return;
    }
    if (this.castBusy) return;
    const unreachable = castUnreachable(window.location.origin);
    if (unreachable) {
      toast.error(unreachable);
      return;
    }
    const before = this.state.cast;
    this.set({ cast: { ...before, phase: 'connecting' } });
    const ok = await link.connect();
    if (!this.live) return;
    if (!ok) {
      if (!this.casting && !this.castBusy) this.set({ cast: { ...this.state.cast, phase: 'available' } });
      return;
    }
    // A new session also arrives as an event (onCastSessionStarted); whichever comes first hands over.
    if (!this.casting && !this.castBusy) await this.toCast(this.castStart());
  }

  stopCasting(): void {
    if (this.tv) {
      this.stopTv();
      return;
    }
    this.save();
    this.cast?.stop();
    // The SDK reports the ended session; backFromCast runs then.
  }

  private castStart(): number {
    if (this.state.started || this.casting) return this.mediaTime();
    const plan = this.plan;
    if (this.opts.start !== undefined) return this.opts.start;
    if (this.state.resumeAt !== null) return this.state.resumeAt;
    if (plan && offerResume(plan.resume, plan.duration, undefined)) return plan.resume;
    return this.plan && this.state.engine !== 'none' ? this.mediaTime() : 0;
  }

  private onCastAvailability(s: CastAvailability, device: string): void {
    if (this.tv) {
      this.phaseBeforeTv = s === 'unavailable' ? 'unavailable' : 'available';
      return;
    }
    if (this.casting || this.castBusy) {
      if (device) this.set({ cast: { ...this.state.cast, device } });
      return;
    }
    const phase = s === 'connecting' ? 'connecting' : s === 'unavailable' ? 'unavailable' : 'available';
    this.set({ cast: { phase, device, plan: null } });
  }

  private onCastSessionStarted(): void {
    if (this.casting || this.castBusy || this.tv) return;
    if (!this.plan) {
      this.castPending = true;
      return;
    }
    void this.toCast(this.castStart());
  }

  /** Plans for the Chromecast and loads the stream there (also to reload it: another audio track, a far seek). */
  private async toCast(mediaStart: number): Promise<void> {
    const link = this.cast;
    const local = this.plan;
    if (!link || this.castBusy || !this.live) return;
    if (!local) {
      this.castPending = true;
      return;
    }
    const unreachable = castUnreachable(window.location.origin);
    if (unreachable) {
      toast.error(unreachable);
      return;
    }
    this.castBusy = true;
    this.remoteSeenLoaded = false;
    const device = link.device();
    this.set({ cast: { ...this.state.cast, phase: this.casting ? 'casting' : 'connecting', device }, resumeAt: null, panel: null, waiting: true });
    if (!this.casting && this.video && !this.video.paused) {
      this.handingOff = true;
      this.save();
      this.video.pause();
      this.handingOff = false;
    }
    const fail = (message: string) => {
      this.castBusy = false;
      toast.error(message);
      if (this.casting) this.set({ waiting: false });
      else this.set({ waiting: false, cast: { phase: link.connected() ? 'available' : this.state.cast.phase === 'unavailable' ? 'unavailable' : 'available', device, plan: null } });
    };
    let plan: PlayPlan;
    try {
      plan = await reel.play(this.opts.fileId, {
        caps: CAST_CAPS,
        start: mediaStart > 0 ? mediaStart : undefined,
        audio_stream: this.state.audioStream ?? undefined,
        episode_id: this.opts.episodeId,
      });
    } catch (err) {
      if (this.live) fail(messageOf(err));
      return;
    }
    if (!this.live) {
      hold(plan.session_id);
      release(plan.session_id);
      return;
    }
    if (plan.method === 'unplayable') {
      fail(plan.reason);
      return;
    }
    hold(plan.session_id);
    const origin = window.location.origin;
    const subtitle = this.state.subtitle;
    const active = subtitle ? plan.subtitles.findIndex((s) => s.id === subtitle) : -1;
    const item = plan.item;
    try {
      await link.load({
        url: absolute(plan.url, origin),
        mime: plan.mime || (plan.hls ? 'application/vnd.apple.mpegurl' : 'video/mp4'),
        hls: plan.hls,
        title: item.title,
        subtitle: item.subtitle,
        image: absolute(imageUrl(item.backdrop || item.still || item.poster, 'w780'), origin),
        start: Math.max(0, mediaStart - plan.start_at),
        duration: plan.hls ? castStreamDuration(plan.duration, plan.start_at) : plan.duration,
        subtitles: plan.subtitles.map((s, i) => ({ id: i + 1, url: absolute(subtitleSrc(s, plan.start_at), origin), label: s.label, language: s.language })),
        activeSubtitle: active >= 0 ? active + 1 : null,
      });
    } catch (err) {
      release(plan.session_id);
      if (this.live) fail(err instanceof Error && err.message ? err.message : 'The Chromecast could not load the stream.');
      return;
    }
    if (!this.live) return;
    const previous = this.castPlan;
    this.castPlan = plan;
    if (previous) release(previous.session_id);
    if (!this.casting) {
      // The local video stops loading and lets its session go; coming back makes a fresh plan.
      this.attachment?.detach();
      this.attachment = null;
      this.pendingSeek = null;
      this.autoplay = false;
      if (this.planHeld) release(local.session_id);
      this.planHeld = false;
    }
    this.casting = true;
    this.castBusy = false;
    this.remoteTime = mediaStart;
    this.lastSave = Date.now();
    this.set({
      cast: { phase: 'casting', device: link.device() || device, plan },
      time: mediaStart,
      started: true,
      paused: false,
      waiting: false,
      ended: false,
      fault: null,
      pip: false,
    });
  }

  private onRemote(r: RemoteState): void {
    if (!this.casting || !this.castPlan || this.tv) return;
    const plan = this.castPlan;
    if (r.loaded) {
      this.remoteSeenLoaded = true;
      const wasPaused = this.state.paused;
      if (!this.castBusy) this.remoteTime = r.time + plan.start_at;
      this.set({
        time: this.remoteTime,
        paused: r.paused,
        waiting: r.state === 'BUFFERING' || this.castBusy,
        volume: r.volume,
        muted: r.muted,
        ended: false,
      });
      if (r.paused && !wasPaused) this.save();
      return;
    }
    if (!this.remoteSeenLoaded || this.castBusy) return;
    // The receiver finished, failed, or someone stopped it from the TV or another phone.
    this.remoteSeenLoaded = false;
    if (r.failed) toast.error('The Chromecast stopped because it could not play this stream. Check Logs under Playback, or open the file in VLC or Infuse.');
    const finished = r.finished || this.remoteTime >= plan.duration - UP_NEXT_WINDOW;
    if (finished) {
      this.remoteTime = plan.duration;
      this.save();
      this.set({ ended: true, paused: true, waiting: false, time: plan.duration });
    } else void this.backFromCast();
  }

  /** Casting ended: a local plan at the receiver's position, paused. */
  private async backFromCast(): Promise<void> {
    if (this.tv) return;
    if (!this.casting) {
      if (!this.castBusy) this.set({ cast: { phase: this.state.cast.phase === 'unavailable' ? 'unavailable' : 'available', device: '', plan: null } });
      return;
    }
    const position = this.remoteTime;
    this.save();
    this.casting = false;
    const castPlan = this.castPlan;
    this.castPlan = null;
    if (castPlan) release(castPlan.session_id);
    const video = this.video;
    this.set({
      cast: { phase: 'available', device: '', plan: null },
      paused: true,
      waiting: false,
      volume: video?.volume ?? this.state.volume,
      muted: video?.muted ?? false,
    });
    if (!this.live) return;
    const duration = castPlan?.duration ?? this.state.duration;
    await this.open({ start: duration > 2 ? Math.min(position, duration - 2) : position, autoplay: false });
  }

  // ---- Lock screen and media keys -------------------------------------------------------------------------------

  private setMediaSession(plan: PlayPlan): void {
    if (!('mediaSession' in navigator) || typeof MediaMetadata === 'undefined') return;
    const art = imageUrl(plan.item.backdrop || plan.item.still || plan.item.poster, 'w780');
    try {
      navigator.mediaSession.metadata = new MediaMetadata({
        title: plan.item.subtitle && plan.item.kind === 'series' ? plan.item.subtitle : plan.item.title,
        artist: plan.item.kind === 'series' ? plan.item.title : plan.item.subtitle,
        artwork: art ? [{ src: absolute(art, window.location.origin), sizes: '780x439', type: 'image/jpeg' }] : [],
      });
      const handlers: [MediaSessionAction, MediaSessionActionHandler][] = [
        ['play', () => this.play()],
        ['pause', () => this.pause()],
        ['seekbackward', (d) => this.skip(-(d.seekOffset ?? 10))],
        ['seekforward', (d) => this.skip(d.seekOffset ?? 10)],
        ['seekto', (d) => d.seekTime !== undefined && this.seek(d.seekTime)],
      ];
      for (const [action, handler] of handlers) navigator.mediaSession.setActionHandler(action, handler);
    } catch {
      /* an action this browser doesn't know */
    }
  }

  private clearMediaSession(): void {
    if (!('mediaSession' in navigator)) return;
    try {
      navigator.mediaSession.metadata = null;
      for (const action of ['play', 'pause', 'seekbackward', 'seekforward', 'seekto'] as MediaSessionAction[]) navigator.mediaSession.setActionHandler(action, null);
    } catch {
      /* not supported */
    }
  }

  // ---- A TV the server commands (Apple TV) ----------------------------------------------------------------------

  /** Keeps the paired TVs for the Play on TV button; answers the one already playing this file, to join it. */
  private noteTvs(devices: TvDevice[]): TvDevice | undefined {
    this.set({ tvs: devices });
    if (this.casting || this.castBusy || this.tv) return undefined;
    return devices.find((d) => d.now && d.now.file_id === this.opts.fileId);
  }

  /** The Play on TV button: stop when playing there; else play on the only TV, or ask which. */
  tvButton(): void {
    if (this.tv) this.stopTv();
    else if (this.state.tvs.length === 1) void this.playOnTv(this.state.tvs[0].id);
    else this.state.togglePanel('tv');
  }

  async playOnTv(id: string): Promise<void> {
    const dev = this.state.tvs.find((d) => d.id === id);
    if (!dev || this.tvBusy || this.casting || this.castBusy) return;
    this.tvBusy = true;
    const start = this.castStart();
    this.set({ panel: null, waiting: true, resumeAt: null });
    if (this.video && !this.video.paused) {
      this.handingOff = true;
      this.save();
      this.video.pause();
      this.handingOff = false;
    }
    let now: TvNow;
    try {
      now = await reel.tvPlay(id, {
        file_id: this.opts.fileId,
        episode_id: this.opts.episodeId,
        start: start > 0 ? start : undefined,
        audio_stream: this.state.audioStream ?? undefined,
        subtitle: this.state.subtitle ?? '',
      });
    } catch (err) {
      this.tvBusy = false;
      if (this.live) {
        this.set({ waiting: false });
        toast.error(messageOf(err));
      }
      return;
    }
    this.tvBusy = false;
    if (this.live) this.enterTv(dev, now);
  }

  /** A plan-shaped view of what the TV plays, so the menus, the scrubber and Up next read it like any plan. */
  private tvPlan(now: TvNow): PlayPlan {
    const same = now.file_id === this.opts.fileId;
    return {
      method: 'remux',
      reason: '',
      url: '',
      hls: true,
      mime: '',
      session_id: '',
      start_at: 0,
      duration: now.duration,
      video: same ? (this.plan?.video ?? '') : '',
      audio: now.audio ?? [],
      subtitles: now.subtitles ?? [],
      summary: now.summary,
      chapters: same ? (this.plan?.chapters ?? []) : [],
      resume: 0,
      item: now.item,
      next: now.next,
      download: '',
      audio_convert: false,
    };
  }

  private enterTv(dev: { id: string; name: string }, now: TvNow): void {
    const local = this.plan;
    if (this.state.cast.kind !== 'tv') this.phaseBeforeTv = this.state.cast.phase === 'unavailable' ? 'unavailable' : 'available';
    this.tv = { id: dev.id, name: dev.name };
    this.castPlan = this.tvPlan(now);
    this.tvKey = '';
    if (!this.casting) {
      // The local video stops loading and lets its session go; coming back makes a fresh plan.
      if (this.video && !this.video.paused) this.video.pause();
      this.attachment?.detach();
      this.attachment = null;
      this.pendingSeek = null;
      this.autoplay = false;
      if (this.planHeld && local) release(local.session_id);
      this.planHeld = false;
    }
    this.casting = true;
    this.remoteTime = now.position;
    this.set({ started: true, fault: null, pip: false, resumeAt: null, panel: null });
    this.onTvNow(now);
  }

  private pollTv(): void {
    const tv = this.tv;
    if (!tv || this.tvPolling || this.tvBusy) return;
    this.tvPolling = true;
    reel
      .tvNow(tv.id)
      .then((now) => {
        if (this.tv === tv && this.live && !this.tvBusy) this.onTvNow(now);
      })
      .catch(() => undefined)
      .finally(() => {
        this.tvPolling = false;
      });
  }

  /** Mirrors what the TV does. Stopped or failed there: back to this device, paused at that place. */
  private onTvNow(now: TvNow): void {
    const tv = this.tv;
    if (!tv) return;
    const key = `${now.file_id}|${now.version}|${now.subtitle}|${now.duration}`;
    if (key !== this.tvKey) {
      this.tvKey = key;
      this.castPlan = this.tvPlan(now);
      this.set({ cast: { phase: 'casting', device: tv.name, plan: this.castPlan, kind: 'tv' }, subtitle: now.subtitle || null, duration: now.duration });
    }
    switch (now.state) {
      case 'loading':
        this.set({ waiting: true, ended: false, paused: false });
        break;
      case 'playing':
      case 'paused':
        this.remoteTime = now.position;
        this.set({ time: now.position, paused: now.state === 'paused', waiting: false, ended: false });
        break;
      case 'ended':
        this.remoteTime = now.duration;
        this.set({ time: now.duration, ended: true, paused: true, waiting: false });
        break;
      case 'failed':
        toast.error(now.error || `${tv.name} could not play this.`);
        void this.backFromTv(now);
        break;
      case 'stopped':
        void this.backFromTv(now);
        break;
    }
  }

  private stopTv(): void {
    const tv = this.tv;
    if (!tv) return;
    const position = this.remoteTime;
    reel.tvControl(tv.id, { action: 'stop' }).catch(() => undefined);
    void this.backFromTv({ file_id: this.castPlan?.item.file_id ?? this.opts.fileId, position });
  }

  /** Sends a remote-control action; the answer is the TV's new state. */
  private tvDo(body: Parameters<typeof reel.tvControl>[1]): void {
    const tv = this.tv;
    if (!tv) return;
    this.tvBusy = true;
    reel
      .tvControl(tv.id, body)
      .then((now) => {
        this.tvBusy = false;
        if (this.tv === tv && this.live) this.onTvNow(now);
      })
      .catch((err: unknown) => {
        this.tvBusy = false;
        if (this.tv !== tv || !this.live) return;
        this.set({ waiting: false });
        toast.error(messageOf(err));
      });
  }

  /** The TV stopped: a local plan at the TV's position, paused. */
  private async backFromTv(at: { file_id: string; position: number }): Promise<void> {
    if (!this.tv) return;
    this.tv = null;
    this.tvBusy = false;
    this.casting = false;
    this.castPlan = null;
    const video = this.video;
    this.set({
      cast: { phase: this.phaseBeforeTv, device: '', plan: null },
      paused: true,
      waiting: false,
      volume: video?.volume ?? this.state.volume,
      muted: video?.muted ?? false,
    });
    if (!this.live) return;
    // The TV may have moved on to the next episode; this page still shows the one it was opened for.
    const position = at.file_id === this.opts.fileId ? at.position : 0;
    const duration = this.plan?.duration ?? this.state.duration;
    await this.open({ start: duration > 2 ? Math.min(position, duration - 2) : position, autoplay: false });
  }
}
