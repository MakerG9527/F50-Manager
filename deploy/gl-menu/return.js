(function () {
  // A new document prevents a pending home render from replacing the inbox.
  if (location.search === "?inbox=1" || location.hash !== "#smslist") return;
  let login = false;
  function stop() {
    window.removeEventListener("hashchange", changed);
  }
  function changed() {
    if (location.hash === "#login") {
      login = true;
    } else if (login) {
      stop();
      if (location.hash === "#home") {
        setTimeout(function () {
          if (location.hash === "#home") location.replace("/index.html?inbox=1#smslist");
        }, 350);
      }
    }
  }
  window.addEventListener("hashchange", changed);
  window.addEventListener("pagehide", stop, { once: true });
})();
