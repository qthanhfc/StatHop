"use strict";

function keepPhoneScreenAwake({ language, appleMobile }) {
  const setting = document.querySelector("#screen-awake");
  const status = document.querySelector("#screen-awake-status");
  const pageStatus = document.querySelector("#page-screen-awake");
  const scanStatus = document.querySelector("#scan-awake-status");
  const video = document.querySelector("#screen-awake-video");
  const preference = "syncvoice-screen-awake";
  const wakeLock = navigator.wakeLock;
  const audioSession = appleMobile && !wakeLock ? navigator.audioSession : null;
  let lock = null, starting = false, pageHidden = false, revision = 0;
  let issue = "", priorAudioType, playbackCheck;

  try {
    setting.checked = localStorage.getItem(preference) !== "off";
  } catch {
    setting.checked = true;
  }

  const wanted = () => setting.checked && !document.hidden && !pageHidden;

  function showIssue(key) {
    issue = key;
    status.textContent = language.text(key);
    status.hidden = !key;
    pageStatus.textContent = status.textContent;
    pageStatus.hidden = !key;
    if (scanStatus) {
      scanStatus.textContent = status.textContent;
      scanStatus.hidden = !key;
    }
  }

  function pauseVideo() {
    clearTimeout(playbackCheck);
    if (!video.hidden) {
      video.pause();
      video.hidden = true;
    }
    if (priorAudioType !== undefined) {
      if (audioSession.type === "ambient") audioSession.type = priorAudioType;
      priorAudioType = undefined;
    }
  }

  function watchVideoPlayback() {
    if (!appleMobile || video.hidden || video.paused) return;
    clearTimeout(playbackCheck);
    // Safari can leave inline media unpaused even after its playback clock stalls.
    playbackCheck = setTimeout(() => {
      if (!wanted() || video.hidden) return;
      pauseVideo();
      showIssue("screenAwakeTap");
    }, 6000);
  }

  function stop() {
    revision++;
    const previous = lock;
    lock = null;
    if (previous) void previous.release().catch(() => {});
    pauseVideo();
    showIssue("");
  }

  async function start() {
    if (!wanted() || starting || lock || (!video.hidden && !video.paused && !video.ended)) return;
    starting = true;
    const attempt = revision;
    try {
      if (wakeLock) {
        const granted = await wakeLock.request("screen");
        if (attempt !== revision || !wanted()) {
          await granted.release();
          return;
        }
        if (granted.released) {
          showIssue("screenAwakeUnavailable");
          return;
        }
        lock = granted;
        granted.addEventListener("release", () => {
          if (lock !== granted) return;
          lock = null;
          showIssue(wanted() ? "screenAwakeUnavailable" : "");
        }, { once: true });
      } else {
        if (audioSession && priorAudioType === undefined) {
          priorAudioType = audioSession.type;
          audioSession.type = "ambient";
        }
        video.muted = !appleMobile;
        video.loop = !appleMobile;
        if (!video.src) video.src = "/screen-awake.mp4";
        video.hidden = false;
        if (video.ended) video.currentTime = 0;
        await video.play();
        if (attempt !== revision || !wanted()) pauseVideo();
        else watchVideoPlayback();
      }
      if (attempt === revision && wanted()) showIssue("");
    } catch (error) {
      pauseVideo();
      if (attempt === revision && wanted()) {
        showIssue(!wakeLock && error?.name === "NotAllowedError" ? "screenAwakeTap" : "screenAwakeUnavailable");
      }
    } finally {
      starting = false;
      if (attempt !== revision && wanted()) void start();
    }
  }

  function sync() {
    if (wanted()) return start();
    stop();
  }

  // WebKit only keeps the display awake for advancing, non-looping video with audio.
  // The embedded track is silent. An ambient session lets other audio keep playing.
  video.addEventListener("timeupdate", () => {
    if (appleMobile && wanted() && !video.paused && video.currentTime >= video.duration - 1) video.currentTime = 0;
    watchVideoPlayback();
  });
  video.addEventListener("ended", () => { if (wanted()) void start(); });
  video.addEventListener("pause", () => {
    if (wanted() && !starting && !video.hidden && !video.ended) showIssue("screenAwakeTap");
  });
  setting.addEventListener("change", () => {
    try {
      localStorage.setItem(preference, setting.checked ? "on" : "off");
    } catch {
      // The setting still applies to the open page.
    }
    return sync();
  });
  document.addEventListener("click", event => { if (event.isTrusted && wanted()) return start(); });
  document.addEventListener("visibilitychange", sync);
  window.addEventListener("pagehide", () => { pageHidden = true; stop(); });
  window.addEventListener("pageshow", (event) => {
    pageHidden = false;
    if (event.persisted) return sync();
  });
  language.onChange(() => showIssue(issue));
  void sync();
}
