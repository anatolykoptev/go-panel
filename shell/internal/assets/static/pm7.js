/* pm7.js (go-panel ADR-008): the upstream bundle is retired; this file keeps its URL
   resolving for pinned consumers and carries the one behaviour the admin still shows,
   the sparkle on a primary button (the .pm7-button__6stars rules in pm7.css draw it). */
(function () {
  "use strict";
  function sparkle() {
    document.querySelectorAll(".pm7-button--primary").forEach(function (button) {
      if (button.querySelector(".pm7-button__6stars")) return;
      var box = document.createElement("div");
      box.className = "pm7-button__6stars";
      for (var i = 0; i < 6; i++) {
        var star = document.createElement("span");
        star.className = "star";
        box.appendChild(star);
      }
      button.appendChild(box);
    });
  }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", sparkle);
  else sparkle();
})();
