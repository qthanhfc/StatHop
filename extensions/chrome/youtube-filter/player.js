"use strict";

(() => {
  const skipSelector = "button:is(.ytp-skip-ad-button, .ytp-ad-skip-button, .ytp-ad-skip-button-modern)";
  let player = null;
  let lastSkipButton = null;
  let adAudio = null;
  let updatePending = false;
  let pageActive = true;

  const playerObserver = new MutationObserver(scheduleUpdate);
  const pageObserver = new MutationObserver(() => {
    if (player ? !player.isConnected || location.pathname !== "/watch" : location.pathname === "/watch") {
      scheduleUpdate();
    }
  });

  function scheduleUpdate() {
    if (updatePending) return;
    updatePending = true;
    queueMicrotask(() => {
      updatePending = false;
      updatePlayer();
    });
  }

  function restoreAudio() {
    if (!adAudio) return;
    const { video, restore, volumeChanged } = adAudio;
    adAudio = null;
    video.removeEventListener("volumechange", volumeChanged);
    if (restore && video.muted) video.muted = false;
  }

  function muteAd(video) {
    if (video === (adAudio?.video ?? null)) return;
    restoreAudio();
    if (!video) return;

    const audio = {
      video,
      restore: !video.muted,
      volumeChanged() {
        // Respect a viewer who unmutes the player during this ad break.
        if (!video.muted) audio.restore = false;
      },
    };
    adAudio = audio;
    if (audio.restore) video.muted = true;
    video.addEventListener("volumechange", audio.volumeChanged);
  }

  function watchPlayer(nextPlayer) {
    playerObserver.disconnect();
    player?.removeEventListener("transitionend", scheduleUpdate);
    restoreAudio();
    lastSkipButton = null;
    player = nextPlayer;
    if (!player) return;

    player.addEventListener("transitionend", scheduleUpdate);
    playerObserver.observe(player, {
      attributes: true,
      attributeFilter: ["class", "style", "hidden", "disabled", "aria-disabled", "aria-hidden"],
      childList: true,
      subtree: true,
    });
  }

  function updatePlayer() {
    if (!pageActive) return;
    const nextPlayer = location.pathname === "/watch" ? document.getElementById("movie_player") : null;
    if (nextPlayer !== player) watchPlayer(nextPlayer);
    if (!player?.matches(".ad-showing, .ad-interrupting")) {
      lastSkipButton = null;
      restoreAudio();
      return;
    }

    muteAd(player.querySelector("video.html5-main-video"));
    const skip = Array.from(player.querySelectorAll(skipSelector)).find(
      button => !button.disabled &&
        !button.closest('[hidden], [aria-hidden="true"], [aria-disabled="true"]') &&
        button.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true }),
    ) ?? null;
    if (skip === lastSkipButton) return;
    lastSkipButton = skip;
    skip?.click();
  }

  pageObserver.observe(document, { childList: true, subtree: true });
  document.addEventListener("yt-navigate-finish", scheduleUpdate);
  window.addEventListener("popstate", scheduleUpdate);
  window.addEventListener("pagehide", () => {
    pageActive = false;
    pageObserver.disconnect();
    watchPlayer(null);
  });
  window.addEventListener("pageshow", () => {
    pageActive = true;
    pageObserver.observe(document, { childList: true, subtree: true });
    scheduleUpdate();
  });
  scheduleUpdate();
})();
